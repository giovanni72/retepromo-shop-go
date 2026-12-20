package shops

import "testing"

func TestDirectoryDuringMoveAndOutage(t *testing.T) {
	nodes := map[string][]Listing{"local": {{Domain: "a.test", Generation: 1}, {Domain: "b.test", Generation: 1}}, "second": {{Domain: "a.test", Generation: 2}}}
	list := mergeListings(nodes, map[string]bool{"local": true}, map[string]string{"a.test": "second", "c.test": "second"}, map[string]bool{"a.test": true})
	if len(list) != 3 || list[0].Generation != 2 || !list[0].Moving || !list[0].Stale || list[1].Stale || !list[2].Stale || list[2].Domain != "c.test" {
		t.Fatal(list)
	}
}
