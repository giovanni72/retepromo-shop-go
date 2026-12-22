package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"app/support/paymentgateways"
)

const apiVersion = "2026-11-18.endive"
const apiBase = "https://api.stripe.com/v1"
const maxPayload = 256 << 10
const maximumCharge = 99_999_999

var amountLimits = map[string]paymentgateways.AmountRange{
	"EUR": {Minimum: 50, Maximum: maximumCharge},
	"USD": {Minimum: 50, Maximum: maximumCharge},
	"AUD": {Minimum: 50, Maximum: maximumCharge},
	"CAD": {Minimum: 50, Maximum: maximumCharge},
	"CHF": {Minimum: 50, Maximum: maximumCharge},
	"NZD": {Minimum: 50, Maximum: maximumCharge},
	"GBP": {Minimum: 30, Maximum: maximumCharge},
	"CZK": {Minimum: 1500, Maximum: maximumCharge},
	"DKK": {Minimum: 250, Maximum: maximumCharge},
	"NOK": {Minimum: 300, Maximum: maximumCharge},
	"SEK": {Minimum: 300, Maximum: maximumCharge},
	"PLN": {Minimum: 200, Maximum: maximumCharge},
	"RON": {Minimum: 200, Maximum: maximumCharge},
}

func AmountLimits() map[string]paymentgateways.AmountRange {
	return maps.Clone(amountLimits)
}

var accountID = regexp.MustCompile(`^acct_[0-9A-Za-z]{1,100}$`)
var sessionID = regexp.MustCompile(`^cs_(test|live)_[0-9A-Za-z]{1,160}$`)
var intentID = regexp.MustCompile(`^pi_[0-9A-Za-z]{1,160}$`)
var chargeID = regexp.MustCompile(`^ch_[0-9A-Za-z]{1,160}$`)
var eventID = regexp.MustCompile(`^evt_[0-9A-Za-z_]{1,160}$`)

type Gateway struct {
	account, secret, signingSecret string
	elementsKey                    string
	live                           bool
	checked                        atomic.Bool
	client                         *http.Client
}

func New(account, secret, signingSecret string) *Gateway {
	return NewWithElements(account, secret, signingSecret, "")
}

func NewWithElements(account, secret, signingSecret, key string) *Gateway {
	live := strings.HasPrefix(secret, "sk_live_")
	if !accountID.MatchString(account) || !validSecretKey(secret) ||
		!strings.HasPrefix(signingSecret, "whsec_") || len(signingSecret) <= len("whsec_") {
		return nil
	}
	if key != "" && (!paymentgateways.ValidElementsKey(key) || strings.HasPrefix(key, "pk_live_") != live) {
		return nil
	}
	return &Gateway{account: account, secret: secret, signingSecret: signingSecret, live: live, elementsKey: key,
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}}
}

func validSecretKey(key string) bool {
	for _, prefix := range []string{"sk_live_", "sk_test_", "rkcs_test_"} {
		if strings.HasPrefix(key, prefix) && len(key) > len(prefix) {
			return true
		}
	}
	return false
}

func (g *Gateway) ElementsKey() string { return g.elementsKey }

func (g *Gateway) Scope() string {
	if g.live {
		return g.account + ":live"
	}
	return g.account + ":test"
}

func (g *Gateway) Allows(currency string, cents int64) bool {
	return amountLimits[currency].Allows(cents)
}

func (g *Gateway) SupportsCurrency(currency string) bool {
	return amountLimits[currency].Valid()
}

func (g *Gateway) SupportsExtendedLocales() bool { return true }
func (g *Gateway) SupportsCheckoutLocale() bool  { return true }

func (g *Gateway) AllowsReturnURL(raw string) bool {
	origin, err := url.Parse(raw)
	return err == nil && origin.Hostname() != "" && origin.User == nil &&
		(origin.Scheme == "https" || (!g.live && origin.Scheme == "http"))
}

func (g *Gateway) Create(ctx context.Context, charge paymentgateways.Charge) (paymentgateways.Session, error) {
	if !g.Allows(charge.Currency, charge.Cents) {
		return paymentgateways.Session{}, errors.New("Stripe amount is outside the configured limits")
	}
	if !g.AllowsReturnURL(charge.ReturnURL) {
		return paymentgateways.Session{}, errors.New("Stripe return URL is invalid")
	}
	if err := g.verifyAccount(ctx); err != nil {
		return paymentgateways.Session{}, err
	}
	data := url.Values{
		"mode": {"payment"}, "ui_mode": {"hosted_page"}, "client_reference_id": {charge.Reference},
		"payment_intent_data[metadata][retepromo_attempt]": {charge.Reference},
		"success_url": {charge.ReturnURL}, "cancel_url": {charge.ReturnURL},
		"expires_at": {strconv.FormatInt(charge.ExpiresAt.Unix(), 10)}, "allowed_payment_method_types[0]": {"card"},
		"line_items[0][quantity]": {"1"}, "line_items[0][price_data][currency]": {strings.ToLower(charge.Currency)},
		"line_items[0][price_data][unit_amount]":        {strconv.FormatInt(charge.Cents, 10)},
		"line_items[0][price_data][product_data][name]": {charge.Label},
		"adaptive_pricing[enabled]":                     {"false"},
	}
	switch charge.Presentation {
	case "", paymentgateways.HostedPresentation:
	case paymentgateways.ElementsPresentation:
		if g.elementsKey == "" || charge.Email == "" {
			return paymentgateways.Session{}, errors.New("Stripe Elements is unavailable")
		}
		data.Set("ui_mode", "elements")
		data.Set("return_url", charge.ReturnURL)
		data.Set("customer_email", charge.Email)
		data.Del("success_url")
		data.Del("cancel_url")
	default:
		return paymentgateways.Session{}, errors.New("invalid Stripe presentation")
	}
	switch charge.Locale {
	case "":
	case "it", "en", "fr", "de", "es":
		data.Set("locale", charge.Locale)
	default:
		return paymentgateways.Session{}, errors.New("invalid Stripe Checkout locale")
	}
	var response stripeSession
	if err := g.request(ctx, http.MethodPost, "/checkout/sessions", data, charge.Reference, &response); err != nil {
		return paymentgateways.Session{}, err
	}
	if response.Status == "complete" && response.Payment == "paid" {
		return g.Inspect(ctx, response.ID)
	}
	return g.normalize(response)
}

func (g *Gateway) Inspect(ctx context.Context, id string) (paymentgateways.Session, error) {
	response, err := g.inspect(ctx, id)
	if err != nil {
		return paymentgateways.Session{}, err
	}
	return g.normalize(response)
}

func (g *Gateway) InspectElements(ctx context.Context, id string) (paymentgateways.Session, string, error) {
	if g.elementsKey == "" {
		return paymentgateways.Session{}, "", errors.New("Stripe Elements is unavailable")
	}
	response, err := g.inspect(ctx, id)
	if err != nil {
		return paymentgateways.Session{}, "", err
	}
	session, err := g.normalize(response)
	if err != nil || session.Presentation != paymentgateways.ElementsPresentation || session.State != paymentgateways.Open {
		return session, "", err
	}
	return session, response.ClientSecret, nil
}

func (g *Gateway) inspect(ctx context.Context, id string) (stripeSession, error) {
	var response stripeSession
	if !g.validSessionID(id) {
		return response, errors.New("Stripe Checkout Session identifier is invalid")
	}
	if err := g.verifyAccount(ctx); err != nil {
		return response, err
	}
	query := url.Values{"expand[]": {"payment_intent.latest_charge"}}
	if err := g.request(ctx, http.MethodGet, "/checkout/sessions/"+id+"?"+query.Encode(), nil, "", &response); err != nil {
		return response, err
	}
	if response.ID != id {
		return stripeSession{}, errors.New("Stripe Checkout Session identifier changed")
	}
	return response, nil
}

// Verify checks the account without creating a checkout session or a charge.
// Webhook signing is confirmed separately by receiving a valid event.
func (g *Gateway) Verify(ctx context.Context, _ string) error {
	return g.verifyAccount(ctx)
}

func (g *Gateway) verifyAccount(ctx context.Context) error {
	if g.checked.Load() {
		return nil
	}
	var account struct {
		ID string `json:"id"`
	}
	if err := g.request(ctx, http.MethodGet, "/account", nil, "", &account); err != nil {
		return err
	}
	if account.ID != g.account {
		return errors.New("Stripe account does not match server configuration")
	}
	g.checked.Store(true)
	return nil
}

func (g *Gateway) request(ctx context.Context, method, path string, data url.Values, key string, result any) error {
	var body io.Reader
	if data != nil {
		body = strings.NewReader(data.Encode())
	}
	request, err := http.NewRequestWithContext(ctx, method, apiBase+path, body)
	if err != nil {
		return errors.New("invalid Stripe request")
	}
	request.SetBasicAuth(g.secret, "")
	request.Header.Set("Stripe-Version", apiVersion)
	if data != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if key != "" {
		request.Header.Set("Idempotency-Key", key)
	}
	response, err := g.client.Do(request)
	if err != nil {
		return errors.New("Stripe connection failed")
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("Stripe returned HTTP %d", response.StatusCode)
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxPayload+1))
	if err != nil || len(payload) > maxPayload || json.Unmarshal(payload, result) != nil {
		return errors.New("invalid Stripe response")
	}
	return nil
}

type stripeSession struct {
	ID           string          `json:"id"`
	Object       string          `json:"object"`
	Reference    string          `json:"client_reference_id"`
	Intent       json.RawMessage `json:"payment_intent"`
	Mode         string          `json:"mode"`
	Status       string          `json:"status"`
	Payment      string          `json:"payment_status"`
	Currency     string          `json:"currency"`
	Amount       int64           `json:"amount_total"`
	Live         bool            `json:"livemode"`
	URL          string          `json:"url"`
	UIMode       string          `json:"ui_mode"`
	ClientSecret string          `json:"client_secret"`
}

func (g *Gateway) normalize(input stripeSession) (paymentgateways.Session, error) {
	session := paymentgateways.Session{ID: input.ID, Reference: input.Reference, Currency: strings.ToUpper(input.Currency), Cents: input.Amount}
	if !g.validSessionID(input.ID) || input.Object != "checkout.session" || input.Live != g.live || input.Mode != "payment" {
		return session, errors.New("Stripe returned a Checkout Session from an unexpected environment")
	}
	switch input.UIMode {
	case "", "hosted", "hosted_page":
	case "elements":
		session.Presentation = paymentgateways.ElementsPresentation
	default:
		return session, errors.New("Stripe returned an unexpected Checkout presentation")
	}
	switch {
	case input.Status == "complete" && input.Payment == "paid":
		intent, err := input.capturedIntent()
		if err != nil {
			return session, err
		}
		session.Intent = intent
		session.State = paymentgateways.Paid
	case input.Status == "expired" && input.Payment == "unpaid":
		session.State = paymentgateways.Expired
	case input.Status == "complete" && input.Payment == "unpaid":
		session.State = paymentgateways.Processing
	case input.Status == "open" && input.Payment == "unpaid" &&
		((session.Presentation == paymentgateways.ElementsPresentation && input.URL == "") ||
			(session.Presentation == "" && safeHostedURL(input.URL, input.ID))):
		session.State, session.URL = paymentgateways.Open, input.URL
	default:
		return session, errors.New("Stripe Checkout Session is inconsistent")
	}
	return session, nil
}

func (input stripeSession) capturedIntent() (string, error) {
	var intent struct {
		ID             string `json:"id"`
		Live           bool   `json:"livemode"`
		Status         string `json:"status"`
		Currency       string `json:"currency"`
		Amount         int64  `json:"amount"`
		AmountReceived int64  `json:"amount_received"`
		LatestCharge   struct {
			ID             string `json:"id"`
			Live           bool   `json:"livemode"`
			Paid           bool   `json:"paid"`
			Currency       string `json:"currency"`
			AmountCaptured int64  `json:"amount_captured"`
		} `json:"latest_charge"`
	}
	if json.Unmarshal(input.Intent, &intent) != nil || !intentID.MatchString(intent.ID) ||
		intent.Live != input.Live || intent.Status != "succeeded" || !strings.EqualFold(intent.Currency, input.Currency) ||
		input.Amount <= 0 || intent.Amount != input.Amount || intent.AmountReceived != input.Amount {
		return "", errors.New("Stripe PaymentIntent does not confirm the Checkout amount")
	}
	charge := intent.LatestCharge
	if !chargeID.MatchString(charge.ID) || charge.Live != input.Live || !charge.Paid ||
		!strings.EqualFold(charge.Currency, input.Currency) || charge.AmountCaptured != input.Amount {
		return "", errors.New("Stripe Charge does not confirm the captured amount")
	}
	return intent.ID, nil
}

func (g *Gateway) validSessionID(id string) bool {
	prefix := "cs_test_"
	if g.live {
		prefix = "cs_live_"
	}
	return strings.HasPrefix(id, prefix) && sessionID.MatchString(id)
}

func safeHostedURL(raw, id string) bool {
	target, err := url.Parse(raw)
	return err == nil && target.Scheme == "https" && target.Host == "checkout.stripe.com" && target.User == nil &&
		(target.Path == "/c/pay/"+id || target.Path == "/g/pay/"+id) && len(raw) <= 8192
}

func (g *Gateway) Event(body []byte, signature string, now time.Time) (paymentgateways.Event, error) {
	var result paymentgateways.Event
	if len(body) > maxPayload || !g.validSignature(body, signature, now) {
		return result, paymentgateways.ErrInvalidEvent
	}
	var event struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		Live    bool   `json:"livemode"`
		Account string `json:"account"`
		Data    struct {
			Object struct {
				ID       string            `json:"id"`
				Ref      string            `json:"client_reference_id"`
				Intent   string            `json:"payment_intent"`
				Metadata map[string]string `json:"metadata"`
			} `json:"object"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &event) != nil || !eventID.MatchString(event.ID) || event.Live != g.live ||
		(event.Account != "" && event.Account != g.account) {
		return result, paymentgateways.ErrInvalidEvent
	}
	switch event.Type {
	case "checkout.session.completed", "checkout.session.expired", "checkout.session.async_payment_succeeded", "checkout.session.async_payment_failed":
		if !g.validSessionID(event.Data.Object.ID) {
			return result, paymentgateways.ErrInvalidEvent
		}
		return paymentgateways.Event{ID: event.ID, SessionID: event.Data.Object.ID, Reference: event.Data.Object.Ref}, nil
	case "refund.created", "refund.updated", "refund.failed", "charge.refunded":
		if event.Data.Object.Intent == "" {
			return result, nil
		}
		if !intentID.MatchString(event.Data.Object.Intent) {
			return result, paymentgateways.ErrInvalidEvent
		}
		return paymentgateways.Event{ID: event.ID, IntentID: event.Data.Object.Intent, Reference: event.Data.Object.Metadata["retepromo_attempt"]}, nil
	default:
		return result, nil
	}
}

func (g *Gateway) validSignature(body []byte, header string, now time.Time) bool {
	if len(header) > 4096 {
		return false
	}
	var stamp string
	var signatures []string
	for pair := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(pair), "=")
		if key == "t" {
			if stamp != "" {
				return false
			}
			stamp = value
		}
		if key == "v1" {
			signatures = append(signatures, value)
		}
	}
	timestamp, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || len(signatures) > 10 || timestamp < now.Unix()-300 || timestamp > now.Unix()+300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(g.signingSecret))
	io.WriteString(mac, stamp+".")
	mac.Write(body)
	expected := mac.Sum(nil)
	for _, signature := range signatures {
		actual, err := hex.DecodeString(signature)
		if err == nil && hmac.Equal(expected, actual) {
			return true
		}
	}
	return false
}
