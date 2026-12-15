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
	Runtime     jsontext.Value `json:"runtime"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "uso: network-plan nodi.json")
		os.Exit(2)
	}
	data, err := os.Open(os.Args[1])
	if err == nil {
		defer data.Close()
		var fragment string
		fragment, err = plan(data)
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
	for _, n := range nodes {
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
		cost, err := shops.PlannedConnections(string(n.Runtime), n.Shops)
		if err != nil {
			return "", err
		}
		total := cost + n.CentralCost
		if total > n.Budget {
			return "", fmt.Errorf("%s: richieste %d connessioni, budget %d", addr, total, n.Budget)
		}
		fmt.Fprintf(&conf, "    # %s: %d/%d connessioni, margine %d\n", addr, total, n.Budget, n.Budget-total)
		for _, domain := range append([]string{n.Central}, n.Shops...) {
			name, err := shops.Domain(domain)
			if err != nil || name != domain || used[name] {
				return "", fmt.Errorf("dominio non valido o duplicato: %q", domain)
			}
			used[name] = true
			fmt.Fprintf(&conf, "    %s %s;\n", name, addr)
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
