package shops

import (
	"testing"
	"testing/synctest"
)

func TestDomainDumpJoinsCopyBeforeWaitingMutation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := &Network{}
		full := n.domainAccess("a.test", true)
		entered := false
		done := make(chan struct{})
		go func() {
			defer close(done)
			release := n.lockDomain("a.test")
			entered = true
			release()
		}()
		synctest.Wait()

		dump, ok := n.tryReadDomain("a.test")
		if !ok {
			t.Fatal("a waiting mutation blocked the dump")
		}
		full()
		synctest.Wait()
		if entered {
			t.Fatal("mutation entered during a dump")
		}
		dump()
		<-done
		if !entered || len(n.locks) != 0 {
			t.Fatal("mutation not served or lock retained")
		}
	})
}

func TestDomainMutationExcludesReaders(t *testing.T) {
	n := &Network{}
	release := n.lockDomain("a.test")
	if _, ok := n.tryReadDomain("a.test"); ok {
		t.Fatal("dump entered during a mutation")
	}
	other, ok := n.tryReadDomain("b.test")
	if !ok {
		t.Fatal("other shops must proceed")
	}
	other()
	release()
	again, ok := n.tryReadDomain("a.test")
	if !ok {
		t.Fatal("lock not released")
	}
	again()
	if len(n.locks) != 0 {
		t.Fatal("lock retained")
	}
}

func TestDomainMutationPrecedesNextHeavyCopy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := &Network{}
		full := n.domainAccess("a.test", true)
		order := make(chan string, 2)
		go func() {
			defer n.lockDomain("a.test")()
			order <- "mutation"
		}()
		synctest.Wait()
		go func() {
			defer n.domainAccess("a.test", true)()
			order <- "media"
		}()
		synctest.Wait()
		full()
		if first, second := <-order, <-order; first != "mutation" || second != "media" {
			t.Fatalf("unexpected order: %s then %s", first, second)
		}
	})
}
