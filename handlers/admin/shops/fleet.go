package shops

import (
	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"go.laravel.com/lang"
	"go.laravel.com/web"
)

type Transfers struct{}
type Nodes struct{}

func (Transfers) Store(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		Password string `json:"password"`
		Domain   string `json:"domain"`
		Source   string `json:"source"`
		Target   string `json:"target"`
		ID       string `json:"id"`
		Cancel   bool   `json:"cancel"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, input.Password); e != nil {
		return web.Fail(e)
	}
	n := services.From(r).Network
	if n == nil || n.ScheduleMove(r, shops.Move{Cancelled: input.Cancel, Domain: input.Domain, Source: input.Source, Target: input.Target, ID: input.ID, Actor: user.ID}) != nil {
		return web.Invalid("domain", lang.Get(r, "Check node, certificate, domain and ongoing operations."))
	}
	return web.JSON(true).WithStatus(202)
}

type PlacementChecks struct{}

func (PlacementChecks) Store(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		Password string `json:"password"`
		Domain   string `json:"domain"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, input.Password); e != nil {
		return web.Fail(e)
	}
	n := services.From(r).Network
	if n == nil || n.ReconcilePlacement(r, input.Domain, user.ID) != nil {
		return web.Invalid("domain", lang.Get(r, "Check not completed. Check domain, assignment, availability of nodes and current transfers."))
	}
	return web.JSON(true)
}
func (Nodes) Update(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		Password, ID, Status string
		Cents                int
	}]()
	if e != nil {
		return web.Fail(e)
	}
	if e = adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); e != nil {
		return web.Fail(e)
	}
	n := services.From(r).Network
	if n == nil || n.SetNode(r, input.ID, input.Status, input.Cents) != nil {
		return web.Invalid("id", lang.Get(r, "Check status, node and canon."))
	}
	n.Record(input.ID, models.CurrentUser(r).ID, "Impostazioni nodo", input.Status)
	return web.JSON(true)
}

type NodeUpdates struct{}

func (NodeUpdates) Store(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		ID       string                 `json:"id"`
		Password string                 `json:"password"`
		Approval *releaseagent.Proposal `json:"approval"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, input.Password); e != nil {
		return web.Fail(e)
	}
	n := services.From(r).Network
	if n == nil {
		return web.Abort(404)
	}
	p, e := n.NodeUpdate(r, input.ID, input.Approval)
	if e != nil {
		return web.Invalid("id", lang.Get(r, "Check VPS update configuration and current transfers."))
	}
	if input.Approval != nil {
		n.Record(input.ID, user.ID, "Aggiornamento richiesto", input.Approval.Version)
	}
	return web.JSON(map[string]any{"approval": p})
}

type Archives struct{}

func (Archives) Index(r *web.Request) *web.Response {
	input, e := r.Query[struct {
		Node string `json:"node"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	rows, e := services.From(r).Network.Archives(r, input.Node)
	if e != nil {
		return web.Invalid("node", lang.Get(r, "Inventory of copies not available."))
	}
	return web.JSON(rows)
}
func (Archives) Destroy(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		Node         string `json:"node"`
		Resource     string `json:"resource"`
		Domain       string `json:"domain"`
		Confirmation string `json:"confirmation"`
		Password     string `json:"password"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, input.Password); e != nil {
		return web.Fail(e)
	}
	if input.Domain == "" || input.Domain != input.Confirmation || services.From(r).Network.PurgeArchive(r, input.Node, input.Domain, input.Resource, user.ID) != nil {
		return web.Invalid("confirmation", lang.Get(r, "Domain verification, expiry, active copy and status of transfers."))
	}
	return web.JSON(true)
}

type Samples struct{}

func (Samples) Index(r *web.Request) *web.Response {
	input, e := r.Query[struct {
		Node  string `json:"node"`
		Hours int    `json:"hours"`
	}]()
	if e != nil {
		return web.Fail(e)
	}
	rows, e := services.From(r).Network.Samples(r, input.Node, input.Hours)
	if e != nil {
		return web.Invalid("node", lang.Get(r, "Historic resources not available."))
	}
	return web.JSON(rows)
}

type Recommendations struct{}

func (Recommendations) Index(r *web.Request) *web.Response {
	proposal, err := services.From(r).Network.Suggest(r)
	if err != nil {
		return web.Invalid("node", lang.Get(r, "Transfer proposal not available."))
	}
	return web.JSON(map[string]any{"proposal": proposal})
}

type Directory struct{}

func (Directory) Index(r *web.Request) *web.Response {
	list, err := services.From(r).Network.Directory(r)
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(list).WithHeader("Cache-Control", "no-store")
}

type RemoteOperations struct{}

func (RemoteOperations) Store(r *web.Request) *web.Response {
	input, e := r.Bind[struct {
		Password string
		Command  shops.Administration
	}]()
	if e != nil {
		return web.Fail(e)
	}
	if len(input.Password) > 1024 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if e = adminaccess.ConfirmOwner(r, user, input.Password); e != nil {
		return web.Fail(e)
	}
	svc := services.From(r)
	a := input.Command
	if a.Action == "ai" || a.AI != nil {
		return web.Abort(422)
	}
	if a.Action != "modules" && (a.Stripe != nil || a.PayPal != nil || a.VerifyPayPal) {
		return web.Abort(422)
	}
	if a.Action == "modules" {
		if !shopmodules.ValidSelection(a.Add, a.Remove) {
			return web.Abort(422)
		}
		for _, id := range a.Add {
			if !canAssignModule(r, id) {
				return web.Abort(422)
			}
		}
	}
	result, e := svc.Network.Administer(r, a, user.ID)
	if e != nil {
		return web.Invalid("domain", lang.Get(r, "Unconfirmed operation. Check assignment, status, parameters and history before retrying."))
	}
	return web.JSON(result).WithHeader("Cache-Control", "no-store")
}

func (Nodes) Store(r *web.Request) *web.Response   { return changeNode(r, true) }
func (Nodes) Destroy(r *web.Request) *web.Response { return changeNode(r, false) }

func changeNode(r *web.Request, add bool) *web.Response {
	input, err := r.Bind[struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Cents    int    `json:"cents"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	n := services.From(r).Network
	if n == nil {
		return web.Abort(404)
	}
	event := "Rimozione nodo"
	if add {
		event = "Registrazione nodo"
		err = n.RegisterNode(r, input.ID, input.Name, input.Cents)
	} else {
		err = n.RemoveNode(r, input.ID)
	}
	if err != nil {
		return web.Invalid("id", lang.Get(r, "Check the node profile, agent version, routing, stores and pending transfers."))
	}
	n.Record(input.ID, user.ID, event, "")
	return web.JSON(true)
}
