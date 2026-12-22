package shops

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func serviceRequest(r *http.Request) bool {
	p := r.URL.Path
	if strings.Contains(p, "\\") || strings.TrimSuffix(p, "/") != path.Clean(p) {
		return false
	}
	if p == "/admin" || strings.HasPrefix(p, "/admin/") {
		return true
	}
	if r.Method == http.MethodPost {
		return p == "/api/payments/stripe/webhook" || p == "/api/payments/payment-paypal/webhook"
	}
	return (r.Method == http.MethodGet || r.Method == http.MethodHead) && (strings.HasPrefix(p, "/build/") || p == "/health/live")
}

func (n *Network) SetStorefront(ctx context.Context, domain, reference, previous, next string, actor int64) error {
	labels := map[string]string{"": "Vetrina riattivata", "suspended": "Vetrina sospesa", "maintenance": "Manutenzione avviata"}
	if actor <= 0 || labels[next] == "" || previous == next {
		return ErrDomain
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if s.Removal != "" || s.Storefront != previous {
		return ErrDomain
	}
	err = n.writeSetting(conn, &s, `WITH changed AS (UPDATE public.managed_shops SET storefront=$1
 WHERE id=$2 AND storefront=$3 AND removal='' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action) SELECT domain,$4,$5 FROM changed`, next, s.ID, previous, actor, labels[next])
	if err == nil {
		s.Storefront = next
	}
	n.mu.Lock()
	n.stores[domain] = s
	n.mu.Unlock()
	return err
}

// The caller holds the domain lock. A lost acknowledgement can leave the
// registry ahead of the running shop even when Exec returns an error.
func (n *Network) writeSetting(conn *pgx.Conn, s *Store, query string, args ...any) error {
	ctx, cancel := context.WithTimeout(n.life, 10*time.Second)
	defer cancel()
	tag, err := conn.Exec(ctx, query, args...)
	if err == nil && tag.RowsAffected() == 1 {
		return nil
	}
	if err == nil {
		err = ErrDomain
	}

	read, stop := context.WithTimeout(n.life, 5*time.Second)
	defer stop()
	if conn.IsClosed() || ctx.Err() != nil {
		conn.Close(read)
		_, fresh, e := n.managed(read, s.Domain, s.Reference)
		if e != nil {
			return errors.Join(err, e)
		}
		defer fresh.Close(context.Background())
		conn = fresh
	}
	var mode, front string
	e := conn.QueryRow(read, `SELECT ssr_mode,storefront FROM public.managed_shops
 WHERE id=$1 AND domain=$2 AND assignment_generation=$3 AND removal='' AND node_id='local' AND hold=''`, s.ID, s.Domain, s.Generation).Scan(&mode, &front)
	if e != nil {
		return errors.Join(err, e)
	}
	s.SSRMode, s.Storefront = mode, front
	return err
}
