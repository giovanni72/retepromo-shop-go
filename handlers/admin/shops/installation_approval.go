package shops

import (
	"app/internal/vps"
	"crypto/rand"
	"sync"
	"time"
)

type installationScope struct {
	actor                                  int64
	session, action, ip, user, fingerprint string
	port                                   int
}
type installationGrant struct {
	scope installationScope
	until time.Time
}

var installationGrants sync.Map

func scopeFor(actor int64, session string, r vps.Request) installationScope {
	return installationScope{actor, session, r.Action, r.IP, r.User, r.Fingerprint, r.Port}
}
func issueApproval(scope installationScope) string {
	if scope.session == "" || scope.fingerprint == "" {
		return ""
	}
	token := rand.Text()
	const lifetime = 10 * time.Minute
	installationGrants.Store(token, installationGrant{scope, time.Now().Add(lifetime)})
	time.AfterFunc(lifetime, func() { installationGrants.Delete(token) })
	return token
}
func consumeApproval(token string, scope installationScope) bool {
	value, ok := installationGrants.LoadAndDelete(token)
	if !ok {
		return false
	}
	g := value.(installationGrant)
	return (scope.action == "inspect" || scope.action == "install") && scope == g.scope && time.Now().Before(g.until)
}
