package shops

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"app/internal/deploymentdb"
	"app/internal/shopmodules"
	"app/models"
)

func (n *Network) managed(ctx context.Context, domain, reference string) (Store, *pgx.Conn, error) {
	return n.lockManaged(ctx, domain, reference, false)
}

func (n *Network) lockManaged(ctx context.Context, domain, reference string, recoverContract bool) (Store, *pgx.Conn, error) {
	return n.accessManaged(ctx, domain, reference, recoverContract, false)
}
func (n *Network) accessManaged(ctx context.Context, domain, reference string, recoverContract, shared bool) (Store, *pgx.Conn, error) {
	n.mu.RLock()
	s, ok := n.stores[domain]
	n.mu.RUnlock()
	if !ok || s.hold != "" || reference == "" || s.Reference != reference || !identifier.MatchString(s.ID) || s.Domain != domain {
		return Store{}, nil, ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return Store{}, nil, err
	}
	if _, err = conn.Exec(ctx, "SET idle_session_timeout=0"); err != nil {
		conn.Close(context.Background())
		return Store{}, nil, err
	}
	var matched bool
	var version int64
	err = conn.QueryRow(ctx, `SELECT CASE WHEN $8 THEN pg_try_advisory_lock_shared(hashtextextended('shop:'||domain,0)) ELSE pg_try_advisory_lock(hashtextextended('shop:'||domain,0)) END,
 coalesce((contract->>'version')::bigint,0) FROM public.managed_shops
 WHERE domain=$1 AND id=$2 AND ((modules=$3 AND module_revision=$5) OR ($7 AND module_revision=$5+1))
 AND removal=$4 AND node_id='local' AND hold='' AND assignment_generation=$6`, domain, s.ID, s.Modules, s.Removal, s.Revision, s.Generation, s.contractPending, shared).Scan(&matched, &version)
	if err != nil || !matched {
		conn.Close(context.Background())
		return Store{}, nil, ErrDomain
	}
	if s.contractPending || version != s.Contract.Version {
		if !recoverContract {
			conn.Close(context.Background())
			return Store{}, nil, ErrContractPending
		}
		s, err = n.reconcileContract(ctx, conn, s)
		if err != nil {
			conn.Close(context.Background())
			return Store{}, nil, err
		}
	}
	return s, conn, nil
}

// One completion channel per busy period. A timed-out drain can safely resume
// routing while old requests still hold references to the same instance.
type requestGroup struct {
	mu    sync.Mutex
	count int
	done  chan struct{}
}

func (g *requestGroup) begin() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.count == 0 {
		g.done = make(chan struct{})
	}
	g.count++
}
func (g *requestGroup) Done() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.count--
	if g.count == 0 {
		close(g.done)
	}
}
func (g *requestGroup) idle() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.done == nil {
		g.done = make(chan struct{})
		close(g.done)
	}
	return g.done
}

var ErrDraining = errors.New("richieste ancora attive, operazione annullata")

func (n *Network) stopStore(ctx context.Context, domain string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	n.mu.Lock()
	site := n.sites[domain]
	delete(n.sites, domain)
	n.mu.Unlock()
	if site == nil {
		return false, nil
	}
	select {
	case <-site.requests.idle():
		site.Close()
		return true, nil
	case <-ctx.Done():
		n.mu.Lock()
		n.sites[domain] = site
		n.mu.Unlock()
		return false, ErrDraining
	}
}

func (n *Network) publish(s Store, site *Instance) {
	if site != nil {
		site.Start()
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.stores[s.Domain] = s
	if site != nil {
		n.sites[s.Domain] = site
	}
}

var ErrRestart = errors.New("backup creato, riavvio del negozio fallito")

func (n *Network) resume(s Store) error {
	site, err := n.reopen(n.life, n.registry, &s)
	return n.finishOpening(s, site, err)
}

func (n *Network) ModuleAssigned(id string) bool {
	n.management.RLock()
	defer n.management.RUnlock()
	n.mu.RLock()
	defer n.mu.RUnlock()
	for _, s := range n.stores {
		if s.Removal == "" && slices.Contains(s.Modules, id) {
			return true
		}
	}
	return false
}

var ErrHandover = errors.New("Le credenziali del negozio sono riservate al proprietario dopo la consegna.")

func (n *Network) assistedPaymentSetup(ctx context.Context, s Store) bool {
	if s.AssistedOwnerID <= 0 || s.DeliveredAt != nil {
		return false
	}
	db, e := pgx.Connect(ctx, n.environment(s).String("DATABASE_URL"))
	if e != nil {
		return false
	}
	defer db.Close(context.Background())
	var ok bool
	return db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM users WHERE id=$1 AND admin_active AND admin_access_version=0 AND admin_role_id=$2)`, s.AssistedOwnerID, models.OwnerRoleID).Scan(&ok) == nil && ok
}

func (n *Network) ChangeCentralModules(ctx context.Context, domain, reference string, change ModuleChange) (Store, error) {
	change.central = true
	return n.ChangeModules(ctx, domain, reference, change)
}

type ModuleChange struct {
	central     bool
	owner       *paymentJob
	Add, Remove []string
	Revision    *int64
	Actor       int64
	Stripe      *shopmodules.TenantStripe
	PayPal      *shopmodules.TenantPayPal
}

var ErrRevision = errors.New("I moduli sono cambiati. Ricarica l’elenco dei negozi prima di salvare.")
var ErrImports = errors.New("Completa o metti in pausa le importazioni Koala prima di disattivare il modulo.")
var ErrCarts = errors.New("Ci sono carrelli attivi con configurazioni di stampa. Attendi che vengano completati o svuotati.")
var ErrOrders = errors.New("Completa prima gli ordini configurati e le bozze con grafiche. I dati restano disponibili.")
var ErrPayments = errors.New("Verifica e completa i pagamenti e i rimborsi online prima di procedere.")

func (n *Network) checkWork(ctx context.Context, s Store, ids []string) error {
	dsn := n.environment(s).String("DATABASE_URL")
	for _, id := range ids {
		var query string
		var blocked error
		switch id {
		case shopmodules.Stripe, shopmodules.PayPal:
			if deploymentdb.CheckPaymentWork(ctx, dsn, id) != nil {
				return ErrPayments
			}
			continue
		case shopmodules.Koala:
			query = "SELECT EXISTS(SELECT FROM catalog_import_jobs WHERE source LIKE 'k:%' AND state IN ('queued','running'))"
			blocked = ErrImports
		case shopmodules.Configurator:
			query = `SELECT EXISTS(SELECT FROM shop_cart_items i JOIN shop_carts c ON c.id=i.cart_id
 WHERE i.configuration_id<>'' AND (c.customer_id IS NOT NULL OR c.expires_at>now()))`
			blocked = ErrCarts
		default:
			continue
		}
		db, err := pgx.Connect(ctx, dsn)
		if err != nil {
			return err
		}
		var busy bool
		err = db.QueryRow(ctx, query).Scan(&busy)
		if err == nil && !busy && id == shopmodules.Configurator {
			err = checkPrintOrders(ctx, db)
		}
		db.Close(context.Background())
		if err != nil {
			return err
		}
		if busy {
			return blocked
		}
	}
	return nil
}

func (n *Network) ChangeModules(ctx context.Context, domain, reference string, change ModuleChange) (Store, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, reference)
	if err != nil {
		return Store{}, err
	}
	defer conn.Close(context.Background())
	return n.changeModulesLocked(ctx, s, conn, change, nil)
}

func (n *Network) changeModulesLocked(ctx context.Context, s Store, conn *pgx.Conn, change ModuleChange, plan *planTransition) (Store, error) {
	domain := s.Domain
	var err error
	if change.Stripe != nil || change.PayPal != nil {
		if change.owner != nil && (!n.currentPaymentInstance(change.owner) || !n.paymentOwner(ctx, s, change.owner)) {
			return Store{}, ErrHandover
		}
		if change.central && !n.assistedPaymentSetup(ctx, s) {
			return Store{}, ErrHandover
		}
		n.paymentMu.Lock()
		defer n.paymentMu.Unlock()
	}
	if change.Revision == nil || *change.Revision != s.Revision {
		return Store{}, ErrRevision
	}
	if s.Removal != "" || plan == nil && len(change.Add)+len(change.Remove) == 0 && change.Stripe == nil && change.PayPal == nil {
		return Store{}, ErrDomain
	}
	updated := s
	updated.Modules = slices.Clone(s.Modules)
	for _, id := range change.Remove {
		index := slices.Index(updated.Modules, id)
		if index < 0 || slices.Contains(change.Add, id) {
			return Store{}, ErrDomain
		}
		updated.Modules = slices.Delete(updated.Modules, index, index+1)
	}
	for _, id := range change.Add {
		if id == shopmodules.Suppliers || id == shopmodules.Koala || slices.Contains(updated.Modules, id) {
			return Store{}, ErrDomain
		}
		if id == shopmodules.Stripe && !n.StripeAvailable() {
			return Store{}, ErrStripe
		}
		if id == shopmodules.PayPal && !n.PayPalAvailable() {
			return Store{}, ErrPayPal
		}
		updated.Modules = append(updated.Modules, id)
	}
	if plan == nil && (s.Contract.Subscription != nil || s.Contract.Pending != nil) && !sameModules(updated.Modules, s.Modules) {
		return Store{}, ErrSubscriptionModules
	}
	if plan == nil && !hasBundle(s.Modules) && hasBundle(updated.Modules) {
		return Store{}, ErrPlanMinimum
	}
	if err = n.confirmReplacement(s, change); err != nil {
		return Store{}, err
	}
	if err = n.checkKeys(updated, change.Stripe); err != nil {
		return Store{}, err
	}
	if change.Stripe != nil {
		if err = n.checkStripePeers(ctx, domain, "local", *change.Stripe); err != nil {
			return Store{}, err
		}
		if (change.owner != nil || change.central) && n.verifyStripe(ctx, updated, change.Stripe) != nil {
			return Store{}, ErrStripe
		}
		if err = n.saveKeys(&updated, *change.Stripe); err != nil {
			return Store{}, err
		}
	}
	if err = n.checkPayPal(updated, change.PayPal); err != nil {
		return Store{}, err
	}
	if change.PayPal != nil {
		if err = n.checkPayPalPeers(ctx, domain, "local", *change.PayPal); err != nil {
			return Store{}, err
		}
		if n.verifyPayPal(ctx, updated, change.PayPal) != nil || n.savePayPal(&updated, *change.PayPal) != nil {
			return Store{}, ErrPayPal
		}
	}
	if plan != nil {
		updated.Contract = plan.target
		if !sameModules(updated.Modules, updated.Contract.Included) {
			return Store{}, ErrSubscriptionModules
		}
		if err = n.checkPackages(ctx, updated); err != nil {
			return Store{}, err
		}
	}
	live, drainErr := n.stopStore(ctx, domain)
	if drainErr != nil {
		return Store{}, drainErr
	}
	var next *Instance
	committed := false
	defer func() {
		if committed {
			return
		}
		if next != nil {
			next.Close()
		}
		if plan != nil && plan.committed {
			updated.Revision++
			n.resume(updated)
		} else if live {
			n.resume(s)
		}
	}()
	if change.central && (change.Stripe != nil || change.PayPal != nil) && !n.assistedPaymentSetup(ctx, s) {
		return Store{}, ErrHandover
	}
	if change.owner != nil && !n.paymentOwner(ctx, s, change.owner) {
		return Store{}, ErrHandover
	}
	checks := slices.Clone(change.Remove)
	if plan != nil {
		if !live {
			return Store{}, ErrPlanRuntime
		}
		checks = difference(effectiveModules(s), effectiveModules(updated))
	}
	if change.Stripe != nil && s.StripeConfigured {
		checks = append(checks, shopmodules.Stripe)
	}
	if change.PayPal != nil && s.PayPalConfigured {
		checks = append(checks, shopmodules.PayPal)
	}
	if err = n.checkWork(ctx, s, checks); err != nil {
		return Store{}, err
	}
	if change.Stripe != nil || change.PayPal != nil {
		if err = n.requireSuspended(ctx, s, change); err != nil {
			return Store{}, err
		}
	}
	updated.StripeUnavailable = false
	updated.PayPalUnavailable = false
	if live {
		next, err = n.initializeWithPolicy(ctx, &updated, false, s.Contract)
		if err != nil {
			return Store{}, err
		}
	} else if updated.StripeConfigured && slices.Contains(updated.Modules, shopmodules.Stripe) {
		keys, e := n.runtimeStripeKeys(updated)
		if e != nil {
			return Store{}, ErrStripe
		}
		_, stop, e := shopmodules.StartTenantStripe(ctx, n.moduleRoot, keys, n.paymentLimits())
		if e != nil {
			return Store{}, ErrStripe
		}
		stop()
	}
	if !live && updated.PayPalConfigured && slices.Contains(updated.Modules, shopmodules.PayPal) {
		keys, e := n.runtimePayPalKeys(updated)
		if e != nil {
			return Store{}, ErrPayPal
		}
		_, stop, e := shopmodules.StartTenantPayPal(ctx, n.moduleRoot, keys, n.paymentLimits())
		if e != nil {
			return Store{}, ErrPayPal
		}
		stop()
	}
	if updated.PayPalUnavailable && (!s.PayPalUnavailable || change.PayPal != nil) {
		return Store{}, ErrPayPal
	}
	if updated.StripeUnavailable && (!s.StripeUnavailable || change.Stripe != nil) {
		return Store{}, ErrStripe
	}
	if plan != nil {
		if !verifiedRuntime(ctx, next, updated, false) {
			return Store{}, ErrPlanRuntime
		}
		if err = n.persistContract(ctx, conn, s, updated, change, plan); err != nil {
			return Store{}, err
		}
		updated.Revision++
		committed = true
		n.publish(updated, next)
		if !verifiedRuntime(n.life, next, updated, true) {
			return Store{}, ErrPlanRuntime
		}
		if err = plan.step(n.life, conn, "complete"); err != nil {
			return Store{}, err
		}
		return updated, nil
	}
	tag, err := conn.Exec(ctx, `WITH changed AS (
 UPDATE public.managed_shops SET modules=$1,ai_model=CASE WHEN 'ai-assistant'=ANY($1::text[]) THEN ai_model ELSE '' END,stripe_credentials=$2,paypal_credentials=$9,module_revision=module_revision+1
 WHERE id=$3 AND module_revision=$4 AND removal='' RETURNING id)
 INSERT INTO public.managed_module_history(shop_id,actor,added,removed,credentials_changed)
 SELECT id,$5,COALESCE($6::text[],'{}'),COALESCE($7::text[],'{}'),$8 FROM changed`,
		updated.Modules, updated.stripe, s.ID, s.Revision, change.Actor, change.Add, change.Remove, change.Stripe != nil || change.PayPal != nil, updated.paypal)
	if err != nil || tag.RowsAffected() != 1 {
		return Store{}, ErrDomain
	}
	if change.owner == nil {
		n.Record(domain, change.Actor, "Configurazione moduli aggiornata", "")
	}
	updated.Revision++
	committed = true
	n.publish(updated, next)
	return updated, nil
}
