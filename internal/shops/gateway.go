package shops

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"app/internal/diskatomic"
)

type DomainRouter interface {
	Has(string) bool
	Assigned(string, string) bool
	Check(context.Context, string, string) error
	Switch(context.Context, string, string, string) error
}

func (g *Gateway) Has(id string) bool { return g.address(id) != "" }

type Gateway struct {
	Path, Reload string
	Addresses    map[string]string
	mu           sync.Mutex
	installed    sync.Map
}

var errRoute = errors.New("mappa dei domini non confermata")

func (g *Gateway) Check(ctx context.Context, domain, target string) error {
	_, err := g.Certificate(ctx, domain, target)
	return err
}
func (g *Gateway) Certificate(ctx context.Context, domain, target string) (*time.Time, error) {
	if d, e := Domain(domain); e != nil || d != domain {
		return nil, ErrDomain
	}
	addr, e := netip.ParseAddrPort(g.address(target))
	if e != nil || !addr.Addr().IsPrivate() || addr.Addr().Zone() != "" || addr.Port() == 0 {
		return nil, errRoute
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	c, e := (&net.Dialer{}).DialContext(ctx, "tcp", addr.String())
	if e != nil {
		return nil, e
	}
	defer c.Close()
	deadline, _ := ctx.Deadline()
	_ = c.SetDeadline(deadline)
	if _, e = c.Write([]byte("PROXY UNKNOWN\r\n")); e != nil {
		return nil, e
	}
	conn := tls.Client(c, &tls.Config{ServerName: domain, MinVersion: tls.VersionTLS12})
	if e := conn.HandshakeContext(ctx); e != nil {
		return nil, e
	}
	t := conn.ConnectionState().PeerCertificates[0].NotAfter.UTC()
	return &t, nil
}

func (g *Gateway) Switch(ctx context.Context, domain, source, target string) error {
	if !filepath.IsAbs(g.Path) || !filepath.IsAbs(g.Reload) || source == target || source != "" && g.address(source) == "" {
		return errRoute
	}
	if target == "" {
		if d, e := Domain(domain); e != nil || d != domain || source == "" {
			return errRoute
		}
		return g.update(domain, g.address(source), "")
	}
	if e := g.Check(ctx, domain, target); e != nil {
		return e
	}
	return g.update(domain, g.address(source), g.address(target))
}

func (g *Gateway) update(domain, old, next string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	raw, e := os.ReadFile(g.Path)
	if e != nil {
		return e
	}
	conf := string(raw)
	key := "    " + domain + " "
	if strings.Count(conf, "\n"+key) > 1 {
		return errRoute
	}
	current := key + old + ";\n"
	replacement := key + next + ";\n"
	switch {
	case next == "" && old != "":
		if !strings.Contains(conf, "\n"+key) {
			return g.reload()
		}
		if !strings.Contains(conf, "\n"+current) {
			return errRoute
		}
		conf = strings.Replace(conf, "\n"+current, "\n", 1)
	case strings.Contains(conf, "\n"+replacement):
		return g.reload()
	case old == "" && !strings.Contains(conf, "\n"+key) && strings.Count(conf, "\n}\nserver {") == 1:
		conf = strings.Replace(conf, "\n}\nserver {", "\n"+replacement+"}\nserver {", 1)
	case old != "" && strings.Contains(conf, "\n"+current):
		conf = strings.Replace(conf, "\n"+current, "\n"+replacement, 1)
	default:
		return errRoute
	}
	return g.replace(raw, []byte(conf))
}
func (g *Gateway) replace(raw, conf []byte) error {
	var e error
	if e = saveMap(g.Path+".previous", raw); e != nil {
		return e
	}
	if e = saveMap(g.Path, []byte(conf)); e != nil {
		return e
	}
	if e = g.reload(); e != nil {
		if re := saveMap(g.Path, raw); re != nil {
			return errors.Join(e, re)
		}
		return errors.Join(e, g.reload())
	}
	return nil
}
func (g *Gateway) reload() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, g.Reload).Run(); err != nil {
		return fmt.Errorf("%w: %v", errRoute, err)
	}
	return nil
}
func saveMap(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".gateway-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	return diskatomic.SyncDir(dir)
}

func (n *Network) ConfigureGateway(path, reload, addresses string) error {
	if path == "" && reload == "" && addresses == "" {
		return nil
	}
	g := &Gateway{Path: path, Reload: reload}
	if !filepath.IsAbs(path) || !filepath.IsAbs(reload) || json.Unmarshal([]byte(addresses), &g.Addresses) != nil || (len(g.Addresses) < 2 && g.Addresses["local"] == "") {
		return errRoute
	}
	seen := map[netip.AddrPort]bool{}
	for name, value := range g.Addresses {
		addr, e := netip.ParseAddrPort(value)
		if e != nil || !nodeAlias.MatchString(name) || addr.String() != value || !addr.Addr().IsPrivate() || addr.Addr().Zone() != "" || addr.Addr().Is4In6() || addr.Port() == 0 || seen[addr] {
			return errRoute
		}
		seen[addr] = true
	}
	n.UseRouter(g)
	return nil
}

func (n *Network) UseRouter(g DomainRouter) { n.gateway = g }

// A move must not stop a shop if the gateway disagrees with the registry.
func (g *Gateway) Assigned(domain, source string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	raw, e := os.ReadFile(g.Path)
	if e != nil {
		return false
	}
	key := "\n    " + domain + " "
	count := strings.Count(string(raw), key)
	if source == "" {
		return count == 0
	}
	return count == 1 && g.Has(source) && strings.Contains(string(raw), key+g.address(source)+";\n")
}

// Withdraw all routes in one reload, including any route missing from inventory.
func (g *Gateway) withdraw(id string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	addr := g.address(id)
	if addr == "" || id == "local" || !filepath.IsAbs(g.Path) || !filepath.IsAbs(g.Reload) {
		return errRoute
	}
	raw, err := os.ReadFile(g.Path)
	if err != nil {
		return err
	}
	before, after, ok := strings.Cut(string(raw), "\n}\nserver {")
	if !ok {
		return errRoute
	}
	kept := []string{}
	for _, line := range strings.Split(before, "\n") {
		if strings.HasSuffix(line, " "+addr+";") {
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[0] == "default" || line != "    "+fields[0]+" "+addr+";" {
				return errRoute
			}
			continue
		}
		kept = append(kept, line)
	}
	next := strings.Join(kept, "\n") + "\n}\nserver {" + after
	for _, field := range strings.Fields(next) {
		if strings.Trim(field, ";\\\"'") == addr {
			return errRoute
		}
	}
	if string(raw) == next {
		return g.reload()
	}
	return g.replace(raw, []byte(next))
}
