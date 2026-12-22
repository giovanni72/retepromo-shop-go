package shops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func TestRemotePlansDisabled(t *testing.T) {
	n := Network{remotePlansDisabled: true}
	for _, action := range []string{"state", "plan-create", "plan-admin"} {
		var in, out bytes.Buffer
		if err := json.NewEncoder(&in).Encode(Command{Action: action}); err != nil {
			t.Fatal(err)
		}
		n.Local().serveCommand(t.Context(), &in, &out)
		var reply Reply
		if err := json.NewDecoder(&out).Decode(&reply); err != nil || reply.PlanProtocol != 0 || reply.OK != (action == "state") {
			t.Fatal(action, err, reply)
		}
	}
}

func TestRemotePlanLostReply(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	peer := Remote{Socket: filepath.Join(t.TempDir(), "p")}
	q := Command{Action: "plan-admin", Operation: "op", PlanRelease: "build", Actor: 1, Admin: &Administration{Action: "subscription", Domain: "pro.test", Reference: "ref", Generation: 3}}
	if _, err := callPlan(ctx, peer, q); !errors.Is(err, ErrNode) {
		t.Fatal(err)
	}
	for _, op := range []string{"op", "other"} {
		listener, err := net.Listen("unix", peer.Socket)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan bool, 1)
		go func() {
			for _, action := range []string{"subscription", "read-plan"} {
				c, e := listener.Accept()
				if e != nil {
					done <- false
					return
				}
				var in Command
				e = json.NewDecoder(c).Decode(&in)
				if e != nil || in.Admin == nil || in.Admin.Action != action || in.Admin.Generation != 3 || in.Admin.Reference != "ref" {
					c.Close()
					done <- false
					return
				}
				if action == "read-plan" {
					e = json.NewEncoder(c).Encode(Reply{OK: true, PlanProtocol: planProtocol, Admin: &AdminResult{Contract: &Contract{Operation: op}}})
				}
				c.Close()
				if e != nil {
					done <- false
					return
				}
			}
			done <- true
		}()
		result, err := callPlan(ctx, peer, q)
		listener.Close()
		if !<-done || (op == "op" && (err != nil || result.Contract == nil)) || (op != "op" && !errors.Is(err, ErrNode)) {
			t.Fatal(op, err)
		}
	}
}
