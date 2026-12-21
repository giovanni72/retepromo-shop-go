package shops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const InvitationLifetime = 24 * time.Hour

func (n *Network) invitationCode(ctx context.Context, domain, reference string, handover bool) (Store, string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || reference == "" || s.Reference != reference || s.hold != "" || s.Removal != "" || (s.AssistedOwnerID > 0) != handover {
		return Store{}, "", ErrDomain
	}
	expiry := time.Now().UTC().Add(InvitationLifetime)
	s.InviteExpiry = &expiry
	code, err := site.Invite(ctx, s)
	return s, code, err
}

func (n *Network) Invite(ctx context.Context, domain, reference string, handover bool, actor int64) (string, error) {
	s, code, err := n.invitationCode(ctx, domain, reference, handover)
	if err != nil {
		return "", err
	}
	return n.deliverInvitation(s, code, handover, actor), nil
}

func (n *Network) deliverInvitation(s Store, code string, handover bool, actor int64) string {
	path, kind := "/admin/setup#invite=", "configurazione"
	if handover {
		path, kind = "/admin/reset#invite=", "consegna"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if n.SendInvitation == nil || code == "" || s.InviteExpiry == nil || n.SendInvitation(ctx, s.Email, s.Name, n.origin(s.Domain)+path+code, handover) != nil {
		n.Record(s.Domain, actor, "Email di "+kind+" non confermata", s.Email+" · Verifica il trasporto SMTP del centrale e riprova.")
		return "Invio non confermato. Verifica le impostazioni SMTP del centrale e riprova dal dettaglio del negozio."
	}
	n.Record(s.Domain, actor, "Email di "+kind+" inviata", s.Email+" · Scadenza originaria "+s.InviteExpiry.Format("02/01/2006 15:04 UTC"))
	return "Email di " + kind + " inviata a " + s.Email + ". Il link è monouso e vale 24 ore."
}

func (n *Network) Invitations(ctx context.Context, domain string) ([]Activity, error) {
	rows, err := n.registry.Query(ctx, `SELECT id,occurred_at,domain,actor,action,detail FROM public.managed_activity WHERE domain=$1 AND (action LIKE 'Email di configurazione %' OR action LIKE 'Email di consegna %') ORDER BY id DESC LIMIT 50`, domain)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
}
