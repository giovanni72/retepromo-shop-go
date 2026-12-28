package storagebox

import (
	"errors"
	"testing"
)

func TestMissingProfileNeverPasses(t *testing.T) {
	m := Manager{Node: "node1", Home: t.TempDir()}
	if !errors.Is(m.Check(t.Context()), ErrUnconfigured) {
		t.Fatal("missing profile")
	}
}
