package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

func salesSchema(ctx context.Context) error {
	for _, q := range []string{
		`ALTER TABLE platform_stores ADD COLUMN node text NOT NULL DEFAULT 'local', ADD COLUMN access_until timestamptz`,
		`CREATE TABLE platform_requests(id text PRIMARY KEY, domain text NOT NULL, email text NOT NULL, created_at timestamptz NOT NULL DEFAULT now())`,
		`CREATE TABLE platform_accounts(
 request_id text PRIMARY KEY REFERENCES platform_requests,store_id text UNIQUE NOT NULL REFERENCES platform_stores,
 digest bytea UNIQUE NOT NULL, trial_end timestamptz NOT NULL, customer text UNIQUE, subscription text UNIQUE,
 checkout text UNIQUE, status text NOT NULL DEFAULT 'trial', desired_module boolean NOT NULL DEFAULT false,
 synced_at timestamptz)`,
		`CREATE TABLE platform_messages(id text PRIMARY KEY, request_id text NOT NULL REFERENCES platform_accounts,
 kind text NOT NULL CHECK(kind IN ('support','checkout','portal')), body text NOT NULL, reply text,created_at timestamptz NOT NULL DEFAULT now(),answered_at timestamptz)`,
		`CREATE UNIQUE INDEX platform_pending ON platform_messages(request_id,kind) WHERE reply IS NULL`,
		`CREATE VIEW platform_members AS SELECT a.request_id,a.digest,a.status,s.domain,s.plan,s.access_until,s.configurator,a.desired_module FROM platform_accounts a JOIN platform_stores s ON s.id=a.store_id`,
	} {
		if _, err := db.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

func tokenDigest(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

func (r *Registry) trial(ctx context.Context, id, store string, days int) (string, error) {
	if days < 1 || days > 90 || !actionID.MatchString(id) || !storeID.MatchString(store) {
		return "", errors.New("prova non valida")
	}
	token := rand.Text()
	var assigned string
	err := r.conn.Pool().QueryRowContext(ctx, `WITH changed AS (
 UPDATE platform_stores s SET access_until=now()+make_interval(days=>$4),plan='Prova',plan_revision=1,
 paid_until=(now()+make_interval(days=>$4)) AT TIME ZONE 'UTC'
 FROM platform_requests q WHERE q.id=$1 AND s.id=$2 AND s.domain=q.domain AND s.node=$3 AND s.state='active' AND s.verified_at IS NOT NULL AND s.plan_revision=0 AND s.access_until IS NULL RETURNING s.id,s.access_until)
 INSERT INTO platform_accounts(request_id,store_id,digest,trial_end) SELECT $1,id,$5,access_until FROM changed RETURNING store_id`, id, store, r.node, days, tokenDigest(token)).Scan(&assigned)
	if err != nil {
		return "", errors.New("verificare richiesta, dominio attivo e assenza di piano precedente")
	}
	return token, nil
}

func (r *Registry) sales(ctx context.Context, env *config.Env, args []string) error {
	pool := r.conn.Pool()
	switch {
	case len(args) == 3 && args[0] == "sales:trial":
		days := env.Int("PLATFORM_TRIAL_DAYS", 14)
		if err := env.Err(); err != nil {
			return err
		}
		token, err := r.trial(ctx, args[1], args[2], days)
		if err == nil {
			fmt.Println(token)
		}
		return err
	case len(args) == 2 && args[0] == "sales:rotate":
		token := rand.Text()
		var id string
		if err := pool.QueryRowContext(ctx, `UPDATE platform_accounts a SET digest=$1 FROM platform_stores s WHERE s.id=a.store_id AND s.node=$2 AND a.store_id=$3 RETURNING a.request_id`, tokenDigest(token), r.node, args[1]).Scan(&id); err != nil {
			return err
		}
		fmt.Println(token)
		return nil
	case len(args) == 2 && args[0] == "sales:reply":
		raw, err := io.ReadAll(io.LimitReader(os.Stdin, 4001))
		reply := strings.TrimSpace(string(raw))
		if err != nil || len(raw) > 4000 || reply == "" {
			return errors.New("risposta non valida")
		}
		var id string
		return pool.QueryRowContext(ctx, `UPDATE platform_messages m SET reply=$1,answered_at=now() FROM platform_accounts a JOIN platform_stores s ON s.id=a.store_id WHERE m.request_id=a.request_id AND s.node=$2 AND m.id=$3 AND m.kind='support' AND m.reply IS NULL RETURNING m.id`, reply, r.node, args[1]).Scan(&id)
	case len(args) == 1 && args[0] == "sales:list":
		rows, err := pool.QueryContext(ctx, `SELECT json_build_object('id',q.id,'domain',q.domain,'email',q.email,'store',s.id,'status',a.status,'until',s.access_until,'module_change',s.configurator<>a.desired_module,'pending',m.kind,'message_id',m.id,'message',m.body)
 FROM platform_requests q LEFT JOIN platform_stores s ON s.domain=q.domain LEFT JOIN platform_accounts a ON q.id=a.request_id LEFT JOIN platform_messages m ON m.request_id=a.request_id AND m.reply IS NULL WHERE s.node=$1 OR s.id IS NULL ORDER BY q.created_at`, r.node)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw json.RawMessage
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			if err := json.NewEncoder(os.Stdout).Encode(raw); err != nil {
				return err
			}
		}
		return rows.Err()
	case len(args) == 1 && (args[0] == "sales:sync" || args[0] == "sales:invoices"):
		b, err := billingConfig(env)
		if err != nil {
			return err
		}
		if args[0] == "sales:invoices" {
			return b.invoices(ctx, r, os.Stdout)
		}
		return b.sync(ctx, r)
	}
	return errors.New("comando commerciale non valido")
}
