package shops

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"app/internal/mediaquota"
)

func TestNetworkMediaSpaces(t *testing.T) {
	n := Network{root: t.TempDir(), stores: map[string]Store{}}
	refs := map[string]bool{"unknown": true}
	for i := range 12 {
		ref := fmt.Sprint(i)
		s := Store{Reference: ref, Domain: ref + ".test", ID: fmt.Sprintf("shop_%024x", i), Storefront: "suspended"}
		root := filepath.Join(n.root, s.ID, "media")
		if err := os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		if err := mediaquota.Init(t.Context(), root, int64(i)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "file"), make([]byte, 100+i), 0600); err != nil {
			t.Fatal(err)
		}
		if i == 8 {
			s.Removal = "pending"
		}
		if i == 9 {
			if err := os.Remove(filepath.Join(mediaquota.Directory(root), "limit")); err != nil {
				t.Fatal(err)
			}
		}
		n.stores[s.Domain] = s
		if i != 10 {
			refs[ref] = true
		}
	}
	result := n.MediaSpaces(t.Context(), refs)
	if len(result) != len(refs) {
		t.Fatal(result)
	}
	for ref, space := range result {
		if !refs[ref] {
			t.Fatal("unrequested shop", ref)
		}
		if ref == "unknown" || ref == "8" || ref == "9" {
			if space != nil {
				t.Fatal(ref, space)
			}
			continue
		}
		if space == nil || fmt.Sprint(space.Used-100) != ref || space.Limit != (space.Used-100)*mediaquota.MiB {
			t.Fatal(ref, space)
		}
	}
}
