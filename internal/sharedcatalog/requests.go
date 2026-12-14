package sharedcatalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type ImportRequest struct {
	Supplier, Created, Status, Mode string
	Processed                       int
}

func (c *Catalog) EnqueueImport(ctx context.Context, supplier, actor, id string, options ImportOptions) error {
	if !c.writer || !key.MatchString(supplier) || !key.MatchString(actor) || !key.MatchString(id) {
		return ErrCorrection
	}
	if _, err := c.selection(ctx, supplier, options); err != nil {
		return err
	}
	raw, err := json.Marshal(options)
	if err != nil {
		return err
	}
	_, err = c.conn.Pool().ExecContext(ctx, "INSERT INTO catalog_import_requests(id,supplier,actor,options) VALUES($1,$2,$3,$4)", id, supplier, actor, string(raw))
	return err
}
func (c *Catalog) Imports(ctx context.Context, supplier string) ([]ImportRequest, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT supplier,to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI'),options->>'Mode',processed,CASE WHEN succeeded AND options->>'Mode' IN ('scan','photos') THEN 'Pronta' WHEN succeeded THEN 'Pubblicata' WHEN finished_at IS NULL THEN 'In attesa o in corso' ELSE 'Errore' END FROM catalog_import_requests WHERE supplier=$1 ORDER BY created_at DESC LIMIT 50`, supplier)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ImportRequest
	for rows.Next() {
		var job ImportRequest
		if err := rows.Scan(&job.Supplier, &job.Created, &job.Mode, &job.Processed, &job.Status); err != nil {
			return nil, err
		}
		list = append(list, job)
	}
	return list, rows.Err()
}

// The lock is released on process failure. The request id makes replay idempotent.
func (c *Catalog) ProcessImport(ctx context.Context, run func(string, string, ImportOptions) (int, error)) error {
	if !c.writer {
		return ErrCorrection
	}
	tx, err := c.conn.Pool().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var supplier, id string
	var raw []byte
	var options ImportOptions
	err = tx.QueryRowContext(ctx, "SELECT supplier,id,options FROM catalog_import_requests WHERE finished_at IS NULL ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED").Scan(&supplier, &id, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !key.MatchString(supplier) || !key.MatchString(id) {
		return ErrCorrection
	}
	var processed int
	failure := json.Unmarshal(raw, &options)
	if failure == nil {
		processed, failure = run(supplier, "ops-import-"+id, options)
	}
	if _, err = tx.ExecContext(ctx, "UPDATE catalog_import_requests SET finished_at=clock_timestamp(),succeeded=$1,processed=$3 WHERE id=$2", failure == nil, id, processed); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return failure
}
