package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/bootstrap"
	"app/internal/shopmodules"
	"app/support/adminsetup"
)

type operator struct {
	registry                           *Registry
	provision, recovery, backups, host string
}

type action struct {
	Catalog                                   *catalogRequest
	PlanRevision                              int64
	ID, Actor, Operation, Domain, Plan, Until string
	Revision                                  int64
	Configurator                              bool
}

type report struct {
	Catalog               *catalogView
	Image                 []byte
	MIME                  string
	Shops                 []summary
	Actions               []string
	Message, Code, Domain string
	Failed                bool
}

type summary struct {
	Managed                                           bool
	PlanRevision                                      int64
	Domain, State, Challenge, Plan, Until, LastBackup string
	Configurator                                      bool
	Revision, Backups                                 int64
	Resources                                         string
	Suppliers                                         []string
}

var validOperation = regexp.MustCompile(`^(create|inspect|activate|suspend|maintenance|migrate|reconcile|backup|invite|plan)$`)
var actionID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var identity = regexp.MustCompile(`^[a-f0-9]{64}$`)
var planName = regexp.MustCompile(`^[[:alnum:] _.-]{1,60}$`)

func (op operator) handle(ctx context.Context, a action) (report, error) {
	var out report
	var inspected summary
	if !identity.MatchString(a.Actor) {
		return out, errors.New("identità non valida")
	}
	if a.Catalog != nil {
		return op.central(ctx, a)
	}
	r := op.registry
	if a.Operation != "" {
		host, err := domain(a.Domain)
		if err != nil || host == op.host || !actionID.MatchString(a.ID) || !validOperation.MatchString(a.Operation) {
			return out, errors.New("richiesta non valida")
		}
		a.Domain = host
		_, err = r.conn.Pool().ExecContext(ctx, `INSERT INTO platform_actions(request_id,actor,operation,domain) VALUES($1,$2,$3,$4)`, a.ID, a.Actor, a.Operation, a.Domain)
		if err != nil {
			return out, errors.New("operazione già registrata o registro non disponibile")
		}
		out.Domain = a.Domain
		out.Code, err = op.apply(ctx, a)
		if err == nil && a.Operation == "inspect" {
			inspected.Domain = host
			err = r.inspect(ctx, &inspected)
		}
		out.Failed = err != nil
		out.Message = "Operazione completata"
		if out.Failed {
			out.Message = "Operazione non riuscita. Controlla stato, revisione, dominio e disponibilità del servizio."
		}
		finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err = r.conn.Pool().ExecContext(finish, "UPDATE platform_actions SET completed_at=now(),succeeded=$1 WHERE request_id=$2", !out.Failed, a.ID); err != nil {
			return report{}, err
		}
	}
	rows, err := r.conn.Pool().QueryContext(ctx, `SELECT access_until IS NOT NULL,domain,state,challenge,revision,configurator,plan_revision,plan,coalesce(to_char(paid_until,'YYYY-MM-DD'),''),count(b.digest),coalesce(to_char(max(b.created_at) AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI'),'') FROM platform_stores s LEFT JOIN platform_backups b ON b.store_id=s.id WHERE s.node=$1 GROUP BY s.id ORDER BY domain`, r.node)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var s summary
		if err := rows.Scan(&s.Managed, &s.Domain, &s.State, &s.Challenge, &s.Revision, &s.Configurator, &s.PlanRevision, &s.Plan, &s.Until, &s.Backups, &s.LastBackup); err != nil {
			return out, err
		}
		if s.Domain == a.Domain && a.Operation == "inspect" && !out.Failed {
			s.Resources = inspected.Resources
			s.Suppliers = inspected.Suppliers
		}
		out.Shops = append(out.Shops, s)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	audit, err := r.conn.Pool().QueryContext(ctx, `SELECT to_char(started_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI')||' · '||left(actor,12)||' · '||domain||' · '||operation||' · '||CASE WHEN succeeded THEN 'OK' WHEN succeeded IS NULL THEN 'Da verificare' ELSE 'Errore' END FROM platform_actions WHERE domain IN (SELECT domain FROM platform_stores WHERE node=$1) ORDER BY started_at DESC LIMIT 20`, r.node)
	if err != nil {
		return out, err
	}
	defer audit.Close()
	for audit.Next() {
		var line string
		if err := audit.Scan(&line); err != nil {
			return out, err
		}
		out.Actions = append(out.Actions, line)
	}
	return out, audit.Err()
}

func (op operator) apply(ctx context.Context, a action) (string, error) {
	r := op.registry
	if a.Operation == "create" {
		_, err := r.Create(ctx, a.Domain, op.provision)
		return "", err
	}
	s, err := r.lookup(ctx, a.Domain)
	if err != nil || s.Revision != a.Revision {
		return "", errors.New("revisione scaduta")
	}
	switch a.Operation {
	case "inspect":
		return "", nil
	case "activate", "suspend", "maintenance":
		state := map[string]string{"activate": "active", "suspend": "suspended", "maintenance": "maintenance"}[a.Operation]
		_, err = r.change(ctx, s, state)
	case "migrate", "reconcile":
		_, err = r.command(ctx, []string{"tenant:" + a.Operation, s.ID}, "", "")
	case "backup":
		if !filepath.IsAbs(op.backups) || !privateDir(op.backups) {
			return "", errors.New("directory backup non valida")
		}
		_, err = r.command(ctx, []string{"tenant:backup", s.ID, filepath.Join(op.backups, s.ID+"-"+a.ID)}, op.provision, op.recovery)
	case "invite":
		if s.State != "active" || s.Expired {
			return "", errors.New("negozio non attivo")
		}
		lock, err := r.lease(ctx, s, false)
		if err != nil {
			return "", err
		}
		defer releaseLease(lock)
		values, err := r.settings(s)
		if err != nil {
			return "", err
		}
		opts := bootstrap.QueueWorkerOptions()
		opts.Env = config.NewEnv(values)
		app, err := laravel.New(opts)
		if err != nil {
			return "", err
		}
		defer app.Close()
		defer app.WaitBackground(context.Background())
		return adminsetup.IssueCode(app.Context(ctx))
	case "plan":
		if !planName.MatchString(a.Plan) {
			return "", errors.New("piano non valido")
		}
		if a.Until != "" {
			if _, err = time.Parse("2006-01-02", a.Until); err != nil {
				return "", err
			}
		}
		if a.Configurator != s.Configurator {
			if s.State != "maintenance" && s.State != "preparing" {
				return "", errors.New("richiesta manutenzione")
			}
			if a.Configurator && !r.configuratorReady(ctx) {
				return "", errors.New("modulo non disponibile")
			}
		}
		var revision int64
		err = r.conn.Pool().QueryRowContext(ctx, `UPDATE platform_stores SET plan=$1,paid_until=nullif($2,'')::date,configurator=$3,plan_revision=plan_revision+1,revision=revision+CASE WHEN configurator=$3 THEN 0 ELSE 1 END WHERE id=$4 AND revision=$5 AND plan_revision=$6 AND access_until IS NULL RETURNING revision`, a.Plan, a.Until, a.Configurator, s.ID, s.Revision, a.PlanRevision).Scan(&revision)
	default:
		return "", errors.New("operazione non valida")
	}
	return "", err
}
func privateDir(path string) bool {
	st, err := os.Lstat(path)
	return err == nil && st.IsDir() && st.Mode().Perm()&0077 == 0
}
func (r *Registry) configuratorReady(ctx context.Context) bool {
	if !filepath.IsAbs(r.modules) {
		return false
	}
	entries, err := shopmodules.Load(r.modules)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.ID != shopmodules.Configurator || !entry.Enabled {
			continue
		}
		if _, err := shopmodules.VerifyEntry(r.modules, entry); err != nil {
			return false
		}
		client, err := shopmodules.NewConfiguratorClient(r.modules, entry)
		return err == nil && client.Ready(ctx) == nil
	}
	return false
}
func (r *Registry) inspect(ctx context.Context, view *summary) error {
	s, err := r.lookup(ctx, view.Domain)
	if err != nil {
		return err
	}
	lock, err := r.lease(ctx, s, false)
	if err != nil {
		return err
	}
	defer releaseLease(lock)
	values, err := r.settings(s)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, values["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	var size string
	var connections int
	if err = conn.QueryRow(ctx, `SELECT pg_size_pretty(pg_database_size(current_database())),count(*) FROM pg_stat_activity WHERE datname=current_database()`).Scan(&size, &connections); err != nil {
		return err
	}
	view.Resources = fmt.Sprintf("Database %s · %d connessioni", size, connections)
	var tracked bool
	if err := conn.QueryRow(ctx, "SELECT to_regclass('shop_sync_status') IS NOT NULL").Scan(&tracked); err != nil {
		return err
	}
	query := `SELECT supplier,automatic,synced,revision,cursor_id,0,0,false,'' FROM shop_suppliers ORDER BY supplier`
	if tracked {
		query = `SELECT s.supplier,s.automatic,s.synced,s.revision,s.cursor_id,
 coalesce(t.processed,0),coalesce(t.reused,0),coalesce(t.failed,false),
 coalesce(to_char(t.updated_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS')||' UTC · '||
 round(extract(epoch from t.updated_at-t.started_at),1)||' s','')
 FROM shop_suppliers s LEFT JOIN shop_sync_status t USING(supplier) ORDER BY s.supplier`
	}
	rows, err := conn.Query(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var automatic bool
		var synced, revision, cursor, processed, reused int64
		var failed bool
		var timing string
		if err := rows.Scan(&code, &automatic, &synced, &revision, &cursor, &processed, &reused, &failed, &timing); err != nil {
			return err
		}
		mode := "manuale"
		if automatic {
			mode = "automatico"
		}
		state := "In attesa"
		target := revision
		if r.catalog != nil {
			target, err = r.catalog.Latest(ctx, code)
			if err != nil {
				target = 0
			}
		}
		switch {
		case failed:
			state = "Errore, verifica i log del worker"
		case target == 0 || target < revision:
			state = "Revisione non disponibile"
		case synced == target:
			state = "Allineato"
		case revision == target && cursor > 0:
			state = "In corso"
		}
		line := fmt.Sprintf("%s · %s · %s · sincronizzato %d / %d · cursore %d", code, mode, state, synced, target, cursor)
		if timing != "" {
			line += fmt.Sprintf(" · %d esaminati, %d invariati · %s", processed, reused, timing)
		}
		view.Suppliers = append(view.Suppliers, line)
	}
	return rows.Err()
}
