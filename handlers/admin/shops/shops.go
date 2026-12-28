package shops

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/database/migrations"
	"app/internal/buildidentity"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/adminsetup"
	"app/support/operations"
)

type credentials struct {
	SendInvite bool   `json:"sendInvite"`
	Reference  string `json:"reference"`
	Replace    bool   `json:"replace"`
	Domain     string `json:"domain"`
	Password   string `json:"password"`
}

type form struct {
	Offer      *shops.Offer `json:"offer"`
	SendInvite bool         `json:"sendInvite"`
	Node       string       `json:"node"`
	Assisted   bool         `json:"assisted"`
	OwnerName  string       `json:"owner_name"`
	Primary    string       `json:"primary"`
	Bilingual  bool         `json:"bilingual"`
	Demo       bool         `json:"demo"`
	Domain     string       `json:"domain"`
	Password   string       `json:"password"`
	Name       string       `json:"name"`
	Email      string       `json:"email" transform:"lowercase"`
	Modules    []string     `json:"modules"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Domain, rule.Required, rule.Max(253)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
		rule.Field(&f.OwnerName, rule.Max(255)),
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
	)
}

func (f *credentials) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reference, rule.Required, rule.Max(32)),
		rule.Field(&f.Domain, rule.Required, rule.Max(253)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
	)
}

type Health struct{}

func (Health) Store(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Reference string `json:"reference"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	for _, s := range n.Panel() {
		if s.Reference == input.Reference && s.Status != "unavailable" {
			checked, e := n.Refresh(r, s)
			if e == nil {
				return web.JSON(checked).WithHeader("Cache-Control", "no-store")
			}
			break
		}
	}
	return web.Invalid("reference", lang.Get(r, "Check not available. Reload the list."))
}

type Activity struct{}

func (Activity) Index(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		Domain      string `json:"domain"`
		Before      int64  `json:"before"`
		Invitations bool   `json:"invitations"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	var rows []shops.Activity
	if q.Invitations {
		rows, err = services.From(r).Network.Invitations(r, q.Domain)
	} else {
		rows, err = services.From(r).Network.Activity(r, q.Domain, q.Before)
	}
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(rows).WithHeader("Cache-Control", "no-store")
}

type Guide struct{}

func (Guide) Show(*web.Request) *web.Response {
	return inertia.Render("Admin/ShopGuide", inertia.Props{})
}

type Integrity struct{}

func (Integrity) Index(r *web.Request) *web.Response {
	rows, err := services.From(r).Network.Integrity(r)
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(rows).WithHeader("Cache-Control", "no-store")
}
func Index(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(http.StatusNotFound)
	}
	build, err := buildidentity.Current()
	if err != nil {
		return web.Fail(err)
	}
	creations, err := svc.Network.Recent(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	moves, err := svc.Network.Moves(r)
	if err != nil {
		return web.Fail(err)
	}
	nodes, err := svc.Network.Nodes(r)
	if err != nil {
		return web.Fail(err)
	}
	plan, planErr := operations.PlanUpgrade(r)
	plans, err := svc.Network.Plans(r)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := svc.Network.PlanSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	availablePlans := []shops.SubscriptionPlan{}
	for _, p := range plans {
		if !p.Archived && p.Current != nil {
			p.Draft = nil
			availablePlans = append(availablePlans, p)
		}
	}
	recipient, recipientErr := svc.Network.StorageRecipient()
	policy, policyErr := svc.Network.BackupPolicy()
	if policyErr != nil {
		policy = shops.DefaultBackupPolicy()
	}
	return inertia.Render("Admin/Shops", inertia.Props{
		"storageRecipient": recipient, "storageRecipientInvalid": recipientErr != nil,
		"backupPolicy": policy, "policyInvalid": policyErr != nil,
		"subscriptions": availablePlans, "customTerms": shops.CustomTerms(), "defaultPlan": settings.DefaultPlan, "today": time.Now().UTC().Format(time.DateOnly),
		"stripeAvailable": svc.Network.StripeAvailable(),
		"paypalAvailable": svc.Network.PayPalAvailable(),
		"moves":           moves, "fleet": svc.Network.FleetEnabled(),
		"nodeCandidates": svc.Network.NodeCandidates(),
		"nodes":          nodes,
		"stores":         svc.Network.CommercialPanel(r),
		"available":      svc.AvailableModules(r),
		"labels":         shopmodules.ShopLabels(),
		"release":        build.DisplayVersion(), "target": len(migrations.All),
		"creations": creations, "centralReady": planErr == nil && plan.Next == "",
	})
}

func canAssignModule(r *web.Request, id string) bool {
	svc := services.From(r)
	switch id {
	case shopmodules.Stripe:
		return svc.Network.StripeAvailable()
	case shopmodules.PayPal:
		return svc.Network.PayPalAvailable()
	default:
		return svc.CanShare(r, id)
	}
}

func Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	var contract shops.Contract
	if input.Offer != nil {

		contract, err = svc.Network.AgreeOffer(r, shops.Contract{Customer: input.Name, Contact: input.Email, Version: 1}, *input.Offer, models.CurrentUser(r).ID)
		if err != nil {
			return offerError(err)
		}
		today := time.Now().UTC().Format(time.DateOnly)
		if contract.Starts > today || contract.Ends < today {
			return web.Invalid("offer", lang.Get(r, "The first period must include today's date."))
		}
		input.Modules = contract.Included
	}
	if input.Offer == nil && slices.Contains(input.Modules, shopmodules.CentralCatalog) && slices.Contains(input.Modules, shopmodules.Configurator) {
		return web.Invalid("offer", lang.Get(r, "For Configurator and Central Catalogue together select a custom plan or agreement with price."))
	}
	if !shopmodules.ValidSelection(input.Modules, nil) {
		return web.Invalid("modules", lang.Get(r, "Check the selected modules."))
	}
	for _, id := range input.Modules {
		if !canAssignModule(r, id) {
			return web.Invalid("modules", lang.Get(r, "Select only available modules in the central panel."))
		}
	}
	var assistance *shops.Assistance
	if input.Assisted {
		if strings.TrimSpace(input.OwnerName) == "" {
			return web.Invalid("owner_name", lang.Get(r, "Enter the owner's name."))
		}
		if input.Primary != "it" && input.Primary != "en" {
			return web.Invalid("primary", lang.Get(r, "Choose Italian or English."))
		}
		assistance = &shops.Assistance{OwnerName: strings.TrimSpace(input.OwnerName), Primary: input.Primary, Bilingual: input.Bilingual, Demo: input.Demo}
	}
	store := shops.Store{Contract: contract, Domain: input.Domain, Name: strings.TrimSpace(input.Name), Email: strings.ToLower(input.Email), Modules: input.Modules}
	store.SendInvite = input.SendInvite && !input.Assisted
	if svc.Network.FleetEnabled() {
		result, e := svc.Network.Place(r, store, input.Node, assistance, models.CurrentUser(r).ID)
		if errors.Is(e, shops.ErrTaken) {
			return web.Invalid("domain", lang.Get(r, "Domain already assigned or in use. Check the assignment in the management of the nodes."))
		}
		if errors.Is(e, shops.ErrCapacity) {
			return web.Invalid("node", lang.Get(r, "No node available with compatible capabilities, modules and versions."))
		}
		if e != nil {
			return web.Invalid("domain", lang.Get(r, "Unconfirmed assignment. Domain verification, certificate, capacity and registry before retrying."))
		}
		return web.JSON(result).WithHeader("Cache-Control", "no-store")
	}
	token, err := svc.Network.Enqueue(r, store, assistance, models.CurrentUser(r).ID)
	switch {
	case errors.Is(err, shops.ErrDomain):
		return web.Invalid("domain", lang.Get(r, "Enter a domain or subdomain different from the central domain, without a protocol, port or path."))
	case errors.Is(err, shops.ErrCapacity):
		return web.Invalid("domain", shops.ErrCapacity.Error())
	case errors.Is(err, shops.ErrBudget):
		return web.Invalid("domain", shops.ErrBudget.Error())
	case errors.Is(err, shops.ErrTaken):
		return web.Invalid("domain", lang.Get(r, "This domain is already assigned or in preparation."))
	case err != nil:
		return web.Invalid("domain", lang.Get(r, "Unsuccessful creation. Check database and media configuration."))
	}
	return web.JSON(map[string]string{"token": token}).WithStatus(http.StatusAccepted).WithHeader("Cache-Control", "no-store")
}

type Provisions struct{}

func (Provisions) Show(r *web.Request) *web.Response {
	n := services.From(r).Network
	if n == nil {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[struct {
		Token string `json:"token"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(input.Token) != 26 {
		return web.Abort(http.StatusNotFound)
	}
	result, err := n.ProvisionStatus(r, input.Token, models.CurrentUser(r).ID)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	return web.JSON(result).WithHeader("Cache-Control", "no-store")
}

type Restarts struct{}

func (Restarts) Store(r *web.Request) *web.Response {
	n := services.From(r).Network
	if n == nil {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[credentials]()
	if err != nil {
		return web.Fail(err)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	if err = n.Restart(r, input.Domain, input.Reference); err != nil {
		return web.Invalid("domain", lang.Get(r, "Unsuccessful reboot. Consult the store history."))
	}
	n.Record(input.Domain, models.CurrentUser(r).ID, "Negozio riavviato", "")
	return web.JSON(map[string]bool{"ok": true})
}

type SetupAccess struct{}

func (SetupAccess) Store(r *web.Request) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[credentials]()
	if err != nil {
		return web.Fail(err)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	email, password, err := svc.Network.SetupAccess(r, input.Domain, input.Reference, input.Replace)
	if err != nil {
		return web.Invalid("domain", lang.Get(r, "Initial access not available. Update the list and check the status of the store."))
	}
	if password == "" {
		return web.JSON(map[string]bool{"needsReplacement": true}).WithHeader("Cache-Control", "no-store")
	}
	action := "Credenziali visualizzate"
	if input.Replace {
		action = "Credenziali sostituite"
	}
	svc.Network.Record(input.Domain, models.CurrentUser(r).ID, action, "")
	return web.JSON(map[string]string{"email": email, "initialPassword": password}).WithHeader("Cache-Control", "no-store")
}

type SetupCodes struct{}
type Handovers struct{}

func (SetupCodes) Store(r *web.Request) *web.Response { return issueCode(r, false) }
func (Handovers) Store(r *web.Request) *web.Response  { return issueCode(r, true) }

func issueCode(r *web.Request, handover bool) *web.Response {
	svc := services.From(r)
	if svc.Network == nil {
		return web.Abort(http.StatusNotFound)
	}
	input, err := r.Validate[credentials]()
	if err != nil {
		return web.Fail(err)
	}
	if err = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	if input.SendInvite {
		status, e := svc.Network.Invite(r, input.Domain, input.Reference, handover, models.CurrentUser(r).ID)
		if e != nil {
			return web.Invalid("domain", lang.Get(r, "Unavailable envoy. Update store status."))
		}
		return web.JSON(map[string]string{"invitation": status}).WithHeader("Cache-Control", "no-store")
	}
	if handover {
		code, err := svc.Network.Handover(r, input.Domain, input.Reference)
		if err != nil {
			return web.Invalid("domain", lang.Get(r, "Upgrade the list and check the status of the store."))
		}
		svc.Network.Record(input.Domain, models.CurrentUser(r).ID, "Codice di consegna emesso", "")
		return web.JSON(map[string]string{"code": code}).WithHeader("Cache-Control", "no-store")
	}
	code, err := svc.Network.Issue(r, input.Domain, input.Reference)
	if errors.Is(err, adminsetup.ErrClosed) {
		return web.Invalid("domain", lang.Get(r, "The owner has already completed the configuration."))
	}
	if err != nil {
		return web.Invalid("domain", lang.Get(r, "Can't generate the code for this store."))
	}
	svc.Network.Record(input.Domain, models.CurrentUser(r).ID, "Codice di configurazione emesso", "")
	return web.JSON(map[string]string{"code": code}).WithHeader("Cache-Control", "no-store")
}
