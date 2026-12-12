package deploymentdb

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const PendingPaymentSQL = `SELECT EXISTS (
		SELECT 1 FROM shop_payment_attempts a
		LEFT JOIN shop_payment_refunds r ON r.attempt_id = a.id
		WHERE a.provider_id = ? AND (a.state NOT IN ('paid','expired') OR r.state IN ('queued','pending','review'))
	)`

func CheckPaymentWork(ctx context.Context, address, id string) error {
	dsn, err := Address(address, "shop-module-payment-check")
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
	err = conn.QueryRow(timeout, strings.Replace(PendingPaymentSQL, "?", "$1", 1), id).Scan(&pending)
	if err != nil {
		return errors.New("impossibile verificare i pagamenti in corso del modulo")
	}
	if pending {
		return errors.New("completa i pagamenti e i rimborsi in corso prima di disabilitare o rimuovere il modulo")
	}
	return nil
}
