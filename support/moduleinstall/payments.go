package moduleinstall

import (
	"context"

	"go.laravel.com/db"

	"app/internal/deploymentdb"
	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/support/catalog"
)

func CheckPaymentWork(ctx context.Context, proposal releaseagent.ModuleProposal, field string) error {
	if shopmodules.Capability(proposal.ID) != shopmodules.PaymentGateway ||
		(proposal.Action != releaseagent.ModuleDisable && proposal.Action != releaseagent.ModuleRemove) {
		return nil
	}
	pending, err := db.SelectOne[bool](db.Writer(ctx), deploymentdb.PendingPaymentSQL, proposal.ID)
	if err != nil {
		return err
	}
	if pending {
		return catalog.Invalid(field, "Completa i pagamenti e i rimborsi in corso prima di disabilitare o rimuovere il modulo.")
	}
	return nil
}
