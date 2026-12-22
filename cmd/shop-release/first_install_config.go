package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"go.laravel.com/config"

	"app/internal/buildidentity"
	"app/internal/diskatomic"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
	"app/internal/shops"
)

func (i *firstInstall) inspectLayout() error {
	var err error
	for _, path := range []*string{&i.root, &i.supervisorRoot, &i.env, &i.launcher, &i.keyPath, &i.engineKey} {
		if !filepath.IsAbs(*path) || strings.ContainsAny(*path, "\r\n\x00") {
			return errors.New("servono percorsi assoluti per directory, configurazione, launcher e chiavi")
		}
		*path, err = canonicalChild(*path)
		if err != nil {
			return err
		}
	}
	i.tool, err = os.Executable()
	if err != nil {
		return err
	}
	i.tool, err = filepath.EvalSymlinks(i.tool)
	if err != nil {
		return err
	}
	if err := inspectTrustedTool(i.tool, "app/cmd/shop-release"); err != nil {
		return err
	}
	if err := inspectTrustedTool(i.moduleTool(), "app/cmd/shop-module"); err != nil {
		return fmt.Errorf("installa shop-module accanto a shop-release: %w", err)
	}
	if err := inspectTrustedTool(i.launcher, "app/cmd/shop-supervisor"); err != nil {
		return err
	}
	for _, directory := range []string{i.root, i.supervisorRoot} {
		if err := requireAbsent(directory); err != nil {
			return err
		}
	}
	if overlaps(i.root, i.supervisorRoot) || pathIn(i.root, i.tool) || pathIn(i.supervisorRoot, i.tool) {
		return errors.New("usa directory distinte e conserva gli strumenti di installazione all’esterno")
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	i.unitDir = filepath.Join(configDir, "systemd", "user")
	return nil
}

func installLocalSSR(env *config.Env) (bool, error) {
	if env.Bool("INERTIA_SSR") {
		return true, nil
	}
	if !env.Bool("SHOPS_ENABLED") || !env.Bool("SHOPS_SSR_AUTOSTART", true) || env.String("INERTIA_SSR_URL", localSSR) != localSSR {
		return false, nil
	}
	return shops.UsesSSR(env)
}

func (i *firstInstall) inspectEnv() error {
	var err error
	i.spec, err = readDeploymentEnv(i.env)
	if err != nil {
		return err
	}
	values := i.spec.values
	i.media, err = canonicalChild(values["CATALOG_MEDIA_ROOT"])
	if err != nil {
		return err
	}
	for _, directory := range []string{i.root, i.supervisorRoot} {
		if overlaps(i.media, directory) {
			return errors.New("l’archivio immagini deve essere separato dalle directory di controllo")
		}
	}
	if i.media != values["CATALOG_MEDIA_ROOT"] {
		return errors.New("usa il percorso canonico dell’archivio immagini in CATALOG_MEDIA_ROOT")
	}
	if err := checkEmptyMedia(i.media); err != nil {
		return err
	}
	socket := filepath.Join(i.root, "control.sock")
	if values[releasecontrol.RootEnv] != i.root || values["RELEASE_UPDATE_SOCKET"] != socket ||
		values["RELEASE_PUBLIC_KEY"] != i.keyPath || len(socket) > 107 || values[releasecontrol.LeaseEnv] != "" {
		return errors.New("allinea RELEASE_CONTROL_ROOT, RELEASE_UPDATE_SOCKET e RELEASE_PUBLIC_KEY al nuovo impianto")
	}
	i.channel = values["RELEASE_CHANNEL"]
	if !releasefeed.ValidChannel(i.channel) {
		return errors.New("configura RELEASE_CHANNEL con il canale della distribuzione")
	}
	if _, err := releasefeed.FeedURL(values["RELEASE_FEED_URL"]); err != nil {
		return err
	}
	if values["DB_READ_HOSTS"] != "" {
		return errors.New("la prima installazione richiede PostgreSQL primario senza repliche configurate")
	}

	env := config.NewEnv(values)
	host := env.String("SERVER_HOST", "127.0.0.1")
	port := env.String("SERVER_PORT", "8000")
	ip, err := netip.ParseAddr(host)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || !ip.IsLoopback() || portErr != nil || number == 0 {
		return errors.New("durante la prima installazione il web deve ascoltare su loopback con una porta locale valida")
	}
	i.services = initialServices()
	localRenderer, err := installLocalSSR(env)
	if err != nil {
		return err
	}
	if localRenderer {
		if env.String("INERTIA_SSR_URL", localSSR) != localSSR {
			return errors.New("usa l’indirizzo SSR locale della release")
		}
		i.services.ssr = installSSRUnit
		i.node, err = exec.LookPath("node")
		if err != nil {
			return errors.New("Node è richiesto per abilitare SSR")
		}
		i.node, err = filepath.Abs(i.node)
		if err != nil {
			return err
		}
	}
	if err := env.Err(); err != nil {
		return err
	}
	if err := i.planModules(); err != nil {
		return err
	}
	if err := i.services.configure("http://"+net.JoinHostPort(host, port), values["APP_URL"]); err != nil {
		return err
	}
	return i.services.configureProxy(i.spec, i.root)
}

func canonicalChild(path string) (string, error) {
	path = filepath.Clean(path)
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("verifica la directory superiore di %s: %w", path, err)
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func inspectTrustedTool(path, program string) error {
	file, err := regularFile(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Mode().Perm()&0o022 != 0 || info.Mode().Perm()&0o100 == 0 {
		return errors.New("lo strumento deve essere eseguibile e protetto da scritture di terzi")
	}
	identity, err := buildidentity.Read(file)
	if err != nil || identity.Package != program || identity.OS != runtime.GOOS || identity.Arch != runtime.GOARCH {
		return errors.New("identità o piattaforma dello strumento di installazione inattesa")
	}
	return nil
}

func requireAbsent(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("il percorso esiste già o non è accessibile: %s", path)
	}
	return nil
}

func pathIn(parent, path string) bool {
	relative, err := filepath.Rel(parent, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, "../")
}

func overlaps(a, b string) bool { return pathIn(a, b) || pathIn(b, a) }

func checkEmptyMedia(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return errors.New("serve una directory immagini sicura e vuota")
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 0 {
		return errors.New("l’archivio immagini deve essere nuovo o vuoto")
	}
	return nil
}

func prepareMedia(path string) error {
	if err := os.Mkdir(path, 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return checkEmptyMedia(path)
		}
		return err
	}
	return diskatomic.SyncDir(filepath.Dir(path))
}
