package koalasource

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"app/internal/koalaprotocol"
	"app/support/appsecrets"
)

var table = db.Table("koala_source_settings")
var (
	ErrNotConfigured  = koalaprotocol.ErrNotConfigured
	ErrModuleDisabled = errors.New("Abilita il modulo Importazione Koala per leggere la sorgente.")
	ErrRevision       = errors.New("la configurazione Koala è cambiata")
	ErrPassword       = errors.New("inserisci la password della sorgente Koala")
	ErrKey            = errors.New("chiave privata Koala non disponibile")
)

type Settings struct {
	Revision   int64  `json:"revision"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Database   string `json:"database"`
	Username   string `json:"username"`
	TLSMode    string `json:"tls_mode"`
	LanguageID int64  `json:"language_id"`
	Currency   string `json:"currency"`
}

type PublicSettings struct {
	Settings
	Configured bool `json:"configured"`
}

type storedSettings struct {
	Settings
	PasswordCiphertext string `json:"-"`
}

type Store struct {
	key       *crypt.Encrypter
	ftpKey    *crypt.Encrypter
	connector koalaprotocol.Connector
}

func NewStore(env *config.Env, connector koalaprotocol.Connector) Store {
	return Store{key: appsecrets.FromEnv(env, "koala-credentials:v1"), connector: connector, ftpKey: appsecrets.FromEnv(env, "koala-ftp-credentials:v1")}
}

func (s Store) ModuleEnabled() bool { return s.connector != nil }

func (s Settings) Key() string {
	key := sha256.Sum256([]byte(net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) + ":" + s.Database))
	return "k:" + hex.EncodeToString(key[:31])
}

func (s Store) View(ctx context.Context) (PublicSettings, error) {
	record, err := table.Find[storedSettings](ctx, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicSettings{Settings: Settings{Port: 3306, TLSMode: "verify_identity", LanguageID: 2, Currency: "EUR"}}, nil
	}
	return PublicSettings{Settings: record.Settings, Configured: err == nil}, err
}

func (s Store) Save(ctx context.Context, settings Settings, password string) error {
	prior, err := table.LockForUpdate().Find[storedSettings](ctx, 1)
	existing := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if settings.Revision != prior.Revision {
		return ErrRevision
	}
	if password == "" {
		if !existing || settings.Key() != prior.Key() || settings.Username != prior.Username ||
			(settings.TLSMode == "disabled" && prior.TLSMode != "disabled") {
			return ErrPassword
		}
		password, err = s.decrypt(prior.PasswordCiphertext)
		if err != nil {
			return err
		}
	}
	if s.key == nil {
		return ErrKey
	}
	values := db.Values{"revision": prior.Revision + 1, "host": settings.Host, "port": settings.Port,
		"database": settings.Database, "username": settings.Username, "tls_mode": settings.TLSMode,
		"language_id": settings.LanguageID, "currency": settings.Currency, "password_ciphertext": s.key.EncryptString(password)}
	if existing {
		_, err = table.WhereEq("id", 1).Update(ctx, values)
		return err
	}
	values["id"] = 1
	return table.Insert(ctx, values)
}

func (s Store) Source(ctx context.Context) (Source, error) {
	record, err := table.Find[storedSettings](ctx, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return Source{}, ErrNotConfigured
	}
	if err != nil {
		return Source{}, err
	}
	password, err := s.decrypt(record.PasswordCiphertext)
	if err != nil {
		return Source{}, err
	}
	return Source{Settings: record.Settings, password: password, connector: s.connector}, nil
}

func (s Store) decrypt(ciphertext string) (string, error) {
	if s.key == nil {
		return "", ErrKey
	}
	password, err := s.key.DecryptString(ciphertext)
	if err != nil {
		return "", ErrKey
	}
	return password, nil
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var databaseName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)
var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func (s *Settings) Normalize() {
	s.Host = canonicalHost(s.Host)
	s.Currency = strings.ToUpper(strings.TrimSpace(s.Currency))
}

func canonicalHost(host string) string {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if address, err := netip.ParseAddr(host); err == nil {
		return address.String()
	}
	return host
}

func (s Settings) Check() string {
	switch {
	case !validHost(s.Host):
		return "host"
	case s.Port < 1 || s.Port > 65535:
		return "port"
	case !databaseName.MatchString(s.Database):
		return "database"
	case s.Username == "" || len(s.Username) > 128 || strings.ContainsFunc(s.Username, unicode.IsControl):
		return "username"
	case !supportedTLS(s.TLSMode):
		return "tls_mode"
	case s.LanguageID < 1:
		return "language_id"
	case !currencyCode.MatchString(s.Currency):
		return "currency"
	default:
		return ""
	}
}

func validHost(host string) bool {
	if address, err := netip.ParseAddr(host); err == nil {
		return address.Zone() == "" && (address.IsGlobalUnicast() || address.IsLoopback())
	}
	if len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func supportedTLS(mode string) bool {
	return mode == "verify_identity" || mode == "required" || mode == "disabled"
}
