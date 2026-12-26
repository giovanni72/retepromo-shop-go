package shops

import (
	"net/http"
	"net/netip"
	"time"
)

// Each tenant's traffic object owns its own fixed window. The release proxy
// replaces the forwarding header; untrusted callers cannot choose their IP.
func (t *traffic) allowAIStatus(r *http.Request, proxy bool, now time.Time) bool {
	if t == nil {
		return false
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	ip := peer.Addr().Unmap()
	if err != nil {
		ip, _ = netip.ParseAddr(r.RemoteAddr)
	}
	if proxy && ip.IsLoopback() {
		if forwarded, e := netip.ParseAddr(r.Header.Get("X-Forwarded-For")); e == nil {
			ip = forwarded.Unmap()
		}
	}
	if ip.Is6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !now.Before(t.aiReset) {
		t.aiReset = now.Add(time.Minute)
		t.aiHits = make(map[string]uint8)
	}
	key := ip.String()
	if t.aiHits[key] >= 60 || len(t.aiHits) >= 4096 && t.aiHits[key] == 0 {
		return false
	}
	t.aiHits[key]++
	return true
}
