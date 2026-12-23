package feature_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"io"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/database/migrations"
	"app/tests"
)

// Only the first matching statement loses its acknowledgement.
type lostReply struct {
	prefix      string
	commitOn    string
	everyCommit bool
	blockStatus bool
	statusReads atomic.Int32
	before      bool
	calls       atomic.Int32
}

type retryDriver struct {
	db.Driver
	fault *lostReply
}

func (d retryDriver) Open(cfg db.Config) (*sql.DB, db.Dialect, error) {
	c, err := pgx.ParseConfig(cfg.URL)
	if err != nil {
		return nil, 0, err
	}
	c.RuntimeParams["timezone"] = "UTC"
	pool := sql.OpenDB(cfg.WrapConnector(retryConnector{stdlib.GetConnector(*c), d.fault}))
	cfg.Apply(pool)
	return pool, db.Postgres, nil
}

type retryConnector struct {
	driver.Connector
	fault *lostReply
}

func (c retryConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &retryConn{Conn: conn.(*stdlib.Conn), fault: c.fault}, nil
}

type retryConn struct {
	*stdlib.Conn
	marked bool
	fault  *lostReply
}

func (c *retryConn) mark(q string) {
	if target := c.fault.commitOn; target != "" && strings.Contains(strings.ToLower(strings.ReplaceAll(q, `"`, "")), target) {
		c.marked = true
	}
}

func (c *retryConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	if c.fault.blockStatus && strings.Contains(q, "pg_xact_status(") {
		c.fault.statusReads.Add(1)
		return nil, io.ErrUnexpectedEOF
	}
	c.mark(q)
	return c.Conn.QueryContext(ctx, q, args)
}

func (c *retryConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.mark(q)
	lose := strings.HasPrefix(strings.ToLower(strings.TrimSpace(q)), c.fault.prefix) && c.fault.calls.Add(1) == 1
	if lose && c.fault.before {
		return nil, io.ErrUnexpectedEOF
	}
	result, err := c.Conn.ExecContext(ctx, q, args)
	if lose && err == nil {
		return nil, io.ErrUnexpectedEOF
	}
	return result, err
}

func (c *retryConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	c.marked = false
	return retryTx{tx, c}, nil
}

type retryTx struct {
	driver.Tx
	conn *retryConn
}

func (tx retryTx) Commit() error {
	lose := (tx.conn.fault.prefix == "commit" || tx.conn.marked) && (tx.conn.fault.calls.Add(1) == 1 || tx.conn.fault.everyCommit)
	if lose && tx.conn.fault.before {
		if err := tx.Tx.Rollback(); err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	err := tx.Tx.Commit()
	if err == nil && lose {
		return io.ErrUnexpectedEOF
	}
	return err
}

func retryPool(t *testing.T, fault *lostReply) *db.DB {
	t.Helper()
	base := tests.New(t)
	pool, err := db.Open(db.Config{URL: config.From(base.Context()).Database.URL}, retryDriver{postgres.Driver, fault})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func TestDatabaseRetryEffects(t *testing.T) {
	for _, tc := range []struct {
		name, prefix        string
		before, transaction bool
		calls               int32
		value               int
	}{
		{"before", "update retry_probe", true, false, 2, 1},
		{"after", "update retry_probe", false, false, 2, 2},
		{"rollback", "update retry_probe", false, true, 1, 0},
		{"unknown_commit", "commit", false, true, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fault := &lostReply{prefix: tc.prefix, before: tc.before}
			options := bootstrap.ShopOptions()
			options.DB = retryPool(t, fault)
			ctx := laraveltest.New(t, options, koalaQueueEnv()).Context()
			if _, err := db.Exec(ctx, "create table retry_probe as select 0 as n"); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := db.Exec(ctx, "drop table retry_probe"); err != nil {
					t.Error(err)
				}
			}()
			write := func(ctx context.Context) error { _, err := db.Exec(ctx, "update retry_probe set n=n+1"); return err }
			var err error
			if tc.transaction {
				err = db.Transaction(ctx, write)
			} else {
				err = write(ctx)
			}
			if (err != nil) != tc.transaction || fault.calls.Load() != tc.calls {
				t.Fatalf("calls=%d err=%v", fault.calls.Load(), err)
			}
			value, err := db.SelectOne[int](ctx, "select n from retry_probe")
			if err != nil || value != tc.value {
				t.Fatalf("value=%d err=%v", value, err)
			}
		})
	}
}

func TestConcurrentRetryReceipt(t *testing.T) {
	fault := &lostReply{prefix: "insert into retry_receipt"}
	options := bootstrap.ShopOptions()
	options.DB = retryPool(t, fault)
	ctx := laraveltest.New(t, options, koalaQueueEnv()).Context()
	if _, err := db.Exec(ctx, "create table retry_receipt (operation int primary key)"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(ctx, "drop table retry_receipt"); err != nil {
			t.Error(err)
		}
	}()
	results := make(chan error, 8)
	for range cap(results) {
		go func() {
			_, err := db.Exec(ctx, "insert into retry_receipt values (1) on conflict do nothing")
			results <- err
		}()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
	n, err := db.SelectOne[int](ctx, "select count(*) from retry_receipt")
	if err != nil || n != 1 || fault.calls.Load() != 9 {
		t.Fatalf("rows=%d calls=%d err=%v", n, fault.calls.Load(), err)
	}
}

// Real commits must never escape into the shared rollback fixture.
func commercialShop(t *testing.T, statement string) *laraveltest.Client {
	t.Helper()
	return commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: statement})
}

func commercialFixture(t *testing.T, fault *lostReply) *laraveltest.Client {
	t.Helper()
	base := tests.New(t)
	u, err := url.Parse(config.From(base.Context()).Database.URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(t.Context(), u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	name := "retry_" + strings.ToLower(rand.Text())
	if _, err := conn.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	u.Path = "/" + name

	target := fault.commitOn
	fault.commitOn = ""
	pool, err := db.Open(db.Config{URL: u.String()}, retryDriver{postgres.Driver, fault})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	options := bootstrap.ShopOptions()
	options.DB = pool
	shop := laraveltest.New(t, options, laraveltest.Env(map[string]string{
		"APP_ENV": "testing", "CACHE_STORE": "memory", "SESSION_DRIVER": "memory", "FEATURE_STORE": "memory", "OTEL_SDK_DISABLED": "true", "QUEUE_CONNECTION": "sync", "INERTIA_SSR": "false", "MAIL_MAILER": "log", "BCRYPT_ROUNDS": "4",
	}))
	if _, err := (db.Migrator{DB: pool, Migrations: migrations.All}).Migrate(shop.Context()); err != nil {
		t.Fatal(err)
	}
	fault.commitOn = target
	t.Cleanup(func() {
		if fault.calls.Load() == 0 {
			t.Errorf("missing commit fault for %s", fault.commitOn)
		}
	})
	return shop
}
