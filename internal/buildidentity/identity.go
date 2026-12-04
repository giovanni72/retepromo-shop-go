package buildidentity

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"runtime/debug"
	"sync"
)

type Identity struct {
	Package  string `json:"package"`
	Go       string `json:"go"`
	OS       string `json:"os"`
	Arch     string `json:"arch"`
	Revision string `json:"revision,omitempty"`
	Dirty    bool   `json:"source_dirty"`
}

func Read(file *os.File) (Identity, error) {
	info, err := buildinfo.Read(file)
	if err != nil {
		return Identity{}, err
	}
	return fromInfo(info), nil
}

func fromInfo(info *debug.BuildInfo) Identity {
	identity := Identity{Package: info.Path, Go: info.GoVersion}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "GOOS":
			identity.OS = setting.Value
		case "GOARCH":
			identity.Arch = setting.Value
		case "vcs.revision":
			identity.Revision = setting.Value
		case "vcs.modified":
			identity.Dirty = setting.Value == "true"
		}
	}
	return identity
}

func Digest(r io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

type Running struct {
	Identity
	SHA256 string `json:"sha256"`
}

var version string

func (build Running) DisplayVersion() string {
	if version != "" {
		return version
	}
	return "dev+" + build.SHA256[:min(len(build.SHA256), 12)]
}

var Current = sync.OnceValues(readCurrent)

func readCurrent() (Running, error) {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return Running{}, errors.New("build information unavailable")
	}
	path, err := os.Executable()
	if err != nil {
		return Running{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return Running{}, err
	}
	defer file.Close()
	digest, err := Digest(file)
	if err != nil {
		return Running{}, err
	}
	return Running{Identity: fromInfo(build), SHA256: digest}, nil
}
