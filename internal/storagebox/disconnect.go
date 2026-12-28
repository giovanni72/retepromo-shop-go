package storagebox

import (
	"context"
	"os"
	"time"
)

const disconnectedURL = "disconnected"

func (v Repository) Disconnected() bool { return v.URL == disconnectedURL }

func (m Manager) disconnect(ctx context.Context, p *Profile) AccountStatus {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, v := range m.repo(p).Repositories() {
		lock, e := v.Lock(ctx)
		if e != nil {
			return AccountStatus{Error: "busy"}
		}
		defer lock.Close()
	}
	var e error
	if replaceFile(m.dir("settings"), []byte("SHOPS_BOX_DISCONNECTED="+p.ID+"\n")) != nil {
		return AccountStatus{Error: "profile"}
	}
	if e = os.Remove(m.dir(p.ID, "identity")); e != nil && !os.IsNotExist(e) {
		return AccountStatus{Error: "profile"}
	}
	return m.Status()
}
