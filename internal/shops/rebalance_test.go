package shops

import "testing"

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
	if !compatibleMove(src, dst) {
		t.Fatal("spazio sufficiente")
	}
	dst.FreeMiB--
	if compatibleMove(src, dst) {
		t.Fatal("spazio insufficiente")
	}
	dst.FreeMiB++
	dst.Release = "s"
	if compatibleMove(src, dst) {
		t.Fatal("release diverse")
	}
	dst.Release = "r"
	dst.Packages = nil
	if compatibleMove(src, dst) {
		t.Fatal("modulo assente")
	}
}
