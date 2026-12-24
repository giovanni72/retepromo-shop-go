package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"app/internal/diskatomic"
	"app/internal/shopmodules"
)

func (i firstInstall) moduleTool() string {
	return filepath.Join(filepath.Dir(i.tool), "shop-module")
}

func (i *firstInstall) planModules() error {
	values := i.spec.values
	root := values[shopmodules.RootEnv]
	if root == "" {
		root = filepath.Join(filepath.Dir(i.root), "modules")
	}
	publishers := values[modulePublishersEnv]
	if publishers == "" {
		publishers = filepath.Join(filepath.Dir(i.root), "module-publishers")
	}
	for _, path := range []string{root, publishers} {
		canonical, err := canonicalChild(path)
		if err != nil || canonical != path || !filepath.IsAbs(path) || strings.ContainsAny(path, " \t\r\n$#'\"\\") || overlaps(path, i.media) || overlaps(path, i.root) || overlaps(path, i.supervisorRoot) {
			return fmt.Errorf("percorso moduli non valido o sovrapposto: %s", path)
		}
	}
	if overlaps(root, publishers) {
		return errors.New("separa il registro moduli dai firmatari")
	}
	if err := requireAbsent(root); err != nil {
		return err
	}
	if values[modulePublishersEnv] == "" {
		if err := requireAbsent(publishers); err != nil {
			return err
		}
	} else if _, err := os.Lstat(publishers); !errors.Is(err, os.ErrNotExist) {
		if _, err := moduleSignerFiles(publishers); err != nil {
			return err
		}
	}
	i.services.moduleRoot = root
	for _, def := range shopmodules.Builtins() {
		if len(shopmodules.Socket(root, def.ID)) > 103 {
			return errors.New("percorso troppo lungo per i socket dei moduli")
		}
		if err := i.services.setManagedModule(def.ID + "=retepromo-module-" + def.ID + ".service"); err != nil {
			return err
		}
	}
	return nil
}

func (i *firstInstall) prepareModules() error {
	spec, err := readDeploymentEnv(i.env)
	if err != nil || !bytes.Equal(spec.raw, i.spec.raw) {
		return errors.New("configurazione modificata durante l’installazione")
	}
	publishers := spec.values[modulePublishersEnv]
	if publishers == "" {
		publishers = filepath.Join(filepath.Dir(i.root), "module-publishers")
	}
	if err := os.Mkdir(publishers, 0700); err != nil && (spec.values[modulePublishersEnv] == "" || !errors.Is(err, os.ErrExist)) {
		return err
	}
	if _, err := moduleSignerFiles(publishers); err != nil {
		return err
	}
	if err := os.Mkdir(i.services.moduleRoot, 0700); err != nil {
		return err
	}
	lease, err := shopmodules.Init(i.services.moduleRoot)
	if err != nil {
		return err
	}
	if err := lease.Close(); err != nil {
		return err
	}
	for _, setting := range [][2]string{{shopmodules.RootEnv, i.services.moduleRoot}, {modulePublishersEnv, publishers}, {modulePublisherEditsEnv, "true"}} {
		if spec.values[setting[0]] == "" {
			spec.raw = fmt.Appendf(spec.raw, "\n%s=%s\n", setting[0], setting[1])
		}
	}
	if bytes.Equal(spec.raw, i.spec.raw) {
		return nil
	}
	dir := filepath.Dir(i.env)
	path, err := spec.snapshot(dir)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	updated, err := readDeploymentEnv(path)
	if err != nil || updated.digest != i.spec.digest || updated.values[shopmodules.RootEnv] != i.services.moduleRoot || updated.values[modulePublishersEnv] != publishers {
		return errors.New("configurazione moduli non valida")
	}
	if err := os.Rename(path, i.env); err != nil {
		return err
	}
	i.spec = updated
	return diskatomic.SyncDir(dir)
}

func (i firstInstall) moduleUnit(id string) string {
	args := []string{"--root", i.services.moduleRoot, "--id", id}
	dependencies := ""
	if id == "suppliers" {
		dependencies = "Wants=" + installSupplierQueueUnit + "\n"
	}
	if id == "koala-import" {
		dependencies = "Wants=" + installKoalaQueueUnit + "\n"
	}
	return fmt.Sprintf("[Unit]\nDescription=RetePromo %s\n%s\n[Service]\nType=exec\nExecCondition=%s\nExecStart=%s\nRestart=on-failure\nUMask=0077\n\n[Install]\nWantedBy=default.target\n", id, dependencies,
		unitCommand(append([]string{i.moduleTool(), "check-enabled"}, args...)...),
		unitCommand(i.moduleTool(), "run", "--root", i.services.moduleRoot, "--id", id, "--release-root", i.root))
}
