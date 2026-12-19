// Command network-plan validates independent SaaS nodes and generates an
// nginx stream fragment. TLS terminates at the selected node.
package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"

	"app/internal/shops"
)

type node struct {
	Address     string         `json:"address"`
	Central     string         `json:"central"`
	Shops       []string       `json:"shops"`
	Budget      int            `json:"budget"`
	CentralCost int            `json:"central_cost"`
	Memory      int            `json:"memory_mib,omitempty"`
	CPU         int            `json:"cpu,omitempty"`
	MaxStores   int            `json:"max_stores,omitempty"`
	Runtime     jsontext.Value `json:"runtime"`
}

func main() {
	if len(os.Args) != 2 && len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "uso: network-plan nodi.json [nuovi-domini.json]")
		os.Exit(2)
	}
	data, err := os.Open(os.Args[1])
	if err == nil {
		defer data.Close()
		var fragment string
		if len(os.Args) == 3 {
			var domains []string
			var raw []byte
			raw, err = os.ReadFile(os.Args[2])
			if err == nil {
				err = json.Unmarshal(raw, &domains)
			}
			if err == nil {
				fragment, err = distribute(data, domains)
			}
		} else {
			fragment, err = plan(data)
		}
		if err == nil {
			_, err = fmt.Print(fragment)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func plan(input io.Reader) (string, error) {
	return distribute(input, nil)
}
func distribute(input io.Reader, domains []string) (string, error) {
	var nodes []node
	if err := json.UnmarshalRead(input, &nodes, json.RejectUnknownMembers(true)); err != nil {
		return "", err
	}
	if len(nodes) == 0 {
		return "", errors.New("piano vuoto")
	}
	used := map[string]bool{}
	addresses := map[netip.AddrPort]bool{}
	var conf strings.Builder
	conf.WriteString("map_hash_bucket_size 512;\nmap $ssl_preread_server_name $retepromo_node {\n    default \"\";\n")
	usage := make([]shops.Resources, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		addr, err := netip.ParseAddrPort(n.Address)
		ip := addr.Addr()
		localBackend := ip.IsLoopback() && addr.Port() != 443
		if err != nil || addr.Port() == 0 || ip.Zone() != "" || ip.Is4In6() || !(ip.IsPrivate() || localBackend) || addresses[addr] {
			return "", fmt.Errorf("indirizzo privato mancante, duplicato o non valido: %q", n.Address)
		}
		addresses[addr] = true
		if n.Budget < 1 || n.Budget > 100000 || n.CentralCost < 1 || n.CentralCost > n.Budget {
			return "", errors.New("budget o riserva centrale non validi")
		}
		if n.Runtime == nil {
			n.Runtime = jsontext.Value("{}")
		}
		usage[i], err = shops.PlannedResources(string(n.Runtime), n.Shops)
		if err != nil {
			return "", err
		}
		total := usage[i].Connections + n.CentralCost
		if total > n.Budget {
			return "", fmt.Errorf("%s: richieste %d connessioni, budget %d", addr, total, n.Budget)
		}
		if !n.fits(usage[i], len(n.Shops)) {
			return "", fmt.Errorf("capacità del nodo %s superata o non valida", addr)
		}
		for _, domain := range append([]string{n.Central}, n.Shops...) {
			name, err := shops.Domain(domain)
			if err != nil || name != domain || used[name] {
				return "", fmt.Errorf("dominio non valido o duplicato: %q", domain)
			}
			used[name] = true
		}
	}
	for _, domain := range domains {
		if name, err := shops.Domain(domain); err != nil || name != domain || used[domain] {
			return "", fmt.Errorf("dominio non valido o duplicato: %q", domain)
		}
		used[domain] = true
		best := -1
		score := 2.0
		var selected shops.Resources
		for i, n := range nodes {
			extra, err := shops.PlannedResources(string(n.Runtime), []string{domain})
			if err != nil {
				return "", err
			}
			extra.Connections += usage[i].Connections
			extra.MemoryMiB += usage[i].MemoryMiB
			extra.CPU += usage[i].CPU
			count := len(n.Shops) + 1
			if !n.fits(extra, count) {
				continue
			}
			load := n.load(extra, count)
			if load < score {
				best, score, selected = i, load, extra
			}
		}
		if best < 0 {
			return "", fmt.Errorf("nessun nodo disponibile per %s", domain)
		}
		nodes[best].Shops = append(nodes[best].Shops, domain)
		usage[best] = selected
	}
	for i, n := range nodes {
		total := usage[i].Connections + n.CentralCost
		fmt.Fprintf(&conf, "    # %s: %d/%d connessioni, margine %d, %d MiB, %d CPU, %d negozi\n", n.Address, total, n.Budget, n.Budget-total, usage[i].MemoryMiB, usage[i].CPU, len(n.Shops))
		for _, domain := range append([]string{n.Central}, n.Shops...) {
			fmt.Fprintf(&conf, "    %s %s;\n", domain, n.Address)
		}
	}
	conf.WriteString(`}
server {
    listen 443;
    ssl_preread on;
    proxy_protocol on;
    proxy_connect_timeout 3s;
    proxy_next_upstream off;
    proxy_pass $retepromo_node;
}
`)
	return conf.String(), nil
}

func (n node) fits(r shops.Resources, count int) bool {
	return r.Connections+n.CentralCost <= n.Budget && (n.Memory == 0 || r.MemoryMiB <= n.Memory) && (n.CPU == 0 || r.CPU <= n.CPU) && (n.MaxStores == 0 || count <= n.MaxStores)
}
func (n node) load(r shops.Resources, count int) float64 {
	load := float64(r.Connections+n.CentralCost) / float64(n.Budget)
	for _, pair := range [][2]int{{r.MemoryMiB, n.Memory}, {r.CPU, n.CPU}, {count, n.MaxStores}} {
		if pair[1] > 0 {
			load = max(load, float64(pair[0])/float64(pair[1]))
		}
	}
	return load
}
