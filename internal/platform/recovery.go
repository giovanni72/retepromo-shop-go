package platform

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

func manifestDigest(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func (r *Registry) recoverStore(ctx context.Context, s Store, cmd, dir, admin, bin string) (Store, error) {
	if !filepath.IsAbs(dir) || !filepath.IsAbs(bin) {
		return s, errors.New("specificare percorsi assoluti per backup e SHOP_RECOVERY_BIN")
	}
	target := s
	var expected string
	args := []string{"backup", "--output", dir}
	if cmd == "tenant:restore" {
		digest, err := manifestDigest(dir)
		if err != nil {
			return s, err
		}
		var valid bool
		err = r.conn.Pool().QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM platform_backups WHERE store_id=$1 AND digest=$2)", s.ID, digest).Scan(&valid)
		if err != nil || !valid {
			return s, errors.New("backup non registrato per questo negozio")
		}
		expected = digest
		target.Database = fmt.Sprintf("shop_%x", internalID())
		if err = r.provision(ctx, target, admin); err != nil {
			return s, err
		}
		args = []string{"restore", "--backup", dir, "--manifest-sha256", digest}
	}
	values, err := r.settings(target)
	if err != nil {
		return s, err
	}
	if err = os.MkdirAll(filepath.Dir(values["CATALOG_MEDIA_ROOT"]), 0700); err != nil {
		return s, err
	}
	private, err := os.MkdirTemp("", "shop-recovery-")
	if err != nil {
		return s, err
	}
	defer os.RemoveAll(private)
	file := filepath.Join(private, "shop.env")
	content, err := godotenv.Marshal(values)
	if err != nil {
		return s, errors.New("configurazione di recupero non valida")
	}
	if err = os.WriteFile(file, []byte(content), 0600); err != nil {
		return s, err
	}
	proc := exec.CommandContext(ctx, bin, append(args, "--env", file)...)
	proc.Env = []string{"PATH=" + os.Getenv("PATH")}
	proc.Stderr = os.Stderr
	if err = proc.Run(); err != nil {
		return s, err
	}
	db, err := pgx.Connect(ctx, values["DATABASE_URL"])
	if err != nil {
		return s, errors.New("database di recupero non raggiungibile")
	}
	defer db.Close(context.Background())
	rows, err := db.Query(ctx, "SELECT revision FROM shop_catalog_revisions ORDER BY revision")
	if err != nil {
		return s, err
	}
	refs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return s, err
	}
	if cmd == "tenant:backup" {
		digest, err := manifestDigest(dir)
		if err != nil {
			return s, err
		}
		_, err = r.conn.Pool().ExecContext(ctx, "WITH saved AS (INSERT INTO platform_backups(store_id,digest) VALUES ($1,$2) RETURNING store_id,digest) INSERT INTO platform_backup_revisions SELECT store_id,digest,unnest($3::bigint[]) FROM saved", s.ID, digest, refs)
		return s, err
	}
	if err = r.schema(ctx, target, false); err != nil {
		return s, err
	}
	saved, err := r.conn.Pool().QueryContext(ctx, "SELECT revision FROM platform_backup_revisions WHERE store_id=$1 AND digest=$2 ORDER BY revision", s.ID, expected)
	if err != nil {
		return s, err
	}
	defer saved.Close()
	var pinned []int64
	for saved.Next() {
		var revision int64
		if err := saved.Scan(&revision); err != nil {
			return s, err
		}
		pinned = append(pinned, revision)
	}
	if err = saved.Err(); err != nil {
		return s, err
	}
	if !slices.Equal(refs, pinned) {
		return s, errors.New("riferimenti al catalogo discordanti")
	}
	if err := r.catalog.Check(ctx, refs); err != nil {
		return s, err
	}
	if _, err = db.Exec(ctx, `TRUNCATE sessions,shop_sessions,cache,shop_cache,cache_locks,shop_cache_locks,admin_assisted_resets,customer_assisted_resets;
 UPDATE users SET remember_token=NULL,admin_access_version=admin_access_version+1;
 UPDATE customers SET remember_token=NULL,access_version=access_version+1;
 UPDATE admin_setup SET token_digest=NULL,expires_at=NULL`); err != nil {
		return s, err
	}
	return readStore(r.conn.Pool().QueryRowContext(ctx, `UPDATE platform_stores SET database_name=$1,revision=revision+1
 WHERE id=$2 AND revision=$3 AND state='maintenance' RETURNING `+storeFields, target.Database, s.ID, s.Revision))
}
