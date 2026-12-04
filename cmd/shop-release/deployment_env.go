package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/joho/godotenv"

	"app/internal/releasecontrol"
)

type deploymentEnv struct {
	values map[string]string
	raw    []byte
	digest string
}

func readDeploymentEnv(name string) (deploymentEnv, error) {
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return deploymentEnv{}, errors.New("serve un file .env privato e regolare")
	}
	file, err := os.Open(name)
	if err != nil {
		return deploymentEnv{}, errors.New("impossibile aprire la configurazione dei servizi")
	}
	defer file.Close()
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(raw) > limit {
		return deploymentEnv{}, errors.New("impossibile leggere la configurazione dei servizi")
	}
	values, err := godotenv.Parse(bytes.NewReader(raw))
	if err != nil || values["APP_KEY"] == "" || !filepath.IsAbs(values["CATALOG_MEDIA_ROOT"]) ||
		(values["DATABASE_URL"] == "" && values["DB_WRITE_URL"] == "") {
		return deploymentEnv{}, errors.New("configura chiave, PostgreSQL e percorso assoluto dell’archivio immagini nel file del servizio")
	}
	return deploymentEnv{values: values, raw: raw,
		digest: releasecontrol.ConfigDigest(func(key string) string { return values[key] })}, nil
}

func (spec deploymentEnv) snapshot(directory string) (string, error) {
	file, err := os.CreateTemp(directory, ".deployment-env-")
	if err != nil {
		return "", err
	}
	_, err = file.Write(spec.raw)
	if err = errors.Join(err, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}

func (request activation) run(ctx context.Context, release releasecontrol.Release, spec deploymentEnv, output io.Writer, program string, args ...string) error {
	directory := releasecontrol.Directory(request.root, release)
	command := exec.CommandContext(ctx, filepath.Join(directory, program), args...)
	command.Dir = directory
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	for key, value := range spec.values {
		if key != releasecontrol.RootEnv && key != releasecontrol.LeaseEnv {
			command.Env = append(command.Env, key+"="+value)
		}
	}
	command.Env = append(command.Env, releasecontrol.RootEnv+"="+request.root, releasecontrol.LeaseEnv+"=3")
	command.ExtraFiles = []*os.File{request.lease}
	command.Stdout, command.Stderr = output, output
	return command.Run()
}
