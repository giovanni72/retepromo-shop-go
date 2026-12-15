package releaseproxy

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"app/internal/releaseagent"
)

const ConfigEnv = "RELEASE_PROXY_CONFIG"
const readyName = "public.ready"

var hostnamePattern = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9.-]*[a-zA-Z0-9])?$`)
var pathPattern = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)

type Settings struct {
	GateDirectory string `json:"gate_directory"`
	TLSAddress    string `json:"tls_address"`
	Upstream      string `json:"upstream"`
	TokenFile     string `json:"token_file"`
	CAFile        string `json:"ca_file,omitempty"`
}

type Config struct {
	Network   bool
	settings  Settings
	origin    *url.URL
	upstream  *url.URL
	token     string
	roots     *x509.CertPool
	namespace string
	digest    [32]byte
}

func Load(path, appRoot, origin string) (*Config, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := readFile(path, 4096, true)
	if err != nil {
		return nil, err
	}
	var settings Settings
	if err := releaseagent.Decode(bytes.NewReader(raw), &settings); err != nil {
		return nil, errors.New("configurazione privata del reverse proxy non valida")
	}
	app, err := parseOrigin(origin, "https")
	if err != nil || !hostnamePattern.MatchString(app.Hostname()) || net.ParseIP(app.Hostname()) != nil {
		return nil, errors.New("per il reverse proxy APP_URL deve indicare un nome DNS HTTPS")
	}
	upstream, err := parseOrigin(settings.Upstream, "http")
	if err != nil || !loopback(upstream.Hostname()) {
		return nil, errors.New("l’origine HTTP del negozio deve essere su loopback")
	}
	host, port, err := net.SplitHostPort(settings.TLSAddress)
	if err != nil || !loopback(host) || !validPort(port) {
		return nil, errors.New("la sonda HTTPS deve avere indirizzo e porta su loopback")
	}

	settings.GateDirectory = filepath.Clean(settings.GateDirectory)
	dir := settings.GateDirectory
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || !pathPattern.MatchString(dir) || real != dir || overlaps(dir, appRoot) {
		return nil, errors.New("serve una directory del gate distinta e senza collegamenti simbolici")
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o755 {
		return nil, errors.New("usa una directory del gate con permessi 0755, scrivibile solo dall’utente di deploy")
	}
	if inside(dir, path) || inside(dir, settings.TokenFile) || (settings.CAFile != "" && inside(dir, settings.CAFile)) {
		return nil, errors.New("conserva configurazione, token e CA fuori dalla directory del gate")
	}
	tokenFile, err := readFile(settings.TokenFile, 128, true)
	if err != nil {
		return nil, err
	}
	token := strings.TrimSpace(string(tokenFile))
	if !validHex(token, 64) {
		return nil, errors.New("il token del reverse proxy deve contenere 64 caratteri esadecimali minuscoli")
	}
	cfg := &Config{settings: settings, origin: app, upstream: upstream, token: token}
	var ca []byte
	if settings.CAFile != "" {
		ca, err = readFile(settings.CAFile, 1<<20, false)
		if err != nil {
			return nil, err
		}
		cfg.roots = x509.NewCertPool()
		if !cfg.roots.AppendCertsFromPEM(ca) {
			return nil, errors.New("certificato CA per la sonda HTTPS non valido")
		}
	}
	sum := sha256.Sum256([]byte(app.Host + "\x00" + dir))
	cfg.namespace = "retepromo_" + hex.EncodeToString(sum[:6])
	cfg.digest = sha256.Sum256(bytes.Join([][]byte{raw, tokenFile, ca, []byte(app.String())}, []byte{0}))
	return cfg, nil
}

func (c *Config) Matches(other *Config) bool {
	if c == nil || other == nil {
		return c == other
	}
	return c.Network == other.Network && c.digest == other.digest
}

func (c *Config) MatchesUpstream(probe *url.URL) bool {
	return c == nil || c.upstream.Host == probe.Host
}

func (c *Config) Marker() string { return filepath.Join(c.settings.GateDirectory, readyName) }

func parseOrigin(value, scheme string) (*url.URL, error) {
	address, err := url.Parse(value)
	if err != nil || address.Scheme != scheme || address.Hostname() == "" || address.User != nil ||
		(address.Path != "" && address.Path != "/") || address.RawPath != "" || address.RawQuery != "" ||
		address.ForceQuery || address.Fragment != "" || (address.Port() != "" && !validPort(address.Port())) {
		return nil, errors.New("origine non valida")
	}
	return &url.URL{Scheme: scheme, Host: address.Host}, nil
}

func loopback(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback() && ip.Zone() == ""
}

func validPort(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0
}

func inside(parent, child string) bool {
	path, err := filepath.Rel(parent, child)
	return err == nil && path != ".." && !strings.HasPrefix(path, "../")
}

func overlaps(a, b string) bool {
	return inside(a, b) || inside(b, a)
}

func readFile(path string, limit int64, private bool) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("serve un percorso assoluto per la configurazione del reverse proxy")
	}
	info, err := os.Lstat(path)
	forbidden := os.FileMode(0o022)
	if private {
		forbidden = 0o077
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&forbidden != 0 {
		return nil, fmt.Errorf("file del reverse proxy non regolare o con permessi inattesi: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("file del reverse proxy illeggibile o troppo grande")
	}
	return raw, nil
}

func validHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for i := range len(value) {
		b := value[i]
		if !(b >= '0' && b <= '9' || b >= 'a' && b <= 'f') {
			return false
		}
	}
	return true
}
