package shops

import (
	"context"
	"net/http"
	"path"
	"strings"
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
	tag, err := conn.Exec(ctx, `WITH changed AS (UPDATE public.managed_shops SET storefront=$1
 WHERE id=$2 AND storefront=$3 AND removal='' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action) SELECT domain,$4,$5 FROM changed`, next, s.ID, previous, actor, labels[next])
	if err != nil || tag.RowsAffected() != 1 {
		return ErrDomain
	}
	s.Storefront = next
	n.mu.Lock()
	n.stores[domain] = s
	n.mu.Unlock()
	return nil
}
