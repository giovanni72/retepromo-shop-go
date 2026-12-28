package shops

import (
	"app/internal/storagebox"
	"context"
)

func (n *Network) ConnectStorage(ctx context.Context, node string, a storagebox.Account, password string, actor int64, replace string) storagebox.AccountStatus {
	return connectStorage(a, replace, func(action storagebox.Action) (*storagebox.AccountStatus, error) {
		return n.StorageAccount(ctx, node, action, actor)
	}, func(p *storagebox.Profile) error {
		err := storagebox.Authorize(ctx, a, p.PublicKey, password)
		password = ""
		return err
	})
}

func connectStorage(a storagebox.Account, replace string, apply func(storagebox.Action) (*storagebox.AccountStatus, error), authorize func(*storagebox.Profile) error) storagebox.AccountStatus {
	fail := func(code string) storagebox.AccountStatus { return storagebox.AccountStatus{Error: code} }
	action := storagebox.Action{Operation: "prepare", Account: a}
	if replace != "" {
		action.Operation = "replace"
		action.ID = replace
	}
	s, e := apply(action)
	if e != nil || s == nil {
		return fail("unavailable")
	}
	if s.Error != "" {
		return *s
	}
	p := s.Pending
	if (s.Active != nil && (replace == "" || s.Active.ID != replace)) || (s.Active == nil && replace != "") || p == nil || p.Account != a || !storagebox.ValidPublicKey(p.PublicKey) {
		return fail("stale")
	}
	if authorize(p) != nil {
		return fail("authorization")
	}
	for _, op := range []string{"test", "activate"} {
		s, e = apply(storagebox.Action{Operation: op, ID: p.ID})
		if e != nil || s == nil {
			return fail("unavailable")
		}
		if s.Error != "" {
			return *s
		}
		if op == "test" && (s.Pending == nil || s.Pending.ID != p.ID || s.Pending.Account != a || s.Pending.Tested == nil || s.Pending.PublicKey != p.PublicKey) {
			return fail("sftp")
		}
	}
	if s.Active == nil || s.Active.ID != p.ID || s.Active.PublicKey != p.PublicKey || s.Active.Account != a || s.Active.Snapshot == "" {
		return fail("verify")
	}
	return *s
}
