package deploymentdb

import (
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func PostgresCommand(ctx context.Context, address *url.URL, input io.Reader, output io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LANG=C"}
	if address != nil {
		passFile, cleanup, err := passwordFile(address)
		if err != nil {
			return err
		}
		defer cleanup()
		cmd.Env = append(cmd.Env, "PGHOST="+address.Hostname(), "PGPORT="+address.Port(),
			"PGDATABASE="+strings.TrimPrefix(address.Path, "/"), "PGUSER="+address.User.Username(), "PGPASSFILE="+passFile)
		envKeys := map[string]string{
			"application_name": "PGAPPNAME", "target_session_attrs": "PGTARGETSESSIONATTRS",
			"sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT", "sslcert": "PGSSLCERT", "sslkey": "PGSSLKEY", "connect_timeout": "PGCONNECT_TIMEOUT",
		}
		for key, value := range address.Query() {
			cmd.Env = append(cmd.Env, envKeys[key]+"="+value[0])
		}
	}
	cmd.Stdin, cmd.Stdout = input, output
	return cmd.Run()
}

func passwordFile(address *url.URL) (string, func(), error) {
	dir, err := os.MkdirTemp("", ".shop-postgres-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "pass")
	password, _ := address.User.Password()
	escape := strings.NewReplacer(`\`, `\\`, `:`, `\:`)
	fields := []string{address.Hostname(), address.Port(), strings.TrimPrefix(address.Path, "/"), address.User.Username(), password}
	for i, field := range fields {
		fields[i] = escape.Replace(field)
	}
	if err := os.WriteFile(path, []byte(strings.Join(fields, ":")+"\n"), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}
