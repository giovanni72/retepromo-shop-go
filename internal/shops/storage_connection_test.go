package shops

import (
	"app/internal/storagebox"
	"strings"
	"testing"
	"time"
)

func TestReplaceStorage(t *testing.T) {
	old := storagebox.Profile{ID: strings.Repeat("b", 24), Account: storagebox.Account{User: "u1-sub2"}}
	p := storagebox.Profile{ID: strings.Repeat("a", 24), PublicKey: storagebox.HetznerHostKey, Account: storagebox.Account{User: "u1-sub1", Host: "u1-sub1.your-storagebox.de", Recipient: "age1" + strings.Repeat("a", 58)}}
	for _, stale := range []bool{true, false} {
		authorized := false
		result := connectStorage(p.Account, old.ID, func(r storagebox.Action) (*storagebox.AccountStatus, error) {
			now := time.Now()
			switch r.Operation {
			case "replace":
				if !r.Valid() || r.ID != old.ID {
					t.Fatal("unbound replacement")
				}
			case "test":
				p.Tested = &now
			case "activate":
				p.Snapshot = "ok"
				return &storagebox.AccountStatus{Active: &p}, nil
			default:
				t.Fatal("unexpected action")
			}
			active := old
			if stale {
				active.ID = "changed"
			}
			return &storagebox.AccountStatus{Active: &active, Pending: &p}, nil
		}, func(*storagebox.Profile) error { authorized = true; return nil })
		if stale == authorized || stale && result.Error != "stale" || !stale && result.Active == nil {
			t.Fatal("replacement", result.Error)
		}
	}
}
func TestConnectStorage(t *testing.T) {
	a := storagebox.Account{User: "u1-sub1", Host: "u1-sub1.your-storagebox.de", Recipient: "age1" + strings.Repeat("a", 58)}
	for _, stop := range []string{"authorization", "sftp", "verify", ""} {
		var actions []string
		p := storagebox.Profile{ID: strings.Repeat("a", 24), Account: a, PublicKey: storagebox.HetznerHostKey}
		s := connectStorage(a, "", func(r storagebox.Action) (*storagebox.AccountStatus, error) {
			actions = append(actions, r.Operation)
			if !r.Valid() {
				t.Fatal("invalid action")
			}
			now := time.Now()
			if r.Operation == "test" && stop != "sftp" {
				p.Tested = &now
			}
			if r.Operation == "activate" {
				if p.Tested == nil {
					t.Fatal("untested")
				}
				if stop != "verify" {
					p.Snapshot = "snapshot"
				}
				return &storagebox.AccountStatus{Active: &p}, nil
			}
			return &storagebox.AccountStatus{Pending: &p}, nil
		}, func(profile *storagebox.Profile) error {
			actions = append(actions, "authorize")
			if profile.PublicKey != p.PublicKey {
				t.Fatal("wrong key")
			}
			if stop == "authorization" {
				return ErrBackup
			}
			return nil
		})
		if s.Error != stop || stop == "" && (s.Active == nil || strings.Join(actions, ",") != "prepare,authorize,test,activate") || stop == "authorization" && len(actions) != 2 {
			t.Fatal(s, actions)
		}
	}
}
