package shops

import (
	"encoding/json"
	"testing"
	"time"
)

func TestPlacementPairs(t *testing.T) {
	limits := thresholds{85, 85, 85, 90}
	a := Node{ID: "a", Online: true, Status: "active", Shops: 1}
	b := Node{ID: "b", Online: true, Status: "active"}
	check := func(want string, nodes ...Node) {
		t.Helper()
		got := limits.pairs(nodes)
		if want == "" && len(got) > 0 || want != "" && (len(got) == 0 || got[0].from.ID+got[0].to.ID != want) {
			t.Fatalf("expected %q, got %+v", want, got)
		}
	}
	check("", a, b)
	a.Shops = 2
	b.Status = "draining"
	check("", a, b)
	b.Status = "active"
	check("ab", a, b)
	b.Online = false
	check("", a, b)
	b.Online = true
	b.Alerts = []string{"CPU"}
	check("", a, b)
	b.Alerts = nil
	b.MaxShops = 1
	check("", a, b)
	a.MaxShops, b.MaxShops = 3, 20
	b.Shops = 4
	check("ab", a, b)
	c := Node{ID: "c", Online: true, Status: "draining", Shops: 1}
	check("cb", a, b, c)
	c.Status = "active"
	cpu := 92.
	c.Resources.CPU = &cpu
	check("cb", a, b, c)
}

func TestCompatibleMove(t *testing.T) {
	src := Reply{Release: "r", Packages: map[string]string{"module": "v"}, SizeMiB: 10}
	dst := src
	dst.FreeMiB = 30
	if compatibleMove("older", src, dst) {
		t.Fatal("protocollo del centrale non allineato")
	}
	if !compatibleMove("r", src, dst) {
		t.Fatal("spazio sufficiente")
	}
	dst.FreeMiB--
	if compatibleMove("r", src, dst) {
		t.Fatal("spazio insufficiente")
	}
	dst.FreeMiB++
	dst.Release = "s"
	if compatibleMove("r", src, dst) {
		t.Fatal("release diverse")
	}
	dst.Release = "r"
	dst.Packages = nil
	if compatibleMove("r", src, dst) {
		t.Fatal("modulo assente")
	}
}

func TestWeightedPlacement(t *testing.T) {
	a := Node{ID: "a", Domains: []string{"big", "small"}, Shops: 2, Online: true, Status: "active"}
	b := Node{ID: "b", Domains: []string{"one", "two"}, Shops: 2, Online: true, Status: "active"}
	loads := workloads{"a": {"big": 80, "small": 30}, "b": {"one": 20, "two": 15}}
	limits := thresholds{85, 85, 85, 90}
	pairs := limits.weightedPairs([]Node{a, b}, loads)
	if len(pairs) != 1 || pairs[0].from.ID != "a" || loads.improvement(a, b)["small"] != 60 || loads.improvement(a, b)["big"] != 0 {
		t.Fatal(pairs)
	}
	delete(loads["b"], "one")
	if len(limits.weightedPairs([]Node{a, b}, loads)) != 0 {
		t.Fatal("campione incompleto")
	}
	a.Shops, b.Shops = 1, 1
	a.Domains, b.Domains = []string{"big"}, []string{"two"}
	if len(limits.weightedPairs([]Node{a, b}, loads)) != 0 {
		t.Fatal("un negozio per nodo")
	}
}

func TestRecentLoads(t *testing.T) {
	now := time.Now()
	s := ShopLoad{At: now, trafficWindow: trafficWindow{End: now, Requests: 10, Rejected: 2, P95: 500000}, Imports: 1, Orders: 24, Jobs: 2, Database: 1 << 30}
	data, err := json.Marshal([]Listing{{Domain: "test", Node: "n", Load: &s}})
	if err != nil {
		t.Fatal(err)
	}
	var rows []Listing
	if err = json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if recentLoads(rows, now)["n"]["test"] != 54 || len(recentLoads(rows, now.Add(91*time.Second))) != 0 {
		t.Fatal(string(data))
	}
	rows[0].Moving = true
	if len(recentLoads(rows, now)) != 0 {
		t.Fatal("trasferimento in corso")
	}
}
