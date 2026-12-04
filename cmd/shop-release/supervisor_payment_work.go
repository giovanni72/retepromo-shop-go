package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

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
	dsn, err := deploymentdb.Address(address, "shop-module-payment-check")
	if err != nil {
		return err
	}
	timeout, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(timeout, dsn.String())
	if err != nil {
		return errors.New("impossibile verificare i pagamenti in corso del modulo")
	}
	defer conn.Close(timeout)
	var pending bool
	err = conn.QueryRow(timeout, `SELECT EXISTS (
		SELECT 1 FROM shop_payment_attempts a
		LEFT JOIN shop_payment_refunds r ON r.attempt_id = a.id
		WHERE a.provider_id = $1 AND (a.state NOT IN ('paid','expired') OR r.state IN ('queued','pending','review'))
	)`, proposal.ID).Scan(&pending)
	if err != nil {
		return errors.New("impossibile verificare i pagamenti in corso del modulo")
	}
	if pending {
		return errors.New("completa i pagamenti e i rimborsi in corso prima di disabilitare o rimuovere il modulo")
	}
	return nil
}
