package koalasource

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net"
	"strconv"
	"strings"
	"unicode"

	"go.laravel.com/db"

	"app/internal/koalaprotocol"
)

var ftpTable = db.Table("koala_ftp_settings")

type FTPSettings struct {
	Revision       int64  `json:"revision"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Username       string `json:"username"`
	RootDirectory  string `json:"root_directory"`
	TLSMode        string `json:"tls_mode"`
	Passive        bool   `json:"passive"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type PublicFTPSettings struct {
	FTPSettings
	Configured bool `json:"configured"`
}

type storedFTPSettings struct {
	FTPSettings
	PasswordCiphertext string `json:"-"`
}

type FTP struct {
	FTPSettings
	password  string
	connector koalaprotocol.Connector
}

func (s FTPSettings) Key() string {
	var sum = sha256.Sum256([]byte(net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) + "\n" + s.RootDirectory + "\n" + s.TLSMode))
	return hex.EncodeToString(sum[:])
}

func (s *FTPSettings) Normalize() {
	s.Host = canonicalHost(s.Host)
	s.RootDirectory = "/" + strings.Trim(strings.TrimSpace(s.RootDirectory), "/")
}

func (s FTPSettings) Check() string {
	switch {
	case !validHost(s.Host):
		return "host"
	case s.Port < 1 || s.Port > 65535:
		return "port"
	case s.Username == "" || len(s.Username) > 128 || strings.ContainsRune(s.Username, ':') || strings.ContainsFunc(s.Username, unicode.IsControl):
		return "username"
	case len(s.RootDirectory) > 512 || (s.RootDirectory != "/" && !koalaprotocol.ValidPath(strings.TrimPrefix(s.RootDirectory, "/"))):
		return "root_directory"
	case s.TLSMode != "required" && s.TLSMode != "implicit" && s.TLSMode != "disabled":
		return "tls_mode"
	case s.TimeoutSeconds < 1 || s.TimeoutSeconds > 60:
		return "timeout_seconds"
	default:
		return ""
	}
}

func (s Store) ViewFTP(ctx context.Context) (PublicFTPSettings, error) {
	record, err := ftpTable.Find[storedFTPSettings](ctx, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicFTPSettings{FTPSettings: FTPSettings{Port: 21, TLSMode: "required", RootDirectory: "/", Passive: true, TimeoutSeconds: 30}}, nil
	}
	return PublicFTPSettings{FTPSettings: record.FTPSettings, Configured: err == nil}, err
}

func (s Store) SaveFTP(ctx context.Context, settings FTPSettings, password string) error {
	prior, err := ftpTable.LockForUpdate().Find[storedFTPSettings](ctx, 1)
	existing := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if settings.Revision != prior.Revision {
		return ErrRevision
	}
	if s.ftpKey == nil {
		return ErrKey
	}
	ciphertext := prior.PasswordCiphertext
	if password != "" {
		ciphertext = s.ftpKey.EncryptString(password)
	} else if !existing || settings.Key() != prior.Key() || settings.Username != prior.Username {
		return ErrPassword
	}
	values := db.Values{"revision": prior.Revision + 1, "host": settings.Host, "port": settings.Port, "username": settings.Username,
		"tls_mode": settings.TLSMode, "root_directory": settings.RootDirectory, "passive": settings.Passive,
		"timeout_seconds": settings.TimeoutSeconds, "password_ciphertext": ciphertext}
	if existing {
		_, err = ftpTable.WhereEq("id", 1).Update(ctx, values)
		return err
	}
	values["id"] = 1
	return ftpTable.Insert(ctx, values)
}

func (s Store) FTP(ctx context.Context) (FTP, error) {
	record, err := ftpTable.Find[storedFTPSettings](ctx, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return FTP{}, ErrNotConfigured
	}
	if err != nil {
		return FTP{}, err
	}
	if s.ftpKey == nil {
		return FTP{}, ErrKey
	}
	password, err := s.ftpKey.DecryptString(record.PasswordCiphertext)
	if err != nil {
		return FTP{}, ErrKey
	}
	return FTP{FTPSettings: record.FTPSettings, password: password, connector: s.connector}, nil
}
