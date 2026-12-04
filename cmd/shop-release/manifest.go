package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"app/internal/buildidentity"
	"app/internal/releasefeed"
)

const (
	product       = releasefeed.Product
	releaseFile   = "release.json"
	signatureFile = "release.sig"
	appFile       = "bin/retepromo"
	recoveryFile  = "bin/shop-recovery"
	clientFile    = "public/build/manifest.json"
	ssrMain       = "bootstrap/ssr/app.js"
	ssrManifest   = "bootstrap/ssr/ssr-manifest.json"
	ssrPackage    = "bootstrap/ssr/package.json"
	assetsLimit   = 8 << 20
	fileLimit     = 512 << 20
	totalLimit    = 4 << 30
)

var segmentPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

type fileEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	Format   int                    `json:"format"`
	Product  string                 `json:"product"`
	Version  string                 `json:"version"`
	App      buildidentity.Identity `json:"app"`
	Recovery buildidentity.Identity `json:"recovery"`
	Files    []fileEntry            `json:"files"`
}

type verification struct {
	Version      string                 `json:"version"`
	Build        buildidentity.Identity `json:"build"`
	SHA256       string                 `json:"manifest_sha256"`
	BinarySHA256 string                 `json:"binary_sha256"`
	Files        int                    `json:"files"`
	Path         string                 `json:"staged_at,omitempty"`
}

var required = []string{appFile, recoveryFile, clientFile, ssrMain, ssrManifest, ssrPackage, "public/favicon.ico", "LICENSE.md"}

func parseManifest(raw []byte) (manifest, error) {
	var info manifest
	if err := json.Unmarshal(raw, &info); err != nil || info.Format != 1 || info.Product != product ||
		!releasefeed.ValidVersion(info.Version) || !compatible(info.App, info.Recovery) {
		return manifest{}, errors.New("Manifest della release non valido.")
	}
	paths := make(map[string]bool, len(info.Files))
	casefold := make(map[string]bool, len(info.Files))
	var total int64
	previous := ""
	for _, entry := range info.Files {
		name := strings.ToLower(entry.Path)
		if entry.Path <= previous || casefold[name] || !pathAllowed(entry.Path) || entry.Size <= 0 || entry.Size > fileLimit || !releasefeed.ValidDigest(entry.SHA256) {
			return manifest{}, errors.New("Il manifest contiene un percorso, una dimensione o un checksum non valido.")
		}
		previous = entry.Path
		paths[entry.Path] = true
		casefold[name] = true
		total += entry.Size
		if total > totalLimit {
			return manifest{}, errors.New("Il pacchetto supera il limite del formato.")
		}
	}
	for _, name := range required {
		if !paths[name] {
			return manifest{}, errors.New("Al pacchetto mancano file di esecuzione obbligatori.")
		}
	}
	return info, nil
}

func compatible(app, recovery buildidentity.Identity) bool {
	if app.Package != "app" || recovery.Package != "app/cmd/shop-recovery" || app.Go == "" ||
		(app.OS != "darwin" && app.OS != "linux") || (app.Arch != "amd64" && app.Arch != "arm64") {
		return false
	}
	app.Package = recovery.Package
	return app == recovery
}

func pathAllowed(name string) bool {
	if slices.Contains(required, name) {
		return true
	}
	if len(name) > 180 || !fs.ValidPath(name) || strings.HasSuffix(name, ".map") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if !segmentPattern.MatchString(part) {
			return false
		}
	}
	return strings.HasPrefix(name, "public/build/assets/") ||
		strings.HasPrefix(name, "bootstrap/ssr/assets/") && strings.HasSuffix(name, ".js")
}

func modeFor(name string) int64 {
	if name == appFile || name == recoveryFile {
		return 0o755
	}
	return 0o644
}
