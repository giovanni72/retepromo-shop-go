package shops

import (
	"app/internal/shopmodules"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"log/slog"
	"os"
	"path/filepath"
	"slices"

	"time"
)

type LocalNode struct{ *Network }

func (n *Network) Local() LocalNode { return LocalNode{n} }
func (n LocalNode) provisionShop(ctx context.Context, s Store, assistance *Assistance, task string, restore *snapshot) (Store, string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	domain, err := Domain(s.Domain)
	if err != nil || n.reserved(domain) || slices.Contains(s.Modules, shopmodules.Koala) || slices.Contains(s.Modules, shopmodules.Suppliers) {
		return Store{}, "", ErrDomain
	}
	if restore == nil && s.Contract.Subscription == nil && hasBundle(s.Modules) {
		return Store{}, "", ErrPlanMinimum
	}
	defer n.lockDomain(domain)()
	s.CreatedAt = time.Now().UTC()
	s.AssistedOwnerID = 0
	s.Removal = ""
	s.Status = "setup"
	s.Domain = domain
	s.URL = n.origin(domain)
	var id [12]byte
	rand.Read(id[:])
	s.ID = "shop_" + hex.EncodeToString(id[:])
	if restore != nil {
		s.ID = restore.ID
		s.Contract = restore.Contract
		s.Revision = restore.Revision
		if !restore.CreatedAt.IsZero() {
			s.CreatedAt = restore.CreatedAt
		}
		s.DeliveredAt = restore.DeliveredAt
		s.AssistedOwnerID = restore.Owner
		s.stripe = restore.Stripe
		s.paypal = restore.PayPal
		s.previousKeys = restore.Previous
		s.assistedSecret = restore.Initial
		if len(s.stripe)+len(s.paypal) > 0 {
			n.paymentMu.Lock()
			defer n.paymentMu.Unlock()
		}
		if len(s.paypal) > 0 {
			keys, e := n.paypalKeys(s)
			if e != nil || n.uniquePayPal(s, &keys) != nil || n.checkPayPalPeers(ctx, domain, "local", keys) != nil {
				return Store{}, "", ErrPayPal
			}
		}
		if len(s.stripe) > 0 {
			keys, e := n.stripeKeys(s)
			if e != nil || n.uniqueStripe(s, &keys) != nil || n.checkStripePeers(ctx, domain, "local", keys) != nil {
				return Store{}, "", ErrStripe
			}
		}
	}
	s.PayPalConfigured = len(s.paypal) > 0
	s.StripeConfigured = len(s.stripe) > 0
	s.Reference = n.reference(s.ID)
	if s.Modules == nil {
		s.Modules = []string{}
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return Store{}, "", errors.New("registro non disponibile")
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(ctx, "SET idle_session_timeout=0"); err != nil {
		return Store{}, "", err
	}
	var locked bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", "shop:"+domain).Scan(&locked); err != nil {
		return Store{}, "", err
	}
	if !locked {
		return Store{}, "", ErrTaken
	}
	attempt := s.placementAttempt
	if restore != nil {
		attempt = restore.Hold
	}
	if attempt != "" && blockedOperation(ctx, conn, attempt) {
		return Store{}, "", ErrDomain
	}
	if restore == nil || restore.Hold == "" {
		var retained bool
		if err = conn.QueryRow(ctx, `SELECT EXISTS(SELECT FROM public.managed_retained WHERE record->>'domain'=$1)`, domain).Scan(&retained); err != nil {
			return Store{}, "", err
		}
		if retained {
			return Store{}, "", ErrTaken
		}
	}
	var taken bool
	if err = conn.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.managed_shops WHERE domain=$1)", domain).Scan(&taken); err != nil {
		return Store{}, "", err
	}
	if taken {
		return Store{}, "", ErrTaken
	}
	step := func(name string) error {
		if task == "" {
			return nil
		}
		tag, e := conn.Exec(ctx, "UPDATE public.managed_provisioning SET shop_id=$1,step=$2 WHERE token_hash=$3 AND finished_at IS NULL", s.ID, name, task)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrDomain
		}
		return nil
	}
	s.NodeID, s.Generation = "local", 1
	if restore != nil {
		// Reusing an older backup must also invalidate forms from previous restores.
		s.Generation = max(restore.Generation+1, time.Now().UnixMilli())
	}
	if restore != nil && restore.Hold != "" {
		s.hold = restore.Hold
		s.Generation = restore.Generation
	}
	if err = step("preparing"); err != nil {
		return Store{}, "", err
	}
	dir := filepath.Join(n.root, s.ID)
	dirErr := os.Mkdir(dir, 0700)
	if dirErr != nil && !(restore != nil && os.IsExist(dirErr) && privateDir(dir)) {
		return Store{}, "", dirErr
	}
	if err = os.Mkdir(filepath.Join(dir, "media"), 0700); err != nil {
		if dirErr == nil {
			_ = os.Remove(dir)
		}
		return Store{}, "", err
	}
	// CREATE DATABASE cannot run inside a transaction. Compensate only for resources created by this request.
	role, created, published := false, false, false
	var uncertain bool
	var site *Instance
	defer func() {
		if published {
			return
		}
		if site != nil {
			site.Close()
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if uncertain {
			slog.Error("Verificare registrazione prima della pulizia", "shop", s.ID, "domain", domain)
			return
		}
		if created {
			if _, e := conn.Exec(cleanup, "DROP DATABASE "+s.ID); e != nil {
				slog.Error("Verificare database non pubblicato", "shop", s.ID)
				return
			}
		}
		if role {
			if _, e := conn.Exec(cleanup, "DROP ROLE "+s.ID); e != nil {
				slog.Error("Verificare ruolo del negozio non pubblicato", "shop", s.ID)
			}
		}
		if dirErr == nil {
			if err := removeShopFiles(dir, true); err != nil {
				slog.Error("Pulizia negozio non pubblicato fallita", "shop", s.ID, "error", err)
			}
			return
		}
		// A restore may reuse a directory with pre-existing migration archives.
		_ = os.RemoveAll(filepath.Join(dir, "media"))
		_ = os.RemoveAll(filepath.Join(dir, "media-quota"))
		_ = os.Remove(filepath.Join(dir, "media-usage"))
	}()
	if _, err = conn.Exec(ctx, "CREATE ROLE "+s.ID+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '"+roleVerifier(n.secret(s.ID, "postgres"))+"'"); err != nil {
		return Store{}, "", errors.New("creazione ruolo fallita")
	}
	role = true
	if err = step("role_created"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "GRANT "+s.ID+" TO CURRENT_USER"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "CREATE DATABASE "+s.ID+" OWNER "+s.ID+" TEMPLATE template0 ENCODING 'UTF8'"); err != nil {
		return Store{}, "", err
	}
	created = true
	if err = step("database_created"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "REVOKE ALL ON DATABASE "+s.ID+" FROM PUBLIC"); err != nil {
		return Store{}, "", err
	}
	if err = step("migrating"); err != nil {
		return Store{}, "", err
	}
	if restore != nil {
		if err = n.loadSnapshot(ctx, s, restore); err != nil {
			return Store{}, "", err
		}
	}
	if s.Contract.Subscription != nil {
		if !sameModules(s.Modules, s.Contract.Included) {
			return Store{}, "", ErrSubscriptionModules
		}
		if err = n.checkPackages(ctx, s); err != nil {
			return Store{}, "", err
		}
	}
	site, err = n.initialize(ctx, &s, restore == nil)
	if err != nil {
		return Store{}, "", err
	}
	if s.Contract.Subscription != nil && !verifiedRuntime(ctx, site, s, false) {
		return Store{}, "", ErrPlanRuntime
	}
	if err = step("configuring"); err != nil {
		return Store{}, "", err
	}
	var code string
	if restore != nil {
		if s.PayPalUnavailable {
			return Store{}, "", ErrPayPal
		}
		if s.StripeUnavailable {
			return Store{}, "", ErrStripe
		}
	} else if s.SendInvite && assistance == nil {
		expiry := time.Now().UTC().Add(InvitationLifetime)
		s.InviteExpiry = &expiry
		code, err = site.Invite(ctx, s)
	} else {
		code, err = site.Issue(ctx)
	}
	if err != nil {
		return Store{}, "", err
	}
	if assistance != nil {
		a, e := n.newAccess(&s)
		if e != nil {
			return Store{}, "", e
		}
		password := a.Password
		s.AssistedOwnerID, err = site.Configure(ctx, code, s, *assistance, password)
		code = password
		if err != nil {
			return Store{}, "", err
		}
		if site.SetInitial != nil {
			site.SetInitial(s.AssistedOwnerID, a.Expires)
		}
		s.Status = "assisted"
	}
	if err = step("registering"); err != nil {
		return Store{}, "", err
	}
	var history []ContractRecord
	if restore != nil {
		history = restore.History
	}
	var binding AISettings
	if restore != nil && slices.Contains(s.Modules, shopmodules.Assistant) {
		binding = restore.AI
		if !binding.Policy.Valid() || binding.Model != "" && !(shopmodules.AIInput{Model: binding.Model}).Valid() {
			return Store{}, "", ErrDamagedArchive
		}
	}
	if err = n.register(ctx, conn, s, task, history, binding); err != nil {
		// A timeout can hide a successful commit. Never compensate an unknown outcome.
		verify, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		var recorded bool
		if e := n.registry.QueryRow(verify, "SELECT EXISTS(SELECT FROM public.managed_shops WHERE id=$1 AND domain=$2)", s.ID, domain).Scan(&recorded); e != nil || (!recorded && conn.IsClosed()) {
			uncertain = true
			return Store{}, "", err
		}
		if !recorded {
			return Store{}, "", err
		}
	}
	published = true
	if s.hold != "" {
		site.Close()
		n.publish(s, nil)
		return s, "", nil
	}
	site.Start()
	n.mu.Lock()
	registered := s
	registered.SendInvite = false
	registered.InviteExpiry = nil
	n.stores[domain] = registered
	n.sites[domain] = site
	n.mu.Unlock()
	return s, code, nil
}

func (n LocalNode) Hold(ctx context.Context, domain, ref, op string, actor int64) error {
	if len(op) < 16 || len(op) > 128 || actor < 1 {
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
	if s.Removal != "" || s.limitsPending {
		return ErrDomain
	}
	if blockedOperation(ctx, conn, op) {
		return ErrDomain
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `INSERT INTO public.managed_operations(operation,shop_id,generation,actor) VALUES($1,$2,$3,$4)`, op, s.ID, s.Generation, actor); e != nil {
			return e
		}
		tag, e := tx.Exec(ctx, `UPDATE public.managed_shops s SET hold=$1 WHERE NOT `+incompleteChange+` AND id=$2 AND assignment_generation=$3 AND node_id='local' AND hold=''`, op, s.ID, s.Generation)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrDomain
		}
		if stopped, e := n.stopStore(ctx, domain); e != nil {
			return e
		} else if !stopped {
			return ErrDomain
		}
		// A lost commit response must leave the runtime stopped until the registry is reread.
		s.hold = op
		n.publish(s, nil)
		return nil
	})
}

func (n LocalNode) Release(ctx context.Context, domain, op string) error {
	return n.releaseHold(ctx, domain, op, false)
}

func (n LocalNode) releaseHold(ctx context.Context, domain, op string, imported bool) error {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	s := n.stores[domain]
	n.mu.RUnlock()
	if op == "" || s.hold != op {
		return ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	generation := s.Generation
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		tag, e := tx.Exec(ctx, `UPDATE public.managed_operations SET finished_at=now() WHERE operation=$1 AND shop_id=$2 AND generation=$3 AND finished_at IS NULL AND NOT sealed AND (actor=0)=$4
 AND (actor>0 OR NOT EXISTS(SELECT FROM managed_aborted_operations WHERE operation=$1))`, op, s.ID, s.Generation, imported)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrDomain
		}
		e = tx.QueryRow(ctx, `UPDATE public.managed_shops SET hold='',assignment_generation=assignment_generation+1 WHERE id=$1 AND node_id='local' AND hold=$2 AND assignment_generation=$3 RETURNING assignment_generation`, s.ID, op, s.Generation).Scan(&s.Generation)
		return e
	})
	if err != nil {
		// A commit acknowledgement can be lost. Only accept the exact completed
		// operation and its successor generation, never a sealed or replaced shop.
		verify, cancel := context.WithTimeout(n.life, 5*time.Second)
		defer cancel()
		if n.registry.QueryRow(verify, `SELECT s.assignment_generation FROM public.managed_shops s
 JOIN public.managed_operations o ON o.shop_id=s.id AND o.generation=s.assignment_generation-1
 WHERE s.domain=$1 AND s.id=$2 AND s.hold='' AND s.removal='' AND s.node_id='local'
 AND o.operation=$3 AND o.generation=$4 AND o.finished_at IS NOT NULL AND NOT o.sealed AND (o.actor=0)=$5`, domain, s.ID, op, generation, imported).Scan(&s.Generation) != nil {
			return err
		}
	}
	s.hold = ""
	return n.resume(s)
}
