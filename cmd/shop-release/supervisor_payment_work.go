package main

import (
	"context"

	"app/internal/deploymentdb"
	"app/internal/releaseagent"
	"app/internal/shopmodules"
)

func (spec deploymentEnv) checkPendingPaymentWork(ctx context.Context, proposal releaseagent.ModuleProposal) error {
	if shopmodules.Capability(proposal.ID) != shopmodules.PaymentGateway ||
		(proposal.Action != releaseagent.ModuleDisable && proposal.Action != releaseagent.ModuleRemove) {
		return nil
	}
	address := spec.values["DB_WRITE_URL"]
	if address == "" {
		address = spec.values["DATABASE_URL"]
	}
	return deploymentdb.CheckPaymentWork(ctx, address, proposal.ID)
}
