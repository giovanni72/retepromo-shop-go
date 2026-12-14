package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/config"
)

type billing struct {
	client      *http.Client
	key, origin string
	plans       map[string]string
	module      map[string]bool
}

var stripeID = regexp.MustCompile(`^[a-zA-Z0-9_]{3,200}$`)
var unavailable = errors.New("verificare dati e connettività del servizio di pagamento di prova")

func priceMap(env *config.Env) (map[string]string, error) {
	plans := map[string]string{}
	if err := json.Unmarshal([]byte(env.String("PLATFORM_PRICES", "{}")), &plans); err != nil {
		return nil, unavailable
	}
	seen := map[string]bool{}
	for name, id := range plans {
		if !planName.MatchString(name) || strings.TrimSpace(name) != name || !strings.HasPrefix(id, "price_") || !stripeID.MatchString(id) || seen[id] {
			return nil, unavailable
		}
		seen[id] = true
	}
	return plans, nil
}

func billingConfig(env *config.Env) (billing, error) {
	b := billing{key: env.String("PLATFORM_STRIPE_KEY", ""), client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, module: map[string]bool{}}
	host, err := domain(env.String("PLATFORM_SIGNUP_HOST", ""))
	if err != nil || !strings.HasPrefix(b.key, "sk_test_") {
		return b, unavailable
	}
	b.origin = "https://" + host + "/"
	b.plans, err = priceMap(env)
	if err != nil || len(b.plans) == 0 {
		return b, unavailable
	}
	for name := range strings.SplitSeq(env.String("PLATFORM_CONFIGURATOR_PLANS", ""), ",") {
		if name == "" {
			continue
		}
		if b.plans[name] == "" {
			return b, unavailable
		}
		b.module[name] = true
	}
	return b, nil
}
func stripeLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && (u.Host == "checkout.stripe.com" || u.Host == "billing.stripe.com")
}

func (b billing) call(ctx context.Context, path string, params url.Values, key string, dst any) error {
	method := "GET"
	if params != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.stripe.com/v1/"+path, strings.NewReader(params.Encode()))
	if err != nil {
		return unavailable
	}
	req.SetBasicAuth(b.key, "")
	req.Header.Set("Stripe-Version", "2025-03-31.basil")
	if params != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := b.client.Do(req)
	if err != nil {
		return unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(dst) != nil {
		return unavailable
	}
	return nil
}

type checkoutSession struct {
	ID, Status, URL, Customer, Subscription, Mode string
	Reference                                     string `json:"client_reference_id"`
	Livemode                                      bool
}
type subscription struct {
	ID, Customer, Status string
	Livemode             bool
	Latest               struct{ Status string } `json:"latest_invoice"`
	Items                struct {
		More bool `json:"has_more"`
		Data []struct {
			Price    struct{ ID string }
			Quantity int
			End      int64 `json:"current_period_end"`
		}
	}
}

func (b billing) sync(ctx context.Context, r *Registry) error {
	rows, err := r.conn.Pool().QueryContext(ctx, `SELECT a.store_id FROM platform_accounts a JOIN platform_stores s ON s.id=a.store_id WHERE s.node=$1 ORDER BY a.store_id`, r.node)
	if err != nil {
		return err
	}
	var ids []string
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	var failed []string
	for _, id := range ids {
		if err := b.update(ctx, r, id); err != nil {
			failed = append(failed, id)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("riconciliazione da verificare per %s", strings.Join(failed, ", "))
	}
	return nil
}

type account struct{ request, session, customer, sub string }

func (b billing) update(ctx context.Context, r *Registry, id string) error {
	tx, err := r.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var a account
	err = tx.QueryRowContext(ctx, `SELECT request_id,coalesce(checkout,''),coalesce(customer,''),coalesce(subscription,'') FROM platform_accounts a JOIN platform_stores s ON s.id=a.store_id WHERE store_id=$1 AND s.node=$2 FOR UPDATE OF a`, id, r.node).Scan(&a.request, &a.session, &a.customer, &a.sub)
	if err != nil {
		return err
	}
	var current checkoutSession
	if a.session != "" && a.sub == "" {
		if !stripeID.MatchString(a.session) || b.call(ctx, "checkout/sessions/"+a.session, nil, "", &current) != nil || current.Livemode || current.ID != a.session || current.Reference != id || current.Mode != "subscription" {
			return unavailable
		}
		switch current.Status {
		case "expired":
			a.session = ""
		case "complete":
			if (a.customer != "" && a.customer != current.Customer) || !stripeID.MatchString(current.Customer) || !stripeID.MatchString(current.Subscription) {
				return unavailable
			}
			a.customer, a.sub = current.Customer, current.Subscription
		case "open":
		default:
			return unavailable
		}
	}
	if a.sub != "" {
		if err = b.refresh(ctx, r, tx, id, &a); err != nil {
			return err
		}
	}
	var msg, kind, body string
	err = tx.QueryRowContext(ctx, `SELECT id,kind,body FROM platform_messages WHERE request_id=$1 AND reply IS NULL AND kind IN ('portal','checkout') ORDER BY created_at LIMIT 1 FOR UPDATE`, a.request).Scan(&msg, &kind, &body)
	if err == nil {
		reply, err := b.respond(ctx, id, &a, msg, kind, body)
		if err != nil {
			// Preserve the subscription state even when creating a new portal link fails.
			if persistErr := a.save(ctx, tx, id); persistErr != nil {
				return persistErr
			}
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE platform_messages SET reply=$1,answered_at=now() WHERE id=$2", reply, msg); err != nil {
			return err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return a.save(ctx, tx, id)
}
func (a account) save(ctx context.Context, tx *sql.Tx, id string) error {
	_, err := tx.ExecContext(ctx, `UPDATE platform_accounts SET checkout=nullif($1,''),customer=nullif($2,''),subscription=nullif($3,''),synced_at=now() WHERE store_id=$4`, a.session, a.customer, a.sub, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (b billing) respond(ctx context.Context, id string, a *account, msg, kind, body string) (string, error) {
	if kind == "portal" {
		if a.customer == "" {
			return "Nessun abbonamento associato.", nil
		}
		var result struct{ URL string }
		if b.call(ctx, "billing_portal/sessions", url.Values{"customer": {a.customer}, "return_url": {b.origin}}, msg, &result) != nil || !stripeLink(result.URL) {
			return "", unavailable
		}
		return result.URL, nil
	}
	if a.sub != "" {
		return "Utilizza il portale per gestire l’abbonamento esistente.", nil
	}
	if a.session != "" {
		return "Pagamento già aperto. Usa il collegamento precedente o attendi la scadenza.", nil
	}
	price := b.plans[body]
	if price == "" {
		return "Piano non disponibile.", nil
	}
	params := url.Values{"mode": {"subscription"}, "line_items[0][price]": {price}, "line_items[0][quantity]": {"1"}, "client_reference_id": {id}, "success_url": {b.origin}, "cancel_url": {b.origin}}
	if a.customer != "" {
		params.Set("customer", a.customer)
	}
	var result checkoutSession
	if b.call(ctx, "checkout/sessions", params, msg, &result) != nil || result.Livemode || !stripeID.MatchString(result.ID) || result.Reference != id || !stripeLink(result.URL) {
		return "", unavailable
	}
	a.session = result.ID
	return result.URL, nil
}

func (b billing) refresh(ctx context.Context, r *Registry, tx *sql.Tx, id string, a *account) error {
	var sub subscription
	if !stripeID.MatchString(a.sub) || b.call(ctx, "subscriptions/"+a.sub+"?expand[]=latest_invoice", nil, "", &sub) != nil || sub.Livemode || sub.Customer != a.customer || sub.ID != a.sub {
		return unavailable
	}
	if _, err := tx.ExecContext(ctx, "UPDATE platform_accounts SET status=$1 WHERE store_id=$2", sub.Status, id); err != nil {
		return err
	}
	if sub.Status == "canceled" || sub.Status == "incomplete_expired" {
		a.sub = ""
		a.session = ""
	}
	if sub.Status != "active" || sub.Latest.Status != "paid" {
		return nil
	}
	if sub.Items.More || len(sub.Items.Data) != 1 || sub.Items.Data[0].Quantity != 1 {
		return unavailable
	}
	item := sub.Items.Data[0]
	var plan string
	for name, price := range b.plans {
		if item.Price.ID == price {
			plan = name
		}
	}
	if plan == "" || item.End <= 0 {
		return unavailable
	}
	desired := b.module[plan]
	var state string
	var enabled bool
	if err := tx.QueryRowContext(ctx, "SELECT state,configurator FROM platform_stores WHERE id=$1 FOR UPDATE", id).Scan(&state, &enabled); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE platform_accounts SET desired_module=$1 WHERE store_id=$2", desired, id); err != nil {
		return err
	}
	if state == "maintenance" && desired != enabled && (!desired || r.configuratorReady(ctx)) {
		enabled = desired
	}
	_, err := tx.ExecContext(ctx, `UPDATE platform_stores SET plan=$1,access_until=greatest(trial_end,to_timestamp($2)),paid_until=greatest(trial_end,to_timestamp($2)) AT TIME ZONE 'UTC',
 plan_revision=plan_revision+1,revision=revision+CASE WHEN configurator=$3 THEN 0 ELSE 1 END,configurator=$3
 FROM platform_accounts WHERE id=$4 AND store_id=id AND (plan<>$1 OR access_until<>greatest(trial_end,to_timestamp($2)) OR configurator<>$3)`, plan, item.End, enabled, id)
	return err
}

type invoice struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Number   string `json:"number"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
	Amount   int64  `json:"amount_paid"`
	Total    int64  `json:"total"`
	Created  int64  `json:"created"`
	Livemode bool   `json:"livemode"`
}

func (b billing) invoices(ctx context.Context, r *Registry, w io.Writer) error {
	rows, err := r.conn.Pool().QueryContext(ctx, `SELECT store_id,customer FROM platform_accounts JOIN platform_stores ON id=store_id WHERE node=$1 AND customer IS NOT NULL ORDER BY store_id`, r.node)
	if err != nil {
		return err
	}
	defer rows.Close()
	enc := json.NewEncoder(w)
	for rows.Next() {
		var store, customer string
		if err = rows.Scan(&store, &customer); err != nil {
			return err
		}
		params := url.Values{"customer": {customer}, "limit": {"100"}}
		for {
			var page struct {
				Data []invoice
				More bool `json:"has_more"`
			}
			if b.call(ctx, "invoices?"+params.Encode(), nil, "", &page) != nil {
				return unavailable
			}
			for _, i := range page.Data {
				if i.Customer != customer || i.Livemode || !stripeID.MatchString(i.ID) {
					return unavailable
				}
				if err = enc.Encode(struct {
					Store   string  `json:"store_id"`
					Invoice invoice `json:"invoice"`
				}{store, i}); err != nil {
					return err
				}
			}
			if !page.More {
				break
			}
			if len(page.Data) == 0 || params.Get("starting_after") == page.Data[len(page.Data)-1].ID {
				return unavailable
			}
			params.Set("starting_after", page.Data[len(page.Data)-1].ID)
		}
	}
	return rows.Err()
}
