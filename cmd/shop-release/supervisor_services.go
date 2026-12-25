package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"app/internal/buildidentity"
	"app/internal/releasecontrol"
	"app/internal/releaseproxy"
	"app/internal/shopmodules"
)

var unitPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@:-]*\.service$`)

type managedServices struct {
	web, ssr       string
	writers        []string
	modules        []string
	managedModules map[string]string
	moduleRoot     string
	probe          *url.URL
	host           string
	proxy          *releaseproxy.Config
}

func (s *managedServices) configureProxy(spec deploymentEnv, root string) error {
	proxy, err := loadProxy(spec, root)
	if err != nil {
		return err
	}
	if !proxy.MatchesUpstream(s.probe) {
		return errors.New("il reverse proxy non punta al servizio web locale")
	}
	s.proxy = proxy
	return nil
}

func (s *managedServices) setManagedModule(value string) error {
	id, unit, ok := strings.Cut(value, "=")
	if !ok || shopmodules.Capability(id) == "" || !unitPattern.MatchString(unit) || s.managedModules[id] != "" {
		return errors.New("usa un identificatore noto e un’unità systemd, ad esempio koala-import=retepromo-koala.service")
	}
	if s.managedModules == nil {
		s.managedModules = make(map[string]string)
	}
	s.managedModules[id] = unit
	return nil
}

func (s *managedServices) configureModuleRoot(spec deploymentEnv) error {
	root := spec.values[shopmodules.RootEnv]
	if root == "" && len(s.managedModules) == 0 {
		return nil
	}
	lease, err := shopmodules.Lock(root, false, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	s.moduleRoot = root
	return nil
}

func (s *managedServices) configure(probe, origin string) error {
	if s.web == "" {
		return errors.New("indica il servizio web da supervisionare")
	}
	seen := make(map[string]bool)
	for _, unit := range s.all() {
		if !unitPattern.MatchString(unit) || seen[unit] {
			return errors.New("servizi systemd non validi o duplicati")
		}
		seen[unit] = true
	}
	address, err := url.Parse(probe)
	if err != nil {
		return errors.New("serve un’origine HTTP di verifica su loopback")
	}
	ip, ipErr := netip.ParseAddr(address.Hostname())
	if ipErr != nil || !ip.IsLoopback() || address.Scheme != "http" || address.User != nil || address.RawQuery != "" ||
		address.ForceQuery || address.Fragment != "" || (address.Path != "" && address.Path != "/") {
		return errors.New("serve un’origine HTTP di verifica su loopback")
	}
	s.probe, s.host = address, probeHost(origin)
	if s.host == "" {
		return errors.New("serve un APP_URL valido nella configurazione del negozio")
	}
	return nil
}

func probeHost(origin string) string {
	address, err := url.Parse(origin)
	if err != nil || address.Hostname() == "" || address.User != nil || (address.Scheme != "http" && address.Scheme != "https") {
		return ""
	}
	return address.Host
}

func (s managedServices) all() []string {
	units := []string{s.web}
	units = append(units, s.writers...)
	units = append(units, s.modules...)
	for _, id := range slices.Sorted(maps.Keys(s.managedModules)) {
		units = append(units, s.managedModules[id])
	}
	if s.ssr != "" {
		units = append(units, s.ssr)
	}
	return units
}

func (s managedServices) stop(ctx context.Context) error {
	units := s.all()
	if err := systemctl(ctx, "stop", units); err != nil {
		return err
	}
	var failed []string
	for _, unit := range units {
		if state, err := unitProperty(ctx, unit, "ActiveState"); err == nil && state == "failed" {
			failed = append(failed, unit)
		}
	}
	if len(failed) != 0 {
		if err := systemctl(ctx, "reset-failed", failed); err != nil {
			return err
		}
	}
	return s.checkState(ctx, units, "inactive")
}

type moduleStartupPlan struct {
	required []string
	optional []string
	inactive []string
	checks   []shopmodules.Entry
}

func (s managedServices) start(ctx context.Context, active releasecontrol.Release) error {
	return s.startServices(ctx, active, true, "")
}

func (s managedServices) startServices(ctx context.Context, active releasecontrol.Release, strict bool, target string) error {
	plan, err := s.planModules(strict, target)
	if err != nil {
		return err
	}
	if len(plan.required) != 0 {
		if err := systemctl(ctx, "start", plan.required); err != nil {
			return err
		}
	}
	if len(plan.optional) != 0 {
		if err := systemctl(ctx, "start", append([]string{"--no-block"}, plan.optional...)); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	if s.ssr != "" {
		if err := systemctl(ctx, "start", []string{s.ssr}); err != nil {
			return err
		}
	}
	if err := systemctl(ctx, "start", []string{s.web}); err != nil {
		return err
	}
	if err := s.readyWithModules(ctx, active, plan.checks); err != nil {
		return err
	}
	if err := s.proxy.Verify(ctx, active.BinarySHA256); err != nil {
		return err
	}
	if len(s.writers) != 0 {
		if err := systemctl(ctx, "start", s.writers); err != nil {
			return err
		}
	}
	activeUnits := append([]string{s.web}, s.writers...)
	activeUnits = append(activeUnits, plan.required...)
	if s.ssr != "" {
		activeUnits = append(activeUnits, s.ssr)
	}
	if err := s.checkState(ctx, activeUnits, "active"); err != nil {
		return err
	}
	return s.checkState(ctx, plan.inactive, "inactive")
}

func (s managedServices) planModules(strict bool, target string) (moduleStartupPlan, error) {
	plan := moduleStartupPlan{required: slices.Clone(s.modules)}
	if s.moduleRoot == "" {
		return plan, nil
	}
	entries, err := shopmodules.Load(s.moduleRoot)
	if err != nil {
		return moduleStartupPlan{}, err
	}
	var policy shopmodules.Readiness
	if !strict {
		policy, _ = shopmodules.LoadReadiness(s.moduleRoot)
	}
	enabled := make(map[string]bool)
	for _, entry := range entries {
		if !entry.Enabled {
			continue
		}
		required := entry.ID == target || policy.Required(entry)
		enabled[entry.ID] = required
		if required {
			plan.checks = append(plan.checks, entry)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.managedModules)) {
		unit := s.managedModules[id]
		required, active := enabled[id]
		switch {
		case !active:
			plan.inactive = append(plan.inactive, unit)
		case required:
			plan.required = append(plan.required, unit)
		default:
			plan.optional = append(plan.optional, unit)
		}
	}
	return plan, nil
}

func systemctl(ctx context.Context, action string, units []string) error {
	command := exec.CommandContext(ctx, "systemctl", append([]string{"--user", action}, units...)...)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", action, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (s managedServices) checkState(ctx context.Context, units []string, expected string) error {
	for _, unit := range units {
		state, err := unitProperty(ctx, unit, "ActiveState")
		if err != nil || state != expected {
			return fmt.Errorf("il servizio %s non risulta %s", unit, expected)
		}
	}
	return nil
}

func unitProperty(ctx context.Context, unit, property string) (string, error) {
	raw, err := exec.CommandContext(ctx, "systemctl", "--user", "show", "--property="+property, "--value", unit).Output()
	return strings.TrimSpace(string(raw)), err
}

func (s managedServices) ready(ctx context.Context, active releasecontrol.Release) error {
	plan, err := s.planModules(true, "")
	if err != nil {
		return err
	}
	return s.readyWithModules(ctx, active, plan.checks)
}

func (s managedServices) readyWithModules(ctx context.Context, active releasecontrol.Release, entries []shopmodules.Entry) error {
	probes, err := s.moduleProbes(entries)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Timeout: 3 * time.Second, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	lastPID := 0
	for ctx.Err() == nil {
		pid := processID(ctx, s.web)
		if pid != 0 && pid != lastPID {
			sum, err := runningDigest(pid)
			if err != nil || sum != active.BinarySHA256 {
				return errors.New("il processo web attivo non corrisponde al binario della release")
			}
			lastPID = pid
		}
		if pid != 0 && s.probes(ctx, client) && checkModuleProbes(ctx, probes) && processID(ctx, s.web) == pid {
			return nil
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	return errors.New("il negozio o i moduli non hanno superato le sonde locali di salute")
}

func (s managedServices) moduleProbes(entries []shopmodules.Entry) ([]func(context.Context) error, error) {
	probes := make([]func(context.Context) error, 0, len(entries))
	for _, entry := range entries {
		if _, err := shopmodules.VerifyEntry(s.moduleRoot, entry); err != nil {
			return nil, fmt.Errorf("verifica del modulo %s: %w", entry.ID, err)
		}
		switch shopmodules.Capability(entry.ID) {
		case shopmodules.PaymentGateway:
			client, err := shopmodules.NewPaymentClient(s.moduleRoot, entry)
			if err != nil {
				return nil, err
			}
			probes = append(probes, client.Ready)
		case shopmodules.ProductExtension:
			client, err := shopmodules.NewConfiguratorClient(s.moduleRoot, entry)
			if err != nil {
				return nil, err
			}
			probes = append(probes, client.ProbeDeployment)
		case shopmodules.Inference:
			client, err := shopmodules.NewAIClient(s.moduleRoot, entry)
			if err != nil {
				return nil, err
			}
			probes = append(probes, client.Ready)
		case shopmodules.CatalogImport:
			client, err := shopmodules.NewCentralClient(s.moduleRoot, entry)
			if err != nil {
				return nil, err
			}
			probes = append(probes, client.Ready)
		case shopmodules.CatalogSource:
			if entry.ID == shopmodules.Suppliers {
				client, err := shopmodules.NewSupplierClient(s.moduleRoot, entry)
				if err != nil {
					return nil, err
				}
				probes = append(probes, client.Ready)
				continue
			}
			client, err := shopmodules.NewKoalaClient(s.moduleRoot, entry)
			if err != nil {
				return nil, err
			}
			probes = append(probes, client.Ready)
		}
	}
	return probes, nil
}

func checkModuleProbes(ctx context.Context, probes []func(context.Context) error) bool {
	for _, probe := range probes {
		if err := probe(ctx); err != nil {
			return false
		}
	}
	return true
}

func processID(ctx context.Context, unit string) int {
	property, err := unitProperty(ctx, unit, "MainPID")
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(property)
	if err != nil || pid < 1 {
		return 0
	}
	return pid
}

func runningDigest(pid int) (string, error) {
	file, err := os.Open(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return "", err
	}
	defer file.Close()
	return buildidentity.Digest(file)
}

func (s managedServices) probes(ctx context.Context, client *http.Client) bool {
	for _, probe := range []struct{ route, expected string }{{"/health/live", "alive\n"}, {"/health/ready", "ready\n"}} {
		address := s.probe.ResolveReference(&url.URL{Path: probe.route})
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
		if err != nil {
			return false
		}
		request.Host = s.host
		response, err := client.Do(request)
		if err != nil {
			return false
		}
		raw, err := io.ReadAll(io.LimitReader(response.Body, 64))
		response.Body.Close()
		if response.StatusCode != http.StatusOK || err != nil || string(raw) != probe.expected {
			return false
		}
	}
	return true
}
