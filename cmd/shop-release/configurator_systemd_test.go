//go:build linux

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/internal/buildidentity"
	p "app/internal/configprotocol"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/shopmodules"
)

// Only tests/configurator-systemd.sh creates these disposable user units.
func TestConfiguratorSystemd(t *testing.T) {
	dir := os.Getenv("CONFIGURATOR_SYSTEMD_TEST")
	if dir == "" {
		t.Skip("run tests/configurator-systemd.sh")
	}
	if filepath.Dir(dir) != "/tmp" || !strings.HasPrefix(filepath.Base(dir), "rp6-test-") {
		t.Fatal("invalid fixture directory")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	root := filepath.Join(dir, "control")
	modules := filepath.Join(dir, "modules")
	unit := func(id string) string { return filepath.Base(dir) + "-" + id + ".service" }
	s := &updateSupervisor{root: root, env: filepath.Join(dir, "shop.env"), channel: "preview", wake: make(chan struct{}, 1), units: managedServices{web: unit("web"), moduleRoot: modules, managedModules: map[string]string{}}}
	for _, id := range []string{shopmodules.Stripe, shopmodules.Koala, shopmodules.Configurator} {
		s.units.managedModules[id] = unit(id)
	}
	spec, err := readDeploymentEnv(s.env)
	check(err)
	check(s.units.configure(spec.values["APP_URL"], spec.values["APP_URL"]))
	binary, err := os.Open(filepath.Join(dir, "app"))
	check(err)
	digest, err := buildidentity.Digest(binary)
	check(err)
	check(binary.Close())
	active := releasecontrol.Release{Directory: "release", Version: "1.0.0", Channel: "preview", Sequence: 1, FeedSHA256: digest, ManifestSHA256: digest, BinarySHA256: digest}
	lease, err := releasecontrol.Acquire(root, true, true)
	check(err)
	lease.Close()
	check(releasecontrol.Save(root, releasecontrol.State{Format: 1, ConfigSHA256: spec.digest, Active: active}))
	check(os.Symlink(linkTarget(active), filepath.Join(root, "current")))
	socket := filepath.Join(root, "control.sock")
	listener, err := net.Listen("unix", socket)
	check(err)
	check(os.Chmod(socket, 0600))
	server := &http.Server{Handler: s.routes()}
	go server.Serve(listener)
	defer server.Close()
	run := func(expected string, timeout time.Duration) {
		t.Helper()
		job, err := readModuleJournal(root)
		check(err)
		op, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		check(s.applyModuleOperation(op, *job))
		final, err := readModuleJournal(root)
		check(err)
		if final.Phase != expected {
			t.Fatalf("%s: phase %s", job.Proposal.Action, final.Phase)
		}
		t.Log(job.Proposal.Action, final.Phase)
	}
	upload := func(version string) {
		t.Helper()
		f, err := os.Open(filepath.Join(dir, "product-configurator-"+version+"-linux-arm64.rpmodule"))
		check(err)
		defer f.Close()
		preview, err := releaseagent.PreviewModulePackage(ctx, socket, digest, f)
		check(err)
		check(releaseagent.ApproveModulePackage(ctx, socket, releaseagent.PackageApproval{Token: preview.Token, Owner: digest}))
	}
	entry := func() shopmodules.Entry {
		entries, err := shopmodules.Load(modules)
		check(err)
		for _, e := range entries {
			if e.ID == shopmodules.Configurator {
				return e
			}
		}
		t.Fatal("missing entry")
		return shopmodules.Entry{}
	}
	operate := func(action string) {
		e := entry()
		check(releaseagent.SubmitModule(ctx, socket, releaseagent.ModuleProposal{ID: e.ID, Digest: e.Digest, Enabled: e.Enabled, Action: action}))
		run(releaseagent.Succeeded, 50*time.Second)
	}
	health := func() {
		t.Helper()
		if !s.units.probes(ctx, &http.Client{Timeout: 3 * time.Second}) {
			t.Fatal("traffic not restored")
		}
		httpClient := &http.Client{Timeout: 5 * time.Second}
		resp, err := httpClient.Get(spec.values["APP_URL"] + "/products")
		check(err)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("catalog status %d", resp.StatusCode)
		}
		check(s.units.checkState(ctx, []string{unit(shopmodules.Stripe), unit(shopmodules.Koala), unit("web")}, "active"))
	}
	upload("3.0.0")
	run(releaseagent.Succeeded, 50*time.Second)
	operate(releaseagent.ModuleEnable)
	a := entry()
	check(releaseagent.UpdateModuleReadiness(ctx, socket, releaseagent.ModuleReadinessChange{ID: a.ID, Digest: a.Digest, Installation: a.InstallationID(), Required: new(false)}))
	check(systemctl(ctx, "stop", []string{unit(a.ID)}))
	health()
	operate(releaseagent.ModuleRestart)
	upload("3.1.0")
	run(releaseagent.Succeeded, 50*time.Second)
	b := entry()
	if b.Version != "3.1.0" {
		t.Fatal("update missing")
	}
	upload("3.2.0")
	run(releaseagent.Failed, 8*time.Second)
	if entry().Digest != b.Digest {
		t.Fatal("rollback missing")
	}
	check(s.units.ready(ctx, active))
	health()
	verify := func(e shopmodules.Entry, label string, cents int64) {
		t.Helper()
		client, err := shopmodules.NewConfiguratorClient(modules, e)
		check(err)
		js, err := client.Asset(ctx, "pilot.js")
		check(err)
		if !strings.Contains(string(js), label) {
			t.Fatal("wrong UI")
		}
		catalog := p.Catalog{HasOptions: true, HasVariants: true, CodeActive: true,
			Tiers:        []p.Tier{{ID: 1, Minimum: 1, Active: true}},
			Combinations: []p.Combination{{Active: true, TypeActive: true, PositionActive: true, Prices: []p.Price{{TierID: 1, UnitCents: 150}}}},
		}
		result, err := client.Evaluate(ctx, p.Request{Operation: "offers", Catalog: catalog, Runs: []p.Run{{Quantity: 2}}})
		check(err)
		if len(result.Offers) != 1 || result.Offers[0].TotalCents != cents {
			t.Fatalf("wrong price for %s", e.Version)
		}
	}
	verify(b, "Preventivo di prova B", 400)
	t.Log("restored", b.Version)
	operate(releaseagent.ModuleDisable)
	operate(releaseagent.ModuleRemove)
	health()
	upload("3.0.0")
	run(releaseagent.Succeeded, 50*time.Second)
	operate(releaseagent.ModuleEnable)
	if entry().InstallationID() == a.InstallationID() {
		t.Fatal("same installation after removal")
	}
	health()
	verify(entry(), "Calcola preventivo", 300)
	for _, version := range []string{"3.0.1", "4.0.0"} {
		if _, err := os.Stat(filepath.Join(dir, "product-configurator-"+version+"-linux-arm64.rpmodule")); os.IsNotExist(err) {
			continue
		}
		upload(version)
		run(releaseagent.Succeeded, 50*time.Second)
		health()
		verify(entry(), "Calcola preventivo", 300)
		if entry().Version != version {
			t.Fatal("wrong package active")
		}
		t.Log("verified", version)
	}
	t.Log(fmt.Sprintf("app SHA256 %s", digest))
}
