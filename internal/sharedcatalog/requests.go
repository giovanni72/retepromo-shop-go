package sharedcatalog

import (
	"context"
	"database/sql"
	"errors"
)

type ImportRequest struct{ Supplier, Created, Status string }

func (c *Catalog) EnqueueImport(ctx context.Context, supplier, actor, id string) error {
	if !c.writer || !key.MatchString(supplier) || !key.MatchString(actor) || !key.MatchString(id) {
		return ErrCorrection
	}
	_, err := c.conn.Pool().ExecContext(ctx, "INSERT INTO catalog_import_requests(id,supplier,actor) VALUES($1,$2,$3)", id, supplier, actor)
	return err
}
func (c *Catalog) Imports(ctx context.Context) ([]ImportRequest, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT supplier,to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI'),CASE WHEN succeeded THEN 'Pubblicata' WHEN finished_at IS NULL THEN 'In attesa o in corso' ELSE 'Errore' END FROM catalog_import_requests ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ImportRequest
	for rows.Next() {
		var job ImportRequest
		if err := rows.Scan(&job.Supplier, &job.Created, &job.Status); err != nil {
			return nil, err
		}
		list = append(list, job)
	}
	return list, rows.Err()
}

// The lock is released on process failure. The request id makes replay idempotent.
func (c *Catalog) ProcessImport(ctx context.Context, run func(string, string) error) error {
	if !c.writer {
		return ErrCorrection
	}
	tx, err := c.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var supplier, id string
	err = tx.QueryRowContext(ctx, "SELECT supplier,id FROM catalog_import_requests WHERE finished_at IS NULL ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED").Scan(&supplier, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !key.MatchString(supplier) || !key.MatchString(id) {
		return ErrCorrection
	}
	failure := run(supplier, "ops-import-"+id)
	if _, err = tx.ExecContext(ctx, "UPDATE catalog_import_requests SET finished_at=now(),succeeded=$1 WHERE id=$2", failure == nil, id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return failure
}
