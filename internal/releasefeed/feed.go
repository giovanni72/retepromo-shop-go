package releasefeed

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

const (
	Product         = "retepromo-shop-go"
	Stable          = "stable"
	Preview         = "preview"
	MaxDocument     = 64 << 10
	MaxArtifact     = 4 << 30
	maxSequence     = 1<<53 - 1
	signatureDomain = "retepromo-shop-go/distribution/v1\x00"
)

var (
	ErrSignature = errors.New("firma della distribuzione non valida")
	ErrFormat    = errors.New("formato della distribuzione non valido")
	ErrReplay    = errors.New("sequenza precedente o riutilizzata con contenuto diverso")
	assetName    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,159}\.tar\.gz$`)
	revisionID   = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)
)

type Artifact struct {
	Platform       string `json:"platform"`
	Asset          string `json:"asset"`
	Size           int64  `json:"size"`
	SHA256         string `json:"sha256"`
	ManifestSHA256 string `json:"manifest_sha256"`
	BinarySHA256   string `json:"binary_sha256"`
}

type Distribution struct {
	Format    int        `json:"format"`
	Product   string     `json:"product"`
	Channel   string     `json:"channel"`
	Sequence  int64      `json:"sequence"`
	Version   string     `json:"version"`
	Revision  string     `json:"revision,omitempty"`
	Dirty     bool       `json:"source_dirty"`
	Artifacts []Artifact `json:"artifacts"`
}

type envelope struct {
	Payload   json.RawMessage `json:"distribution"`
	Signature []byte          `json:"signature"`
}

type Verified struct {
	Distribution
	Digest string `json:"sha256"`
}

func Sign(distribution Distribution, private ed25519.PrivateKey) ([]byte, error) {
	if len(private) != ed25519.PrivateKeySize {
		return nil, ErrSignature
	}
	if err := distribution.validate(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(distribution)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope{Payload: payload, Signature: ed25519.Sign(private, signedBytes(payload))})
}

func Verify(raw []byte, channel string, public ed25519.PublicKey) (Verified, error) {
	var file envelope
	if len(raw) > MaxDocument || json.Unmarshal(raw, &file) != nil {
		return Verified{}, ErrFormat
	}
	if len(public) != ed25519.PublicKeySize || !ed25519.Verify(public, signedBytes(file.Payload), file.Signature) {
		return Verified{}, ErrSignature
	}
	var distribution Distribution
	if json.Unmarshal(file.Payload, &distribution) != nil || distribution.Channel != channel {
		return Verified{}, ErrFormat
	}
	canonical, err := json.Marshal(distribution)
	if err != nil || !bytes.Equal(canonical, file.Payload) {
		return Verified{}, ErrFormat
	}
	if err := distribution.validate(); err != nil {
		return Verified{}, err
	}
	sum := sha256.Sum256(file.Payload)
	return Verified{Distribution: distribution, Digest: hex.EncodeToString(sum[:])}, nil
}

func (d Distribution) Find(platform string) (Artifact, bool) {
	for _, artifact := range d.Artifacts {
		if artifact.Platform == platform {
			return artifact, true
		}
	}
	return Artifact{}, false
}

func (d Verified) Advance(sequence int64, digest string) error {
	if d.Sequence < sequence || (d.Sequence == sequence && d.Digest != digest) {
		return ErrReplay
	}
	return nil
}

func (d Distribution) validate() error {
	if d.Format != 1 || d.Product != Product || !ValidChannel(d.Channel) || d.Sequence < 1 || d.Sequence > maxSequence ||
		!ValidVersion(d.Version) || len(d.Artifacts) < 1 || len(d.Artifacts) > 4 {
		return ErrFormat
	}
	if (d.Revision != "" && !revisionID.MatchString(d.Revision)) || (d.Channel == Stable &&
		(d.Dirty || d.Revision == "" || strings.ContainsAny(d.Version, "-+"))) {
		return ErrFormat
	}
	var previous string
	assets := make(map[string]bool, len(d.Artifacts))
	for _, artifact := range d.Artifacts {
		if artifact.Platform <= previous || !validPlatform(artifact.Platform) || !assetName.MatchString(artifact.Asset) ||
			strings.Contains(artifact.Asset, "..") || assets[strings.ToLower(artifact.Asset)] || artifact.Size < 1 || artifact.Size > MaxArtifact ||
			!ValidDigest(artifact.SHA256) || !ValidDigest(artifact.ManifestSHA256) || !ValidDigest(artifact.BinarySHA256) {
			return ErrFormat
		}
		previous = artifact.Platform
		assets[strings.ToLower(artifact.Asset)] = true
	}
	return nil
}

func ValidChannel(channel string) bool { return channel == Stable || channel == Preview }

func ValidDigest(raw string) bool {
	_, err := hex.DecodeString(raw)
	return len(raw) == sha256.Size*2 && err == nil && raw == strings.ToLower(raw)
}

func validPlatform(platform string) bool {
	os, arch, _ := strings.Cut(platform, "/")
	return (os == "darwin" || os == "linux") && (arch == "amd64" || arch == "arm64")
}

func signedBytes(payload []byte) []byte { return append([]byte(signatureDomain), payload...) }
