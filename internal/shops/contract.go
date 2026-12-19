package shops

import (
	"context"
	"errors"
	"io/fs"
	"net/mail"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/shopmodules"
)

type Contract struct {
	Customer string   `json:"customer"`
	Contact  string   `json:"contact"`
	Code     string   `json:"code"`
	Plan     string   `json:"plan"`
	Included []string `json:"included"`
	Starts   string   `json:"starts"`
	Ends     string   `json:"ends"`
	Trial    bool     `json:"trial"`
	QuotaMiB int64    `json:"quotaMiB"`
	Version  int64    `json:"version"`
}

var ErrContract = errors.New("Verifica cliente, email, piano, moduli, quota e date del contratto.")

func (c Contract) valid() bool {
	email, err := mail.ParseAddress(c.Contact)
	if err != nil || email.Address != c.Contact || len(c.Contact) > 254 || strings.TrimSpace(c.Customer) == "" || strings.TrimSpace(c.Plan) == "" || c.QuotaMiB < 0 || c.QuotaMiB > 100000000 || !shopmodules.ValidSelection(c.Included, nil) {
		return false
	}
	for _, v := range []string{c.Customer, c.Plan, c.Code} {
		if utf8.RuneCountInString(v) > 160 || strings.ContainsAny(v, "\r\n\x00") {
			return false
		}
	}
	start, err := time.Parse(time.DateOnly, c.Starts)
	if err != nil || start.Year() < 1 {
		return false
	}
	if c.Ends == "" {
		return !c.Trial
	}
	end, err := time.Parse(time.DateOnly, c.Ends)
	return err == nil && !end.Before(start)
}
func (c Contract) state(now time.Time) string {
	if c.Version == 0 {
		return "Da assegnare"
	}
	today := now.Format(time.DateOnly)
	if today < c.Starts {
		return "Programmato"
	}
	if c.Ends != "" {
		if today > c.Ends {
			return "Scaduto"
		}
		if now.AddDate(0, 0, 30).Format(time.DateOnly) >= c.Ends {
			return "In scadenza"
		}
	}
	if c.Trial {
		return "In prova"
	}
	return "Attivo"
}

func (n *Network) SaveContract(ctx context.Context, domain, reference string, c Contract, renew bool, actor int64) (Contract, error) {
	if !c.valid() || actor <= 0 {
		return Contract{}, ErrContract
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return Contract{}, err
	}
	defer conn.Close(context.Background())
	if s.Removal != "" || c.Version != s.Contract.Version {
		return Contract{}, ErrDomain
	}
	action := "Scheda commerciale aggiornata"
	if renew {
		if c.Version == 0 || s.Contract.Ends == "" || c.Ends <= s.Contract.Ends || c.Starts != s.Contract.Starts {
			return Contract{}, ErrContract
		}
		action = "Contratto rinnovato"
	}
	c.Version++
	tag, err := conn.Exec(ctx, `WITH changed AS (UPDATE public.managed_shops SET contract=$1
 WHERE id=$2 AND coalesce((contract->>'version')::bigint,0)=$3 AND removal='' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action,detail) SELECT domain,$4,$5,$6 FROM changed`, c, s.ID, s.Contract.Version, actor, action, c.Ends)
	if err != nil || tag.RowsAffected() != 1 {
		return Contract{}, ErrDomain
	}
	s.Contract = c
	n.mu.Lock()
	n.stores[domain] = s
	n.mu.Unlock()
	return c, nil
}

func (n *Network) MediaUsage(ctx context.Context, domain, ref string) (int64, error) {
	n.mu.RLock()
	s, ok := n.stores[domain]
	n.mu.RUnlock()
	if !ok || s.Reference != ref || !identifier.MatchString(s.ID) {
		return 0, ErrDomain
	}
	var bytes int64
	err := filepath.WalkDir(filepath.Join(n.root, s.ID, "media"), func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return ErrDomain
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		bytes += info.Size()
		return nil
	})
	return bytes, err
}
