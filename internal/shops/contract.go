package shops

import (
	"context"
	"crypto/rand"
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
	"github.com/jackc/pgx/v5"
)

var ErrContractPending = errors.New("Esito del salvataggio incerto. Verifica automatica del contratto in corso. Aggiorna la scheda prima di riprovare.")

type Contract struct {
	Operation    string             `json:"operation,omitempty"`
	Subscription *Subscription      `json:"subscription,omitempty"`
	Pending      *ScheduledContract `json:"pending,omitempty"`
	Customer     string             `json:"customer"`
	Contact      string             `json:"contact"`
	Code         string             `json:"code"`
	Plan         string             `json:"plan"`
	Included     []string           `json:"included"`
	Starts       string             `json:"starts"`
	Ends         string             `json:"ends"`
	Trial        bool               `json:"trial"`
	QuotaMiB     int64              `json:"quotaMiB"`
	Version      int64              `json:"version"`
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

func (n *Network) SaveContract(ctx context.Context, domain, reference string, c Contract, renew, confirmExcess bool, actor int64) (Contract, error) {
	return n.saveContract(ctx, domain, reference, c, renew, actor, ContractChange{ConfirmExcess: confirmExcess})
}

func (n *Network) SaveAssignedContract(ctx context.Context, a Administration, actor int64) (Contract, error) {
	if a.Generation < 1 {
		return Contract{}, ErrDomain
	}
	a.Change.generation = a.Generation
	return n.saveContract(ctx, a.Domain, a.Reference, a.Contract, a.Renew && a.Change.Action == "", actor, a.Change)
}

func (n *Network) SaveSubscription(ctx context.Context, domain, reference string, c Contract, change ContractChange, actor int64) (Contract, error) {
	return n.saveContract(ctx, domain, reference, c, false, actor, change)
}

func (n *Network) saveContract(ctx context.Context, domain, reference string, c Contract, renew bool, actor int64, change ContractChange) (_ Contract, resultErr error) {
	if actor <= 0 {
		return Contract{}, ErrContract
	}
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.lockManaged(ctx, domain, reference, true)
	if err != nil {
		return Contract{}, err
	}
	defer conn.Close(context.Background())
	// A module transition may have reopened the old instance before returning.
	// Mark the published store while the domain is still locked.
	defer func() {
		if errors.Is(resultErr, ErrContractPending) {
			n.mu.Lock()
			current := n.stores[domain]
			current.contractPending = true
			n.stores[domain] = current
			n.mu.Unlock()
		}
	}()
	if s.Removal != "" || c.Version != s.Contract.Version || change.generation != 0 && change.generation != s.Generation {
		return Contract{}, ErrDomain
	}
	operation := change.operation
	if operation == "" {
		operation = rand.Text()
	}
	if s.limitsPending {
		if err = n.repairContractLimits(ctx, s); err != nil {
			return Contract{}, err
		}
		s.limitsPending = false
	}
	if change.Action == "discard" {
		tag, e := conn.Exec(ctx, `UPDATE managed_plan_changes SET step='discarded',updated_at=now(),actor=$5 WHERE id=$1 AND shop_id=$2 AND version=$3 AND revision=$4 AND step IN ('requested','prepared') AND EXISTS(SELECT FROM managed_shops WHERE id=$2 AND coalesce((contract->>'version')::bigint,0)=$3)`, change.RetryID, s.ID, s.Contract.Version, s.Revision, actor)
		if e != nil || tag.RowsAffected() != 1 {
			return Contract{}, ErrRevision
		}
		n.Record(domain, actor, "Intervento sul piano abbandonato", s.Contract.Plan)
		return s.Contract, nil
	}
	if handled, e := n.resumeRegistered(ctx, conn, s, change); handled {
		return s.Contract, e
	}
	if change.Action == "retry" {
		var saved Contract
		var original ContractChange
		err = conn.QueryRow(ctx, `SELECT target,request FROM public.managed_plan_changes WHERE id=$1 AND shop_id=$2 AND version=$3 AND revision=$4 AND step IN ('requested','prepared')`, change.RetryID, s.ID, c.Version, s.Revision).Scan(&saved, &original)
		if err != nil {
			return Contract{}, ErrRevision
		}
		original.ConfirmExcess = original.ConfirmExcess || change.ConfirmExcess
		if change.generation != 0 && saved.Subscription != nil && original.Action == "assign" {
			original.approved = &saved.Subscription.Terms
		}
		change = original
		c = saved
		c.Version = s.Contract.Version
	}
	today := change.today
	if today == "" {
		today = time.Now().UTC().Format(time.DateOnly)
	}
	c, err = n.changeSubscription(ctx, s, c, change, actor, today)
	if err != nil {
		return Contract{}, err
	}
	if !c.valid() {
		return Contract{}, ErrContract
	}
	action := "Scheda commerciale aggiornata"
	if change.Action != "" {
		action = map[string]string{"renew": "Contratto rinnovato", "assign": "Piano assegnato", "schedule": "Cambio piano programmato", "cancel": "Cambio piano annullato", "apply": "Cambio piano applicato"}[change.Action]
	}
	if renew {
		if c.Version == 0 || s.Contract.Ends == "" || c.Ends <= s.Contract.Ends || c.Starts != s.Contract.Starts {
			return Contract{}, ErrContract
		}
		action = "Contratto rinnovato"
	}
	c.Version++
	c.Operation = operation
	confirm := change.ConfirmExcess
	if change.Action == "apply" && s.Contract.Pending != nil {
		confirm = confirm || s.Contract.Pending.ConfirmExcess
	}
	plan := &planTransition{target: c, actor: actor, action: action, confirm: confirm}
	updated := s
	updated.Contract = c
	if change.Action == "schedule" {
		future := s
		future.Contract = c.Pending.Next
		future.Modules = future.Contract.Included
		if err = n.checkPackages(ctx, future); err != nil {
			return Contract{}, err
		}
	}
	if c.Subscription != nil && (change.Action == "assign" || change.Action == "apply") {
		updated.Modules = append([]string{}, c.Included...)
		if !sameModules(updated.Modules, s.Modules) || !sameModules(effectiveModules(s), effectiveModules(updated)) {
			plan.change = &change
			if err = n.preflightChange(ctx, s, updated, confirm); err != nil {
				return Contract{}, err
			}
			modules := ModuleChange{Actor: actor, Revision: &s.Revision, Add: difference(updated.Modules, s.Modules), Remove: difference(s.Modules, updated.Modules)}
			_, err = n.changeModulesLocked(ctx, s, conn, modules, plan)
			if err != nil {
				return Contract{}, err
			}
			return c, nil
		}
		if err = n.checkPackages(ctx, updated); err != nil {
			return Contract{}, err
		}
		n.mu.RLock()
		site := n.sites[domain]
		n.mu.RUnlock()
		if !verifiedRuntime(ctx, site, updated, true) {
			return Contract{}, ErrPlanRuntime
		}
	}
	err = n.persistContract(ctx, conn, s, updated, ModuleChange{}, plan)
	if err != nil && !plan.committed {
		return Contract{}, err
	}
	updated.limitsPending = err != nil
	n.mu.Lock()
	n.stores[domain] = updated
	n.mu.Unlock()
	if err != nil {
		return Contract{}, ErrLimitsPending
	}
	return c, nil
}

func (n *Network) persistContract(ctx context.Context, conn *pgx.Conn, s, updated Store, modules ModuleChange, plan *planTransition) error {
	c, confirm, domain := updated.Contract, plan.confirm, s.Domain
	var err error
	var policy *os.File
	if c.QuotaMiB != s.Contract.QuotaMiB {
		root := filepath.Join(n.root, s.ID, "media")
		policy, err = mediaquota.Lock(ctx, root)
		if err != nil {
			return err
		}
		defer policy.Close()
		if c.QuotaMiB > 0 && (s.Contract.QuotaMiB == 0 || c.QuotaMiB < s.Contract.QuotaMiB) {
			used, e := mediaquota.Recount(ctx, root)
			if e != nil {
				return mediaquota.ErrPolicy
			}
			if e = checkReduction(s.Contract, c, "mediaMiB", "media (MiB)", (used+mediaquota.MiB-1)/mediaquota.MiB); e != nil && !confirm {
				return e
			}
		}
	}
	limits, err := n.prepareLimits(ctx, s, c, confirm)
	if err != nil {
		return err
	}
	defer limits.Conn().Close(context.Background())
	defer limits.Rollback(context.Background())
	if plan.change != nil {
		if err = plan.begin(ctx, conn, s, *plan.change); err != nil {
			return err
		}
	}
	if policy != nil {
		if err = mediaquota.Set(policy, c.QuotaMiB); err != nil {
			return mediaquota.ErrPolicy
		}
	}
	tag, err := conn.Exec(ctx, `WITH changed AS (UPDATE public.managed_shops SET contract=$1, modules=$7,ai_model=CASE WHEN 'ai-assistant'=ANY($7::text[]) THEN ai_model ELSE '' END,module_revision=module_revision+CASE WHEN $8::bigint>0 THEN 1 ELSE 0 END
 WHERE id=$2 AND coalesce((contract->>'version')::bigint,0)=$3 AND removal='' AND module_revision=$9 AND hold='' AND node_id='local' RETURNING id,domain),
 contract_log AS (INSERT INTO public.managed_contract_history(shop_id,contract) SELECT id,$1 FROM changed),
 history AS (INSERT INTO public.managed_module_history(shop_id,actor,added,removed)
 SELECT id,$4,coalesce($10::text[],'{}'),coalesce($11::text[],'{}') FROM changed WHERE $8>0),
 progress AS (UPDATE public.managed_plan_changes SET step='registered',updated_at=now() WHERE id=$8 AND EXISTS(SELECT FROM changed))
 INSERT INTO public.managed_activity(domain,actor,action,detail) SELECT domain,$4,$5,$6 FROM changed`, c, s.ID, s.Contract.Version, plan.actor, plan.action, c.Ends, updated.Modules, plan.id, s.Revision, modules.Add, modules.Remove)
	if err != nil || tag.RowsAffected() != 1 {
		// A lost connection can hide a committed change. Reconcile both policies.
		verify, cancel := context.WithTimeout(n.life, 5*time.Second)
		defer cancel()
		var saved Contract
		e := n.registry.QueryRow(verify, "SELECT contract FROM public.managed_shops WHERE id=$1 FOR UPDATE", s.ID).Scan(&saved)
		if e != nil || policy != nil && mediaquota.Set(policy, saved.QuotaMiB) != nil {
			if policy != nil {
				if removeErr := os.Remove(filepath.Join(policy.Name(), "limit")); removeErr != nil {
					slog.Error("Verifica quota media necessaria", "domain", domain)
				}
			}
			return ErrContractPending
		}
		if saved.Version != c.Version || saved.Operation != c.Operation || c.Operation == "" {
			if saved.Version > s.Contract.Version {
				return ErrContractPending
			}
			return ErrDomain
		}
		c = saved
	}
	plan.committed = true
	finish, cancel := context.WithTimeout(n.life, 10*time.Second)
	defer cancel()
	if err = limits.Commit(finish); err != nil {
		limits.Conn().Close(context.Background())
		s.Contract = c
		if e := n.initResourceLimits(finish, s); e != nil {
			slog.Error("Limiti da riallineare", "domain", domain, "error", e)
			return ErrResourceLimit
		}
	}
	return nil
}

// Called with the domain and registry locks held. Wait for any in-flight
// transaction to settle and adopt its outcome without replaying the sale.
func (n *Network) reconcileContract(ctx context.Context, conn *pgx.Conn, s Store) (Store, error) {
	next := s
	var intervention int64
	err := conn.QueryRow(ctx, `SELECT contract,modules,module_revision,
 coalesce((SELECT id FROM managed_plan_changes WHERE shop_id=s.id AND version=$4 AND revision=$5 AND step='registered'),0)
 FROM managed_shops s WHERE id=$1 AND domain=$2 AND assignment_generation=$3
 AND node_id='local' AND hold='' AND removal='' FOR UPDATE`,
		s.ID, s.Domain, s.Generation, s.Contract.Version, s.Revision).Scan(&next.Contract, &next.Modules, &next.Revision, &intervention)
	if err != nil {
		return Store{}, ErrContractPending
	}
	advanced := next.Contract.Version == s.Contract.Version+1 && next.Contract.Operation != ""
	unchanged := next.Contract.Version == s.Contract.Version && next.Contract.Operation == s.Contract.Operation
	if !advanced && !unchanged {
		return Store{}, ErrContractPending
	}
	next.contractPending = false
	if next.Revision != s.Revision {
		if !advanced || next.Revision != s.Revision+1 || intervention == 0 || !sameModules(next.Modules, next.Contract.Included) {
			return Store{}, ErrContractPending
		}
		if _, drainErr := n.stopStore(ctx, s.Domain); drainErr != nil {
			return Store{}, drainErr
		}
		n.resume(next)
		_, err = n.resumeRegistered(ctx, conn, next, ContractChange{Action: "retry", RetryID: intervention})
		if err != nil {
			return Store{}, err
		}
		return next, nil
	}
	if !sameModules(s.Modules, next.Modules) || !sameModules(effectiveModules(s), effectiveModules(next)) {
		return Store{}, ErrContractPending
	}
	if err = n.initResourceLimits(ctx, next); err != nil {
		return Store{}, ErrContractPending
	}
	if err = mediaquota.Init(ctx, filepath.Join(n.root, s.ID, "media"), next.Contract.QuotaMiB); err != nil {
		return Store{}, ErrContractPending
	}
	n.mu.Lock()
	current := n.stores[s.Domain]
	current.Contract = next.Contract
	current.contractPending = false
	n.stores[s.Domain] = current
	n.mu.Unlock()
	return current, nil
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
