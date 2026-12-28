package shops

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/storagebox"
)

type Command struct {
	Account                              *storagebox.Action `json:",omitempty"`
	Policy                               *BackupPolicy      `json:",omitempty"`
	PlanTerms                            *PlanTerms
	PlanRelease                          string
	Admin                                *Administration
	Approval                             *releaseagent.Proposal
	Assistance                           *Assistance
	Action, Domain, Reference, Operation string
	Actor                                int64
	Ticket                               Ticket
	Store                                Store
}
type Reply struct {
	Account                      *storagebox.AccountStatus `json:",omitempty"`
	PlanProtocol                 int
	Claims                       []PaymentClaim `json:",omitempty"`
	Connections, ConnectionLimit int
	Backups                      []BackupReport
	Admin                        *AdminResult
	Inventory                    []Listing
	Archives                     []ArchiveInfo
	Resources                    NodeResources
	Approval                     *releaseagent.Proposal
	Packages                     map[string]string
	SizeMiB                      uint64
	Created                      Store
	Known, Sealed                bool
	Hold                         string
	Active                       bool
	Budget, MaxShops             int
	OK                           bool
	Ticket                       Ticket
	Stores                       []Store
	Release                      string
	FreeMiB                      uint64
	Code                         string
}

var ErrNode = errors.New("operazione nodo non confermata")
var nodeAlias = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")

func (n LocalNode) ListenAgent(ctx context.Context) (func(), error) {
	path := filepath.Join(n.root, "control.sock")
	if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSocket != 0 {
		if e = os.Remove(path); e != nil {
			return nil, e
		}
	}
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if e != nil {
		return nil, e
	}
	if e = os.Chmod(path, 0600); e != nil {
		l.Close()
		return nil, e
	}
	slots := make(chan struct{}, 4)
	stop, done := context.WithCancel(ctx)
	go func() {
		for {
			c, e := l.AcceptUnix()
			if e != nil {
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				c.Close()
				continue
			}
			go func() {
				defer func() { c.Close(); <-slots }()
				child, cancel := context.WithTimeout(stop, 30*time.Minute)
				defer cancel()
				closeConn := context.AfterFunc(child, func() { c.Close() })
				defer closeConn()
				n.serveCommand(child, c, c)
			}()
		}
	}()
	return func() {
		done()
		l.Close()
		for range cap(slots) {
			slots <- struct{}{}
		}
	}, nil
}

func readFrame(r *bufio.Reader, dst any) error {
	line, e := r.ReadSlice('\n')
	if e != nil {
		return ErrNode
	}
	return json.Unmarshal(line, dst)
}
func (n LocalNode) serveCommand(ctx context.Context, in io.Reader, out io.Writer) {
	r := bufio.NewReaderSize(in, 128<<10)
	var q Command
	if readFrame(r, &q) != nil {
		return
	}
	result := Reply{PlanProtocol: planProtocol}
	if n.remotePlansDisabled {
		result.PlanProtocol = 0
		if q.Action == "plan-create" || q.Action == "plan-admin" {
			_ = json.NewEncoder(out).Encode(result)
			return
		}
	}
	var err error
	switch q.Action {
	case "storage-account":
		if !n.satellite || q.Actor < 1 || q.Account == nil || !q.Account.Valid() || q.Reference != n.account.Node {
			err = ErrNode
			break
		}
		if q.Account.Operation == "activate" && (q.Policy == nil || n.SetBackupPolicy(*q.Policy) != nil) {
			err = ErrBackup
			break
		}
		result.Account = n.configureStorage(ctx, *q.Account)
	case "placement":
		result, err = n.placementState(ctx, q)
	case "plan-create":
		result.Created, result.Code, err = n.createApproved(ctx, q)
	case "plan-admin":
		result.Admin, err = n.applyPlanCommand(ctx, q)
	case "admin":
		result.Admin, err = n.applyAdmin(ctx, q.Admin, q.Actor, q.Operation)
	case "archives":
		result.Archives, err = n.archives(ctx)
	case "erase-copies":
		err = n.eraseInactiveCopies(ctx, q.Domain, q.Reference)
	case "purge":
		if q.Actor < 1 || q.Domain == "" || !archiveName.MatchString(q.Reference) {
			err = ErrNode
			break
		}
		_, err = retention(ctx, n.provision.String(), n.root, 30, q.Reference, q.Domain)
	case "update":
		if n.UpdateNode == nil {
			err = ErrNode
			break
		}
		result.Approval, err = n.UpdateNode(ctx, q.Approval)
	case "state", "freeze":
		n.mu.RLock()
		s, known := n.stores[q.Domain]
		site := n.sites[q.Domain]
		result.Active = site != nil && (site.Available == nil || site.Available())
		result.Known = known
		result.Hold = s.hold
		n.mu.RUnlock()
		if q.Action == "freeze" {
			if !known || !operationID.MatchString(q.Operation) {
				err = ErrDomain
			} else if s.hold != q.Operation {
				err = n.Hold(ctx, q.Domain, s.Reference, q.Operation, q.Actor)
			}
		}
	case "payment-apply":
		err = n.applyClaim(ctx, q.Domain, q.Operation, q.Reference)
	case "payment-free":
		if !n.paymentMu.TryLock() {
			err = ErrNode
			break
		}
		if !n.connections.fence(q.Reference) {
			err = ErrNode
		} else {
			err = n.scopeFree(q.Domain, q.Operation, q.Reference)
		}
		n.paymentMu.Unlock()
	case "paypal-available":
		err = n.checkPayPalScope(q.Domain, q.Reference)
	case "inspect":
		n.mu.RLock()
		s, ok := n.stores[q.Domain]
		active := n.sites[q.Domain] != nil
		n.mu.RUnlock()
		if !ok || !active || s.hold != "" || s.Removal != "" {
			err = ErrNode
			break
		}
		result.Created = s
		result.Packages, err = n.packages(s.Modules)
		if err != nil || len(result.Packages) != len(s.Modules) {
			err = ErrNode
			break
		}
		var size int64
		if err = n.registry.QueryRow(ctx, "SELECT pg_database_size($1::name)", s.ID).Scan(&size); err != nil {
			break
		}
		err = filepath.WalkDir(filepath.Join(n.root, s.ID, "media"), func(_ string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() {
				return nil
			}
			info, e := d.Info()
			if e != nil {
				return e
			}
			size += info.Size()
			return ctx.Err()
		})
		result.SizeMiB = uint64(size>>20) + 1
		result.Release = n.release
	case "capacity":
		err = n.checkCapacity(ctx, q.Domain)
		if err == nil {
			result.Packages, err = n.packages(q.Store.Modules)
			if len(result.Packages) != len(q.Store.Modules) {
				err = ErrNode
			}
		}
		if err != nil {
			break
		}
		fallthrough
	case "status":
		result.Resources, result.FreeMiB, err = n.resources()
		result.Budget, result.MaxShops = n.limits.budget, n.limits.stores
		result.Release = n.release
		result.Stores = n.Panel()
		if q.Action == "status" {
			if q.Policy != nil && n.satellite {
				if err = n.SetBackupPolicy(*q.Policy); err != nil {
					break
				}
			}
			probe, cancel := context.WithTimeout(ctx, time.Second)
			_ = n.registry.QueryRow(probe, "SELECT count(*), current_setting('max_connections')::int FROM pg_stat_activity WHERE backend_type='client backend'").Scan(&result.Connections, &result.ConnectionLimit)
			cancel()
			result.Claims = n.connections.claims(time.Now())
			result.Inventory = n.listings(ctx, result.Stores)
			result.Backups, _ = n.backupReports(ctx)
			n.backupHealth(&result.Resources, result.Backups, result.Stores)
		}
	case "create":
		s := q.Store
		result.Created, result.Code, err = n.Create(ctx, Store{placementAttempt: q.Operation, SendInvite: s.SendInvite, Domain: s.Domain, Name: s.Name, Email: s.Email, Modules: s.Modules}, q.Assistance)
	case "hold":
		err = n.Hold(ctx, q.Domain, q.Reference, q.Operation, q.Actor)
	case "export":
		result.Ticket, err = n.Export(ctx, q.Domain, q.Operation)
		if err == nil {
			defer n.removeTransport(result.Ticket.Archive)
		}
	case "stage":
		err = n.receive(ctx, q.Ticket, q.Actor, r)
	case "fence-move":
		result, err = n.fenceMove(ctx, q)
	case "discard-stage":
		err = n.discardStage(ctx, q)
	case "recover-release":
		err = n.recoverRelease(ctx, q)
	case "sealed":
		err = n.registry.QueryRow(ctx, `SELECT EXISTS(SELECT FROM managed_operations o JOIN managed_shops s ON s.id=o.shop_id
 WHERE o.operation=$1 AND s.domain=$2 AND s.hold=o.operation AND s.assignment_generation=o.generation
 AND o.actor>0 AND o.sealed AND o.finished_at IS NULL AND s.removal='')`, q.Operation, q.Domain).Scan(&result.Sealed)
	case "activate-stage":
		err = n.releaseHold(ctx, q.Domain, q.Operation, true)
	case "seal":
		err = n.Seal(ctx, q.Domain, q.Operation)
	case "retain":
		err = n.retain(ctx, q.Domain, q.Operation)
	case "release":
		err = n.Release(ctx, q.Domain, q.Operation)
	case "restart":
		err = n.Restart(ctx, q.Domain, q.Reference)
	default:
		err = ErrNode
	}
	result.OK = err == nil
	if json.NewEncoder(out).Encode(result) != nil || err != nil || q.Action != "export" {
		return
	}
	dir, e := n.ArchiveDir(result.Ticket.Archive)
	if e != nil {
		return
	}
	tw := tar.NewWriter(out)
	if tw.AddFS(os.DirFS(dir)) == nil {
		_ = tw.Close()
	}
}

func (n LocalNode) receive(ctx context.Context, t Ticket, actor int64, in io.Reader) error {
	dst, e := n.ArchiveDir(t.Archive)
	if e != nil {
		return e
	}
	root := filepath.Dir(dst)
	if e = os.MkdirAll(root, 0700); e != nil || !privateDir(root) {
		return ErrBackup
	}
	tmp, e := os.MkdirTemp(root, ".incoming-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	if e = extract(ctx, tmp, in); e != nil {
		return e
	}
	digest, err := archiveDigest(ctx, tmp)
	if err != nil || !strings.HasSuffix(t.Archive, "-"+digest) {
		return ErrBackup
	}
	if e = diskatomic.RenameNew(tmp, dst); e != nil {
		return e
	}
	defer n.removeTransport(t.Archive)
	return n.Stage(ctx, t, actor)
}

func extract(ctx context.Context, dir string, in io.Reader) error {
	tr := tar.NewReader(in)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			return nil
		}
		if e == nil && h.Typeflag == tar.TypeDir {
			name := strings.TrimSuffix(h.Name, "/")
			if !fs.ValidPath(name) || name == "." || os.MkdirAll(filepath.Join(dir, name), 0700) != nil {
				return ErrBackup
			}
			continue
		}
		if e != nil || ctx.Err() != nil || h.Typeflag != tar.TypeReg || !fs.ValidPath(h.Name) || h.Name == "." {
			return ErrBackup
		}
		dst := filepath.Join(dir, h.Name)
		if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
			return e
		}
		f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = io.Copy(f, tr)
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e != nil || ce != nil {
			return ErrBackup
		}
	}
}

// Remote only accepts aliases from the operator's SSH configuration.
type Remote struct{ Alias, Socket, Config string }

func (r Remote) Call(ctx context.Context, q Command, input io.Reader, output io.Writer) (Reply, error) {
	if q.Action == "export" && output == nil {
		return Reply{}, ErrNode
	}
	if r.Socket != "" {
		c, e := (&net.Dialer{}).DialContext(ctx, "unix", r.Socket)
		if e != nil {
			return Reply{}, e
		}
		defer c.Close()
		stop := context.AfterFunc(ctx, func() { c.Close() })
		defer stop()
		if json.NewEncoder(c).Encode(q) != nil {
			return Reply{}, ErrNode
		}
		if input != nil {
			if _, e = io.Copy(c, input); e != nil {
				return Reply{}, e
			}
		}
		_ = c.(*net.UnixConn).CloseWrite()
		br := bufio.NewReaderSize(c, 8<<20)
		var res Reply
		if readFrame(br, &res) != nil || !res.OK {
			return Reply{}, ErrNode
		}
		if output != nil {
			_, e = io.Copy(output, br)
		}
		return res, e
	}
	if !nodeAlias.MatchString(r.Alias) {
		return Reply{}, ErrNode
	}
	args := []string{"-T", "-oBatchMode=yes", "-oStrictHostKeyChecking=yes", "-oConnectTimeout=5", "-oClearAllForwardings=yes"}
	if r.Config != "" {
		args = append(args, "-F", r.Config)
	}
	cmd := exec.CommandContext(ctx, "ssh", append(args, "--", r.Alias)...)
	data, e := json.Marshal(q)
	if e != nil {
		return Reply{}, e
	}
	body := bytes.NewReader(append(data, '\n'))
	cmd.Stdin = body
	if input != nil {
		cmd.Stdin = io.MultiReader(body, input)
	}
	pipe, e := cmd.StdoutPipe()
	if e != nil {
		return Reply{}, e
	}
	if e = cmd.Start(); e != nil {
		return Reply{}, e
	}
	br := bufio.NewReaderSize(pipe, 8<<20)
	var res Reply
	e = readFrame(br, &res)
	if e == nil && res.OK && output != nil {
		_, e = io.Copy(output, br)
	}
	if e != nil || !res.OK {
		_ = cmd.Process.Kill()
	}
	if cmd.Wait() != nil || e != nil || !res.OK {
		return Reply{}, ErrNode
	}
	return res, nil
}

func (n *Network) ConfigureAgents(raw string) error {
	if raw == "" && n.gateway == nil {
		return nil
	}
	var aliases []string
	if raw != "" && json.Unmarshal([]byte(raw), &aliases) != nil {
		return ErrNode
	}
	peers := make(map[string]Remote)
	for _, alias := range aliases {
		if alias == "local" || !nodeAlias.MatchString(alias) || peers[alias].Alias != "" {
			return ErrNode
		}
		peers[alias] = Remote{Alias: alias}
	}
	return n.MonitorAgents(peers)
}
func (n *Network) MonitorAgents(peers map[string]Remote) error {
	if n.profiles != nil {
		return ErrNode
	}
	for id, p := range peers {
		if !nodeAlias.MatchString(id) || id == "local" || id != p.Alias {
			return ErrNode
		}
	}
	if err := n.loadMembers(peers); err != nil {
		return err
	}
	if len(n.profiles) > 0 || n.gateway != nil {
		n.tasks.Go(n.retryMoveCleanup)
	}
	for _, peer := range n.profiles {
		n.watchPeer(peer)
	}
	return nil
}
func logProbe(peer Remote) { slog.Warn("Sonda VPS fallita", "nodo", peer.Alias) }
func (n *Network) probe(ctx context.Context, peer Remote) error {
	n.membership.RLock()
	defer n.membership.RUnlock()
	if _, ok := n.activePeers()[peer.Alias]; !ok {
		return nil
	}
	probe := Command{Action: "status"}
	if p, e := n.BackupPolicy(); e == nil && !n.satellite {
		probe.Policy = &p
	}
	r, e := peer.Call(ctx, probe, nil, nil)
	if e != nil {
		return e
	}
	if r.Release == n.release && len(r.Claims) > 0 {
		select {
		case n.connections.reports <- paymentReport{peer, r.Claims}:
		default:
		}
	}
	domains := []string{}
	for _, s := range r.Stores {
		if d, e := Domain(s.Domain); e != nil || d != s.Domain {
			return ErrDomain
		}
		domains = append(domains, s.Domain)
	}
	conn, e := pgx.Connect(ctx, n.provision.String())
	if e != nil {
		return e
	}
	defer conn.Close(context.Background())
	_, e = conn.Exec(ctx, `INSERT INTO public.managed_nodes(id,name,release,last_seen,free_mib,domains,db_budget,max_shops,resources,inventory,backups) VALUES($1,$1,$2,now(),$3,$4,$5,$6,$7,$8,$9)
 ON CONFLICT(id) DO UPDATE SET backups=excluded.backups,inventory=excluded.inventory,resources=excluded.resources,release=excluded.release,last_seen=now(),free_mib=excluded.free_mib,domains=excluded.domains,db_budget=excluded.db_budget,max_shops=excluded.max_shops`, peer.Alias, r.Release, r.FreeMiB, domains, r.Budget, r.MaxShops, r.Resources, r.Inventory, r.Backups)
	return e
}
