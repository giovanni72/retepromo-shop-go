package shops

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"runtime"
	"time"
)

type RenderStatus struct {
	State     string `json:"state"`
	MeanMS    uint64 `json:"meanMS"`
	Fallbacks uint64 `json:"fallbacks"`
}

func (n *Network) renderEnabled(s Store) bool {
	return s.SSRMode == "on" || s.SSRMode == "" && n.options(s.Domain).SSR
}

func (n *Network) ensureRenderer(ctx context.Context) {
	if runtime.GOOS != "linux" || !n.startRenderer || n.ssrURL != "http://127.0.0.1:13714" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, "systemctl", "--user", "start", "rp-shop-ssr.service").Run()
	// Standard installations name the unit differently from OrbStack previews.
	if failure, ok := err.(*exec.ExitError); ok && failure.ExitCode() == 5 {
		err = exec.CommandContext(ctx, "systemctl", "--user", "start", "retepromo-ssr.service").Run()
	}
	if err != nil {
		slog.Warn("Avvio SSR non riuscito", "error", err)
	}
}

// Caller holds n.mu for the lifetime of the instance.
func (n *Network) renderStatus(s Store) RenderStatus {
	site := n.sites[s.Domain]
	if !n.renderEnabled(s) {
		if site != nil && site.traffic != nil && site.traffic.renderer != nil {
			return RenderStatus{State: "Riavvio necessario"}
		}
		return RenderStatus{State: "Disattivato"}
	}
	if site != nil && site.traffic != nil && site.traffic.renderer == nil && s.Status != "unavailable" {
		return RenderStatus{State: "Riavvio necessario"}
	}
	if site == nil || site.traffic == nil || site.traffic.renderer == nil || s.Status == "unavailable" {
		return RenderStatus{State: "Inattivo"}
	}
	g := site.traffic.renderer.transport
	result := RenderStatus{State: "In attesa di richieste", Fallbacks: g.totalFallbacks.Load()}
	if count := g.renders.Load(); count > 0 {
		result.State = "Operativo"
		result.MeanMS = g.elapsed.Load() / count / uint64(time.Millisecond)
	}
	if g.degraded.Load() {
		result.State = "Degradato"
	}
	return result
}

func (n *Network) SetSSR(ctx context.Context, domain, ref, previous, next string, actor int64) error {
	labels := map[string]string{"": "Eredita", "on": "Attivo", "off": "Disattivato"}
	if actor <= 0 || labels[next] == "" || previous == next {
		return ErrDomain
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, ref)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if s.Removal != "" || s.SSRMode != previous {
		return ErrDomain
	}
	err = n.writeSetting(conn, &s, `WITH changed AS (UPDATE public.managed_shops SET ssr_mode=$1 WHERE id=$2 AND ssr_mode=$3 AND removal='' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action,detail) SELECT domain,$4,'Rendering SSR',$5 FROM changed`, next, s.ID, previous, actor, labels[next])
	if err == nil {
		s.SSRMode = next
	}
	n.mu.Lock()
	site := n.sites[domain]
	running := site != nil && site.traffic != nil && site.traffic.renderer != nil
	n.stores[domain] = s
	n.mu.Unlock()
	if running != n.renderEnabled(s) && (err == nil || s.SSRMode != previous) {
		return errors.Join(err, n.restartLocked(n.life, domain, ref, true))
	}
	return err
}
