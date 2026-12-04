package releasefeed

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"

	"app/internal/buildidentity"
)

type Installation struct {
	Version        string
	ManifestSHA256 string
}

func Installed(directory string, key ed25519.PublicKey, running buildidentity.Running) Installation {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return Installation{}
	}
	defer root.Close()
	if len(key) != ed25519.PublicKeySize {
		return Installation{}
	}
	signature := readComponent(root, "release.sig", ed25519.SignatureSize)
	if len(signature) != ed25519.SignatureSize {
		return Installation{}
	}
	raw := readComponent(root, "release.json", 8<<20)
	if !ed25519.Verify(key, raw, signature) {
		return Installation{}
	}
	var installed struct {
		Format  int                    `json:"format"`
		Product string                 `json:"product"`
		Version string                 `json:"version"`
		App     buildidentity.Identity `json:"app"`
		Files   []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if json.Unmarshal(raw, &installed) != nil || installed.Format != 1 || installed.Product != Product ||
		!ValidVersion(installed.Version) || installed.App != running.Identity || !ValidDigest(running.SHA256) {
		return Installation{}
	}
	for _, entry := range installed.Files {
		if entry.Path == "bin/retepromo" && entry.SHA256 == running.SHA256 {
			sum := sha256.Sum256(raw)
			return Installation{Version: installed.Version, ManifestSHA256: hex.EncodeToString(sum[:])}
		}
	}
	return Installation{}
}

func readComponent(root *os.Root, name string, maximum int64) []byte {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maximum {
		return nil
	}
	file, err := root.Open(name)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(data)) > maximum {
		return nil
	}
	return data
}
