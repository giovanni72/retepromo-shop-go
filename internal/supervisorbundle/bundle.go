package supervisorbundle

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"

	"app/internal/buildidentity"
	"app/internal/releasefeed"
)

const (
	Protocol       = 1
	Implementation = "app/cmd/shop-release"
	EngineFile     = "shop-release"
	ManifestFile   = "supervisor.json"
	SignatureFile  = "supervisor.sig"
	magic          = "RPSUP001"
	signatureLabel = "retepromo-shop-go/supervisor/v1\x00"
	manifestLimit  = 8 << 10
	engineLimit    = 256 << 20
)

type SelfCheck struct {
	Protocol int `json:"protocol"`
	buildidentity.Running
}

type Manifest struct {
	Format   int                    `json:"format"`
	Protocol int                    `json:"protocol"`
	Version  string                 `json:"version"`
	Engine   buildidentity.Identity `json:"engine"`
	Size     int64                  `json:"size"`
	SHA256   string                 `json:"sha256"`
}

type Verified struct {
	Manifest
	Digest    string `json:"manifest_sha256"`
	Raw       []byte `json:"-"`
	Signature []byte `json:"-"`
}

func Pack(output io.Writer, engine *os.File, version string, private ed25519.PrivateKey) error {
	identity, err := buildidentity.Read(engine)
	if err != nil {
		return errors.New("il binario del supervisore non contiene metadati Go")
	}
	stat, err := engine.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || stat.Size() > engineLimit {
		return errors.New("dimensione o tipo del binario non valido")
	}
	if _, err := engine.Seek(0, io.SeekStart); err != nil {
		return err
	}
	digest, err := buildidentity.Digest(io.LimitReader(engine, stat.Size()+1))
	if err != nil {
		return err
	}
	manifest := Manifest{Format: 1, Protocol: Protocol, Version: version, Engine: identity, Size: stat.Size(), SHA256: digest}
	if !manifest.valid() || len(private) != ed25519.PrivateKeySize {
		return errors.New("versione, firma o piattaforma del supervisore non valida")
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	header := append([]byte(magic), binary.BigEndian.AppendUint32(nil, uint32(len(raw)))...)
	for _, part := range [][]byte{header, raw, ed25519.Sign(private, signable(raw))} {
		if _, err := output.Write(part); err != nil {
			return err
		}
	}
	if _, err := engine.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return copyEngine(engine, output, manifest)
}

func Verify(input io.Reader, public ed25519.PublicKey, output io.Writer) (Verified, error) {
	var header [len(magic) + 4]byte
	if _, err := io.ReadFull(input, header[:]); err != nil || string(header[:len(magic)]) != magic {
		return Verified{}, errors.New("intestazione del pacchetto supervisore non valida")
	}
	size := binary.BigEndian.Uint32(header[len(magic):])
	if size == 0 || size > manifestLimit {
		return Verified{}, errors.New("dimensione del manifest non valida")
	}
	raw, signature := make([]byte, size), make([]byte, ed25519.SignatureSize)
	if _, err := io.ReadFull(input, raw); err != nil {
		return Verified{}, err
	}
	if _, err := io.ReadFull(input, signature); err != nil {
		return Verified{}, err
	}
	info, err := verifyManifest(raw, signature, public)
	if err != nil {
		return Verified{}, err
	}
	if err := copyEngine(input, output, info.Manifest); err != nil {
		return Verified{}, err
	}
	return info, nil
}

func verifyManifest(raw, signature []byte, public ed25519.PublicKey) (Verified, error) {
	if len(public) != ed25519.PublicKeySize || !ed25519.Verify(public, signable(raw), signature) {
		return Verified{}, errors.New("firma del supervisore non valida per la chiave attendibile")
	}
	var manifest Manifest
	if json.Unmarshal(raw, &manifest) != nil || !manifest.valid() {
		return Verified{}, errors.New("manifest del supervisore non valido o incompatibile")
	}
	canonical, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(canonical, raw) {
		return Verified{}, errors.New("codifica del manifest non riconosciuta")
	}
	sum := sha256.Sum256(raw)
	return Verified{Manifest: manifest, Raw: raw, Signature: signature, Digest: hex.EncodeToString(sum[:])}, nil
}

func (manifest Manifest) valid() bool {
	return manifest.Format == 1 && manifest.Protocol == Protocol && releasefeed.ValidVersion(manifest.Version) &&
		manifest.Engine.Package == Implementation && manifest.Engine.Go != "" && manifest.Engine.OS == "linux" &&
		(manifest.Engine.Arch == "amd64" || manifest.Engine.Arch == "arm64") && manifest.Size > 0 && manifest.Size <= engineLimit &&
		releasefeed.ValidDigest(manifest.SHA256)
}

func signable(raw []byte) []byte { return append([]byte(signatureLabel), raw...) }

func copyEngine(source io.Reader, output io.Writer, manifest Manifest) error {
	hash := sha256.New()
	if _, err := io.CopyN(io.MultiWriter(output, hash), source, manifest.Size); err != nil {
		return err
	}
	var trailer [1]byte
	if _, err := io.ReadFull(source, trailer[:]); err != io.EOF {
		return errors.New("dati oltre il binario firmato")
	}
	if hex.EncodeToString(hash.Sum(nil)) != manifest.SHA256 {
		return errors.New("impronta del binario diversa dal manifest firmato")
	}
	return nil
}
