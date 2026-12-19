package shops

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"app/internal/mediaquota"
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
	if err != nil || email.Address != c.Contact || len(c.Contact) > 254 || strings.TrimSpace(c.Customer) == "" || strings.TrimSpace(c.Plan) == "" || c.QuotaMiB < 0 || c.QuotaMiB > mediaquota.MaxMiB || !shopmodules.ValidSelection(c.Included, nil) {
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
func (c Contract) state(today, cutoff string) string {
	if c.Version == 0 {
		return "Da assegnare"
	}

	if today < c.Starts {
		return "Programmato"
	}
	if c.Ends != "" {
		if today > c.Ends {
			return "Scaduto"
		}
		if cutoff >= c.Ends {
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
	var policy *os.File
	if c.QuotaMiB != s.Contract.QuotaMiB {
		root := filepath.Join(n.root, s.ID, "media")
		policy, err = mediaquota.Lock(ctx, root)
		if err != nil {
			return Contract{}, err
		}
		defer policy.Close()
		if err = mediaquota.Set(policy, c.QuotaMiB); err != nil {
			return Contract{}, mediaquota.ErrPolicy
		}
	}
	tag, err := conn.Exec(ctx, `WITH changed AS (UPDATE public.managed_shops SET contract=$1
 WHERE id=$2 AND coalesce((contract->>'version')::bigint,0)=$3 AND removal='' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action,detail) SELECT domain,$4,$5,$6 FROM changed`, c, s.ID, s.Contract.Version, actor, action, c.Ends)
	if err != nil || tag.RowsAffected() != 1 {
		if policy != nil {
			// A lost connection can hide a committed change. Reconcile before releasing writers.
			verify, cancel := context.WithTimeout(n.life, 5*time.Second)
			defer cancel()
			var saved Contract
			e := n.registry.QueryRow(verify, "SELECT contract FROM public.managed_shops WHERE id=$1 FOR UPDATE", s.ID).Scan(&saved)
			if e != nil || mediaquota.Set(policy, saved.QuotaMiB) != nil {
				if removeErr := os.Remove(filepath.Join(policy.Name(), "limit")); removeErr != nil {
					slog.Error("Verifica quota media necessaria", "domain", domain)
				}
				return Contract{}, mediaquota.ErrPolicy
			}
			s.Contract = saved
			n.mu.Lock()
			n.stores[domain] = s
			n.mu.Unlock()
		}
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
	root := filepath.Join(n.root, s.ID, "media")
	lock, err := mediaquota.Lock(ctx, root)
	if err != nil {
		return 0, err
	}
	defer lock.Close()
	return mediaquota.Recount(ctx, root)
}

// Snapshot registry identities before doing any filesystem work. A busy or
// unavailable shop must not prevent results for the rest of the batch.
func (n *Network) MediaSpaces(ctx context.Context, refs map[string]bool) map[string]*mediaquota.Space {
	result := make(map[string]*mediaquota.Space, len(refs))
	for ref := range refs {
		result[ref] = nil
	}
	type target struct{ ref, id string }
	targets := make([]target, 0, len(refs))
	n.mu.RLock()
	for _, s := range n.stores {
		if refs[s.Reference] && s.Removal == "" && identifier.MatchString(s.ID) {
			targets = append(targets, target{s.Reference, s.ID})
		}
	}
	n.mu.RUnlock()
	jobs := make(chan target, len(targets))
	for _, t := range targets {
		jobs <- t
	}
	close(jobs)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for range min(4, len(refs)) {
		wg.Go(func() {
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				space := n.shopMediaSpace(ctx, job.id)
				mu.Lock()
				result[job.ref] = space
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return result
}

func (n *Network) shopMediaSpace(ctx context.Context, id string) *mediaquota.Space {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	root := filepath.Join(n.root, id, "media")
	lock, err := mediaquota.Lock(ctx, root)
	if err != nil {
		return nil
	}
	defer lock.Close()
	space, err := mediaquota.Read(ctx, root, lock)
	if err != nil {
		return nil
	}
	return space
}
