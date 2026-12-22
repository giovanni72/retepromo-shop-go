package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/services"
	"go.laravel.com/config"
)

// The synthetic endpoint exists only in this test factory. The real tenant
// dispatcher must drain these requests before exporting its PostgreSQL dump.
type moveLoad struct {
	failOpening atomic.Bool
	openings    atomic.Int64
	budget      atomic.Int64
	entered     chan struct{}
	release     chan struct{}
}

func (l *moveLoad) open(ctx context.Context, env *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
	if env.String("APP_URL") == "http://recovery.test" && l.failOpening.Load() {
		return nil, fmt.Errorf("guasto simulato")
	}
	if env.String("APP_URL") == "http://plan.test" {
		l.openings.Add(1)
		if deadline, ok := ctx.Deadline(); ok {
			l.budget.Store(int64(time.Until(deadline)))
		}
	}
	// Exercise the real catalog socket and module capability checks on both nodes.
	var catalog *services.CentralCatalog
	if root := env.String("SHOP_MODULE_ROOT"); root != "" {
		entries, err := shopmodules.Load(root)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.ID == shopmodules.CentralCatalog && entry.Enabled {
				client, e := shopmodules.NewCentralClient(root, entry)
				if e != nil {
					return nil, e
				}
				catalog = &services.CentralCatalog{Client: client, Context: func(ctx context.Context) context.Context { return ctx }}
			}
		}
	}
	site, err := openShopWithCatalog(ctx, env, first, report, catalog)
	if err != nil {
		return nil, err
	}
	next := site.Handler
	site.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/test-load" || r.Host != "other.test" {
			next.ServeHTTP(w, r)
			return
		}
		i, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil || i < 1 || i > loadCount {
			w.WriteHeader(400)
			return
		}
		select {
		case <-l.release:
		default:
			l.entered <- struct{}{}
			select {
			case <-l.release:
			case <-time.After(10 * time.Second):
				w.WriteHeader(504)
				return
			}
		}
		if err := simulatePurchase(r.Context(), site.Pools["management"], i); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.WriteHeader(204)
	})
	return site, nil
}

const loadCount = 12

func simulatePurchase(ctx context.Context, pool *sql.DB, i int) error {
	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ref := fmt.Sprintf("load-%d", i)
	var order int64
	err = tx.QueryRowContext(ctx, `INSERT INTO shop_orders(cart_id,cart_revision,created_at,gross_cents,snapshot,payment_status,paid_at)
 VALUES($1,1,now(),1220,'{"test":true}','paid',now())
 ON CONFLICT(cart_id,cart_revision) DO NOTHING RETURNING id`, 9000+i).Scan(&order)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil {
		if _, err = tx.ExecContext(ctx, `INSERT INTO shop_payment_attempts(order_id,provider_id,provider_scope,reference,return_url,label,currency,amount_cents,expires_at,created_at,state)
 VALUES($1,'stripe','acct_demo:test',$2,'https://example.test/receipt','Test','EUR',1220,now()+interval '1 hour',now(),'paid')`, order, ref); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO shop_payment_events(attempt_id,provider_id,provider_scope,event_id,created_at)
 SELECT id,provider_id,provider_scope,reference,now() FROM shop_payment_attempts WHERE reference=$1 ON CONFLICT DO NOTHING`, ref); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO catalog_products(name,model,slug,status,tax_class_id,price_cents,stock)
 VALUES('Import',$1,$1,'published',(SELECT min(id) FROM catalog_tax_classes),101,10) ON CONFLICT(model) DO NOTHING`, ref); err != nil {
		return err
	}
	return tx.Commit()
}

func loadRequests(n *shops.Network) func(*testing.T) {
	results := make(chan *httptest.ResponseRecorder, loadCount)
	for i := 1; i <= loadCount; i++ {
		go func() {
			w := httptest.NewRecorder()
			n.Handler(nil).ServeHTTP(w, httptest.NewRequest("POST", fmt.Sprintf("http://other.test/test-load?id=%d", i), nil))
			results <- w
		}()
	}
	return func(t *testing.T) {
		t.Helper()
		for range loadCount {
			select {
			case w := <-results:
				if w.Code != 204 {
					t.Fatalf("carico %d %s", w.Code, w.Body.String())
				}
			case <-time.After(10 * time.Second):
				t.Fatal("attesa richieste")
			}
		}
	}
}

func readiness(n *shops.Network, domain string) int {
	w := httptest.NewRecorder()
	n.Handler(nil).ServeHTTP(w, httptest.NewRequest("GET", "http://"+domain+"/health/ready", nil))
	return w.Code
}
