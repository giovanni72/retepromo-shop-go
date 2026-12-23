package shops

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/internal/mediaquota"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalogimport"
)

type Contracts struct{}

func (Contracts) Store(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Node       string               `json:"node"`
		Generation int64                `json:"generation"`
		Domain     string               `json:"domain"`
		Reference  string               `json:"reference"`
		Password   string               `json:"password"`
		Contract   shops.Contract       `json:"contract"`
		Change     shops.ContractChange `json:"change"`
		Renew      bool                 `json:"renew"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(input.Domain) > 253 || len(input.Reference) != 32 || len(input.Password) > 1024 {
		return web.Abort(422)
	}
	user := models.CurrentUser(r)
	if err = adminaccess.ConfirmOwner(r, user, input.Password); err != nil {
		return web.Fail(err)
	}
	request := shops.Administration{Action: "subscription", Domain: input.Domain, Reference: input.Reference, Node: input.Node, Generation: input.Generation, Change: input.Change, Contract: input.Contract, Renew: input.Renew}
	if input.Node != "" && input.Node != "local" {
		result, e := services.From(r).Network.Administer(r, request, user.ID)
		if e != nil {
			var remote shops.RemotePlanError
			if errors.As(e, &remote) {
				return web.Invalid("contract", remote.Error())
			}
			if errors.Is(e, shops.ErrDomain) || errors.Is(e, shops.ErrNode) {
				return web.Invalid("contract", lang.Get(r, "Update the card before retrying."))
			}
			return offerError(e)
		}
		if result.Contract == nil {
			return web.Invalid("contract", lang.Get(r, "Unconfirmed test. Update the tab."))
		}
		return web.JSON(result.Contract).WithHeader("Cache-Control", "no-store")
	}
	// Legacy forms predate transfers and can only describe the initial assignment.
	if request.Node == "" && request.Generation == 0 {
		request.Generation = 1
	}
	c, err := services.From(r).Network.SaveAssignedContract(r, request, user.ID)
	if errors.Is(err, shops.ErrContractPending) || errors.Is(err, shops.ErrLimitsPending) || errors.Is(err, shops.ErrExcess) || errors.Is(err, shops.ErrResourceLimit) {
		return web.Invalid("contract", err.Error())
	}
	if err != nil && input.Change.Action != "" && !errors.Is(err, mediaquota.ErrPolicy) && !errors.Is(err, shops.ErrDomain) {
		return offerError(err)
	}
	if errors.Is(err, mediaquota.ErrPolicy) {
		return web.Invalid("contract", catalogimport.Problem(r, mediaquota.ErrPolicy.Error()))
	}
	if errors.Is(err, shops.ErrContract) {
		return web.Invalid("contract", err.Error())
	}
	if err != nil {
		return web.Invalid("domain", lang.Get(r, "This record is out of date. Reload the list."))
	}
	return web.JSON(c).WithHeader("Cache-Control", "no-store")
}

type MediaUsage struct{}

func (MediaUsage) Index(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		References string `json:"references"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if len(q.References) > 20*33-1 {
		return web.Abort(422)
	}
	refs := make(map[string]bool)
	for ref := range strings.SplitSeq(q.References, ",") {
		if len(ref) != 32 || refs[ref] {
			return web.Abort(422)
		}
		if _, err := hex.DecodeString(ref); err != nil {
			return web.Abort(422)
		}
		refs[ref] = true
	}
	return web.JSON(services.From(r).Network.MediaSpaces(r, refs)).WithHeader("Cache-Control", "no-store")
}

func (MediaUsage) Show(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		Domain    string `json:"domain"`
		Reference string `json:"reference"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	size, err := services.From(r).Network.MediaUsage(r, q.Domain, q.Reference)
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(map[string]int64{"bytes": size}).WithHeader("Cache-Control", "no-store")
}

type Offers struct{}
type ContractRecords struct{}

func offerError(err error) *web.Response {
	for _, e := range []error{shops.ErrOrders, shops.ErrPlanRuntime, shops.ErrSubscriptionModules, shops.ErrRevision, shops.ErrImports, shops.ErrPayments, shops.ErrCarts, shops.ErrStripe, shops.ErrPayPal, shops.ErrPlan, shops.ErrSubscription, shops.ErrPlanConflict, shops.ErrPlanMinimum, shops.ErrPendingPlan, shops.ErrContract} {
		if errors.Is(err, e) {
			return web.Invalid("offer", err.Error())
		}
	}
	return web.Fail(err)
}

func (Offers) Store(r *web.Request) *web.Response {
	o, err := r.Bind[shops.Offer]()
	if err != nil {
		return web.Fail(err)
	}
	sub, err := services.From(r).Network.PreviewOffer(r, o)
	if errors.Is(err, shops.ErrPlanMinimum) {
		q := sub.Quote
		return web.Invalid("offer", fmt.Sprintf(lang.Get(r, "Minimum per period: €%d.%02d. Shortfall: €%d.%02d."), q.MinimumCents/100, q.MinimumCents%100, (q.MinimumCents-q.TotalCents)/100, (q.MinimumCents-q.TotalCents)%100))
	}
	if err != nil {
		return offerError(err)
	}
	return web.JSON(sub).WithHeader("Cache-Control", "no-store")
}

func (ContractRecords) Index(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		Node       string `json:"node"`
		Generation int64  `json:"generation"`
		Domain     string `json:"domain"`
		Reference  string `json:"reference"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if q.Node != "" && q.Node != "local" {
		result, e := services.From(r).Network.Administer(r, shops.Administration{Action: "records", Domain: q.Domain, Reference: q.Reference, Node: q.Node, Generation: q.Generation}, models.CurrentUser(r).ID)
		if e != nil {
			return web.Abort(503)
		}
		return web.JSON(result.Records).WithHeader("Cache-Control", "no-store")
	}
	records, err := services.From(r).Network.ContractHistory(r, q.Domain, q.Reference)
	if errors.Is(err, shops.ErrDomain) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(records).WithHeader("Cache-Control", "no-store")
}

type ResourceUsage struct{}

func (ResourceUsage) Show(r *web.Request) *web.Response {
	q, err := r.Query[struct {
		Node       string `json:"node"`
		Generation int64  `json:"generation"`
		Domain     string `json:"domain"`
		Reference  string `json:"reference"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if q.Node != "" && q.Node != "local" {
		result, e := services.From(r).Network.Administer(r, shops.Administration{Action: "resources", Domain: q.Domain, Reference: q.Reference, Node: q.Node, Generation: q.Generation}, models.CurrentUser(r).ID)
		if e != nil {
			return web.Abort(503)
		}
		return web.JSON(result.Usage).WithHeader("Cache-Control", "no-store")
	}
	usage, err := services.From(r).Network.ResourceUsage(r, q.Domain, q.Reference)
	if errors.Is(err, shops.ErrDomain) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(usage).WithHeader("Cache-Control", "no-store")
}
