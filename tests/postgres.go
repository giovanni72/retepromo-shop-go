package tests

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// RunPostgres keeps ordinary test binaries away from the developer's .env.
// Integration scripts can supply their own isolated cluster explicitly.
func RunPostgres(m *testing.M) int {
	if os.Getenv("DATABASE_URL") != "" {
		return m.Run()
	}
	password := rand.Text()
	cmd := exec.Command("docker", "run", "--rm", "-d", "-e", "POSTGRES_PASSWORD", "-e", "POSTGRES_DB=retepromo_test", "-p", "127.0.0.1::5432", "postgres:17-alpine")
	cmd.Env = append(os.Environ(), "POSTGRES_PASSWORD="+password)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "PostgreSQL di test non disponibile, avvia Docker o esporta DATABASE_URL di test:", err)
		return 1
	}
	id := strings.TrimSpace(string(out))
	defer func() {
		if err := exec.Command("docker", "stop", "-t", "2", id).Run(); err != nil {
			fmt.Fprintln(os.Stderr, "Controllare il container PostgreSQL temporaneo", id)
		}
	}()
	port, err := exec.Command("docker", "port", id, "5432/tcp").Output()
	addr := strings.TrimSpace(string(port))
	host, _, parseErr := net.SplitHostPort(addr)
	if err != nil || parseErr != nil || host != "127.0.0.1" {
		fmt.Fprintln(os.Stderr, "Porta PostgreSQL temporanea non valida")
		return 1
	}
	for range 60 {
		if exec.Command("docker", "exec", id, "pg_isready", "-U", "postgres", "-h", "127.0.0.1").Run() == nil {
			var key [32]byte
			rand.Read(key[:])
			for name, value := range map[string]string{
				"APP_KEY":      "base64:" + base64.StdEncoding.EncodeToString(key[:]),
				"DATABASE_URL": "postgres://postgres:" + password + "@" + addr + "/retepromo_test?sslmode=disable",
				"DB_WRITE_URL": "", "DB_READ_URL": "", "DB_READ_HOSTS": "",
			} {
				if err := os.Setenv(name, value); err != nil {
					return 1
				}
			}
			return m.Run()
		}
		time.Sleep(500 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "Timeout PostgreSQL temporaneo")
	return 1
}
