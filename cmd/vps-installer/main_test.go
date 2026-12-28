package main

import (
	"app/internal/vps"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestTarget(t *testing.T) {
	t.Setenv("VPS_TARGETS", "192.168.10.3/32")
	r := vps.Request{IP: "192.168.10.3", User: "root", Port: 22}
	if !allowed(r) {
		t.Fatal("valid target")
	}
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "192.168.10.4", "server", "::1"} {
		r.IP = ip
		if allowed(r) {
			t.Fatal(ip)
		}
	}
	r.IP = "192.168.10.3"
	r.User = "root;date"
	if allowed(r) {
		t.Fatal("user")
	}
}

func TestRestoreInterrupted(t *testing.T) {
	dir := t.TempDir()
	var q queue
	if err := q.load(dir); err != nil {
		t.Fatal(err)
	}
	j := vps.Job{ID: "vps-test", Step: "SSH", Done: 1, State: "running"}
	if err := q.save(j); err != nil {
		t.Fatal(err)
	}
	if err := q.load(dir); err != nil {
		t.Fatal(err)
	}
	if got := q.list().Jobs[j.ID]; got.State != "paused" || got.Done != 1 {
		t.Fatal(got)
	}
}

func TestScripts(t *testing.T) {
	for _, s := range []string{inspect, accountScript, escrowScript, vaultScript, vaultSystemScript, supervisorScript, catalogScript, retireScript, monitorSetup("node1"), asService(monitorSetup("node1")), systemScript, databaseScript, tunnelScript, edgeScript, releaseScript, servicesScript, asService(servicesScript)} {
		if b, err := exec.Command("bash", "-n", "-c", s).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
}

func TestPrivateAndTunnel(t *testing.T) {
	t.Setenv("VPS_PRIVATE_IP", "192.168.10.1")
	_, ip, e := addresses(vps.Job{IP: "192.168.10.2"})
	if e != nil || ip != "192.168.10.2" {
		t.Fatal(ip)
	}
	q := queue{jobs: map[string]vps.Job{"one": {Tunnel: "10.50.0.2"}}}
	if q.freeIP() != "10.50.0.3" || wgKey("bad") {
		t.Fatal("tunnel")
	}
}

func TestRetireOnlyMatchingInstallation(t *testing.T) {
	j := vps.Job{IP: "10.1.1.1", Port: 22, User: "root", State: "done", ID: alias("key"), Fingerprint: "key"}
	r := vps.Request{IP: j.IP, Port: j.Port, User: j.User, Fingerprint: j.Fingerprint}
	if mayRetire(j, r) {
		t.Fatal("missing confirmation")
	}
	r.Confirm = j.ID
	if !mayRetire(j, r) {
		t.Fatal("unavailable")
	}
	r.IP = "10.1.1.2"
	if mayRetire(j, r) {
		t.Fatal("another host")
	}
}

func TestBootstrapProfileRequiresExactIdentity(t *testing.T) {
	t.Setenv("VPS_BOOTSTRAP_PIN", "SHA256:test")
	t.Setenv("VPS_BOOTSTRAP_TARGET", "ubuntu@192.168.10.3:22")
	r := vps.Request{User: "ubuntu", Fingerprint: "SHA256:test"}
	addr := "192.168.10.3:22"
	if !matchesProfile(r, addr) || matchesProfile(r, "192.168.10.4:22") || matchesProfile(r, "192.168.10.3:2222") {
		t.Fatal("endpoint mismatch")
	}
	r.User = "root"
	if matchesProfile(r, addr) {
		t.Fatal("user mismatch")
	}
	r.User = "ubuntu"
	r.Fingerprint = "SHA256:other"
	if matchesProfile(r, addr) {
		t.Fatal("fingerprint mismatch")
	}
}

func TestHealthOnlyForInstalledNodes(t *testing.T) {
	var q queue
	if err := q.load(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	q.jobs["node"] = vps.Job{State: "done"}
	q.health["node"] = vps.Health{Reachable: true}
	snapshot := q.list()
	q.jobs["node"] = vps.Job{State: "retired"}
	if !snapshot.Health["node"].Reachable || len(q.list().Health) != 0 {
		t.Fatal("stale health")
	}
}

func TestRenewalWindow(t *testing.T) {
	if !due(time.Now().Add(29*24*time.Hour)) || due(time.Now().Add(31*24*time.Hour)) {
		t.Fatal("renewal window")
	}
}

func TestBridgeReadiness(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VPS_BRIDGES", dir)
	j := vps.Job{ID: "vps-test"}
	defer hide(j)
	if err := expose(j, "10.50.0.2:18444"); err != nil {
		t.Fatal(err)
	}
	ack := bridgePath(j) + ".profile.ready"
	if err := os.WriteFile(ack, []byte(j.ID), 0600); err != nil {
		t.Fatal(err)
	}
	if err := expose(j, "10.50.0.2:18444"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ack); string(b) != j.ID {
		t.Fatal("lost ready marker")
	}
	if err := hide(j); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(bridgePath(j) + ".sock"); !os.IsNotExist(err) {
		t.Fatal("socket still active")
	}
}

func TestMonitorSetup(t *testing.T) {
	home := t.TempDir()
	setup := func() {
		cmd := exec.Command("bash", "-euo", "pipefail", "-c", "umask 077; systemctl(){ printf '%s\\n' \"$*\" >> actions; }\n"+monitorSetup("node1"))
		cmd.Dir = home
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, out)
		}
	}
	setup()
	for _, file := range []string{"monitor.json", "bin/monitor_fleet.py", ".config/systemd/user/rp-monitor.timer", ".config/systemd/user/rp-monitor.service"} {
		if info, e := os.Stat(home + "/" + file); e != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal(file, e)
		}
	}
	if b, e := os.ReadFile(home + "/monitor.json"); e != nil || string(b) != "{\"node\":\"node1\",\"vault\":\"auto\",\"http\":{}}\n" {
		t.Fatal(e, string(b))
	}
	if e := os.WriteFile(home+"/monitor.json", []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	setup()
	if b, e := os.ReadFile(home + "/monitor.json"); e != nil || string(b) != "existing" {
		t.Fatal("overwritten configuration")
	}
}
