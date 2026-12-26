package shops

import (
	"context"
	"strings"
	"time"

	"app/internal/shopmodules"
	"github.com/jackc/pgx/v5"
)

type Administration struct {
	AI                                                      *AICommand `json:"ai,omitempty"`
	Change                                                  ContractChange
	SendInvite                                              bool
	Stripe                                                  *shopmodules.TenantStripe `json:"stripe,omitempty"`
	PayPal                                                  *shopmodules.TenantPayPal `json:"paypal,omitempty"`
	VerifyPayPal                                            bool                      `json:"verifyPaypal,omitempty"`
	Node, Domain, Reference, Action, Reason, Previous, Next string
	Generation, Revision                                    int64
	Contract                                                Contract
	Renew                                                   bool
	Add, Remove                                             []string
}
type AdminResult struct {
	AI           *AIResult        `json:"ai,omitempty"`
	Contract     *Contract        `json:"contract,omitempty"`
	Usage        *ResourceUsage   `json:"usage,omitempty"`
	Records      []ContractRecord `json:"records,omitempty"`
	Failure      string           `json:"failure,omitempty"`
	Recipient    string           `json:"recipient,omitempty"`
	StoreName    string           `json:"storeName,omitempty"`
	InviteExpiry *time.Time       `json:"inviteExpiry,omitempty"`
	Message      string           `json:"message"`
	Target       string           `json:"target,omitempty"`
	Code         string           `json:"code,omitempty"`
	Activity     []Activity       `json:"activity,omitempty"`
	History      *HistoryPage     `json:"history,omitempty"`
}

var adminActions = map[string]string{"ai": "Assistente AI", "subscription": "Piano", "resources": "Consumi", "records": "Storico contratto", "check": "Verifica servizi", "restart": "Riavvio", "support": "Assistenza", "revoke": "Revoca assistenza", "contract": "Contratto", "modules": "Moduli", "ssr": "Rendering SSR", "storefront": "Vetrina", "backup": "Backup", "handover": "Consegna", "setup": "Codice iniziale", "history": "Storico"}

func (n *Network) Administer(ctx context.Context, a Administration, actor int64) (AdminResult, error) {
	var empty AdminResult
	d, e := Domain(a.Domain)
	if !n.FleetEnabled() || actor <= 0 || e != nil || d != a.Domain || a.Node == "local" || a.Generation < 1 || len(a.Reference) != 32 || adminActions[a.Action] == "" || len(a.Reason) > 240 || a.Action == "support" && strings.TrimSpace(a.Reason) == "" {
		return empty, ErrDomain
	}
	if a.SendInvite && a.Action != "setup" && a.Action != "handover" {
		return empty, ErrDomain
	}
	peer, e := n.peer(a.Node)
	if e != nil {
		return empty, e
	}
	conn, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return empty, e
	}
	defer conn.Close(context.Background())
	if _, e = conn.Exec(ctx, "SET idle_session_timeout=0"); e != nil {
		return empty, e
	}
	readOnly := a.Action == "ai" && a.AI != nil && a.AI.Operation != "save" || a.Action == "records" || a.Action == "resources"
	if (!readOnly && !lockArchiveDomain(ctx, conn, d)) || !n.gateway.Assigned(d, a.Node) {
		return empty, ErrDomain
	}
	var ok bool
	e = conn.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_placements p JOIN managed_nodes n ON n.id=p.node_id WHERE p.domain=$1 AND p.node_id=$2 AND n.release=$3 AND n.last_seen>now()-interval '90 seconds' AND NOT EXISTS(SELECT FROM managed_transfers WHERE domain=$1 AND step<>'done'))`, d, a.Node, n.release).Scan(&ok)
	if e != nil || !ok {
		return empty, ErrDomain
	}
	timeout := 25 * time.Minute
	if a.Action == "ai" {
		timeout = 60 * time.Second
	} else if readOnly {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if a.Action == "modules" && (a.PayPal != nil || a.Stripe != nil) {
		n.paymentMu.Lock()
		defer n.paymentMu.Unlock()
		if a.PayPal != nil && n.checkPayPalPeers(ctx, d, a.Node, *a.PayPal) != nil {
			return empty, ErrPayPal
		}
		if a.Stripe != nil && n.checkStripePeers(ctx, d, a.Node, *a.Stripe) != nil {
			return empty, ErrStripe
		}
	}
	if a.Action == "subscription" || a.Action == "resources" || a.Action == "records" {
		return n.remotePlan(ctx, peer, a, actor)
	}
	reply, e := peer.Call(ctx, Command{Action: "admin", Admin: &a, Actor: actor, Operation: n.origin(n.central.Hostname()) + "/admin/shops"}, nil, nil)
	detail := a.Node
	if a.Action == "support" {
		detail += " · " + a.Reason
	}
	if e != nil || reply.Admin == nil {
		n.Record(d, actor, adminActions[a.Action]+" non confermata", a.Node)
		return empty, ErrNode
	}
	result := *reply.Admin
	if a.Action == "ai" && result.Failure == "ai_revision" {
		return empty, ErrRevision
	}
	if a.Action == "ai" && readOnly {
		return result, nil
	}
	if a.SendInvite {
		result.Message = n.deliverInvitation(Store{Domain: d, Email: result.Recipient, Name: result.StoreName, InviteExpiry: result.InviteExpiry}, result.Code, a.Action == "handover", actor)
		result.Code = ""
	}
	if a.Action == "support" {
		if result.Code == "" {
			return empty, ErrNode
		}
		result.Target = n.origin(d) + "/admin/support#" + result.Code
		result.Code = ""
	}
	n.Record(d, actor, adminActions[a.Action]+" su VPS", detail)
	probe, cancelProbe := context.WithTimeout(ctx, 5*time.Second)
	defer cancelProbe()
	if n.probe(probe, peer) != nil {
		result.Message += " Inventario in attesa della prossima sonda."
	}
	return result, nil
}

func (n *Network) applyAdmin(ctx context.Context, a *Administration, actor int64, back string) (*AdminResult, error) {
	if a == nil || actor < 1 || adminActions[a.Action] == "" {
		return nil, ErrDomain
	}
	d, ref := a.Domain, a.Reference
	n.mu.RLock()
	s, known := n.stores[d]
	n.mu.RUnlock()
	if !known || s.hold != "" || s.Removal != "" || s.Generation != a.Generation || ref == "" || ref != s.Reference {
		return nil, ErrDomain
	}
	out := &AdminResult{Message: "Operazione completata."}
	var err error
	switch a.Action {
	case "ai":
		if a.AI == nil {
			return nil, ErrDomain
		}
		result, e := n.runLocalAI(ctx, d, ref, *a.AI, actor)
		if e == ErrRevision {
			return &AdminResult{Failure: "ai_revision"}, nil
		}
		if e != nil {
			return nil, e
		}
		out.AI = &result
		return out, nil
	case "check":
		var checked Store
		checked, err = n.Refresh(ctx, s)
		out.Message = "Verifica servizi " + checked.HealthAt
		if checked.SMTPReady {
			out.Message += " · SMTP pronto"
		} else {
			out.Message += " · SMTP da verificare"
		}
		if checked.PayPalUnavailable || checked.PayPalPackageBlocked {
			out.Message += " · PayPal da verificare"
		}
		if checked.StripeUnavailable || checked.StripePackageBlocked {
			out.Message += " · Stripe da verificare"
		}
	case "restart":
		err = n.Restart(ctx, d, ref)
	case "ssr":
		err = n.SetSSR(ctx, d, ref, a.Previous, a.Next, actor)
	case "storefront":
		err = n.SetStorefront(ctx, d, ref, a.Previous, a.Next, actor)
	case "contract":
		_, err = n.SaveContract(ctx, d, ref, a.Contract, a.Renew, false, actor)
	case "modules":
		if !shopmodules.ValidSelection(a.Add, a.Remove) {
			return nil, ErrDomain
		}
		if a.VerifyPayPal {
			if err = n.VerifyPayPal(ctx, d, ref, a.PayPal); err != nil {
				return nil, err
			}
			return &AdminResult{Message: "Credenziali e webhook PayPal verificati."}, nil
		}
		_, err = n.ChangeCentralModules(ctx, d, ref, ModuleChange{Add: a.Add, Remove: a.Remove, Revision: &a.Revision, Actor: actor, Stripe: a.Stripe, PayPal: a.PayPal})
	case "backup":
		out.Code, err = n.Snapshot(ctx, d, ref, actor)
		if err == ErrRestart {
			out.Message = "Backup creato. Il negozio non è ripartito. Consulta lo storico."
			return out, nil
		}
	case "setup", "handover":
		if a.SendInvite {
			var target Store
			target, out.Code, err = n.invitationCode(ctx, d, ref, a.Action == "handover")
			out.Recipient, out.StoreName, out.InviteExpiry = target.Email, target.Name, target.InviteExpiry
		} else if a.Action == "setup" {
			out.Code, err = n.Issue(ctx, d, ref)
		} else {
			out.Code, err = n.Handover(ctx, d, ref)
		}
	case "revoke":
		err = n.RevokeSupport(ctx, d, ref)
	case "support":
		if strings.TrimSpace(a.Reason) == "" {
			return nil, ErrDomain
		}
		out.Code, err = n.supportToken(ctx, d, ref, actor, back)
	case "history":
		out.Activity, err = n.Activity(ctx, d, 0)
		if err == nil {
			var history HistoryPage
			history, err = n.History(ctx, d, "", 0)
			out.History = &history
		}
	}
	if err != nil {
		return nil, err
	}
	n.Record(d, actor, adminActions[a.Action]+" dal centrale", a.Reason)
	return out, nil
}
