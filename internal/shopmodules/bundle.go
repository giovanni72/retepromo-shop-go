package shopmodules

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
	"regexp"
	"slices"

	"app/internal/buildidentity"
	"app/internal/releasefeed"
)

const (
	Protocol       = 1
	PayPal         = "payment-paypal"
	Stripe         = "stripe"
	Suppliers      = "suppliers"
	Koala          = "koala-import"
	PaymentGateway = "payment-gateway"
	CatalogSource  = "catalog-source"
	Executable     = "module"
	ManifestFile   = "module.json"

	magic           = "RPMOD001"
	signedMagic     = "RPMOD002"
	signingDomain   = "retepromo-module-v2\x00"
	manifestLimit   = 8192
	binaryLimit     = 128 << 20
	MaxPackageBytes = int64(len(signedMagic) + 4 + manifestLimit + ed25519.SignatureSize + binaryLimit)
)

type Descriptor struct {
	ID         string `json:"id"`
	Version    string `json:"version"`
	Protocol   int    `json:"protocol"`
	Capability string `json:"capability"`
}

type Manifest struct {
	Descriptor
	OS     string `json:"os"`
	Arch   string `json:"arch"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Verified struct {
	Manifest
	Digest string `json:"manifest_sha256"`
	Raw    []byte `json:"-"`
	Signer string `json:"signer_sha256,omitempty"`
}

var paymentModuleID = regexp.MustCompile(`^payment-[a-z0-9]+(-[a-z0-9]+)*$`)

type Definition struct {
	ID, Label, Capability string
	Shared                bool
}

var definitions = [...]Definition{
	{Stripe, "Stripe", PaymentGateway, false},
	{Koala, "Importazione Koala", CatalogSource, false},
	{Configurator, "Configuratore prodotti", ProductExtension, true},
	{CentralCatalog, "Catalogo centrale", CatalogImport, true},
	{PayPal, "PayPal", PaymentGateway, false},
	{Suppliers, "Fornitori", CatalogSource, false},
	{Assistant, "Assistente AI", Inference, true},
}

func Builtins() []Definition { return slices.Clone(definitions[:]) }

// ShopModules excludes catalogue sources operated only by the central service.
func ShopModules() []Definition {
	return slices.DeleteFunc(Builtins(), func(d Definition) bool { return d.Capability == CatalogSource })
}

func ShopLabels() map[string]string {
	labels := map[string]string{}
	for _, d := range ShopModules() {
		labels[d.ID] = d.Label
	}
	return labels
}

func definition(id string) Definition {
	for _, d := range definitions {
		if d.ID == id {
			return d
		}
	}
	return Definition{}
}

func Labels() map[string]string {
	labels := make(map[string]string, len(definitions))
	for _, d := range definitions {
		labels[d.ID] = d.Label
	}
	return labels
}

func Shared(id string) bool { return definition(id).Shared }

func ValidSelection(add, remove []string) bool {
	// Allow removal of legacy assignments.
	if slices.Contains(add, Koala) || slices.Contains(add, Suppliers) || len(add)+len(remove) > len(definitions) {
		return false
	}
	seen := map[string]bool{}
	for _, ids := range [][]string{add, remove} {
		for _, id := range ids {
			if definition(id).ID == "" || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return true
}

func Capability(id string) string {
	if d := definition(id); d.ID != "" {
		return d.Capability
	}
	if len(id) <= 40 && paymentModuleID.MatchString(id) {
		return PaymentGateway
	}
	return ""
}

func Pack(dst io.Writer, executable *os.File, id, version string) (Verified, error) {
	return pack(dst, executable, id, version, nil)
}

func PackSigned(dst io.Writer, executable *os.File, id, version string, key ed25519.PrivateKey) (Verified, error) {
	if len(key) != ed25519.PrivateKeySize {
		return Verified{}, errors.New("serve la chiave Ed25519 del firmatario")
	}
	return pack(dst, executable, id, version, key)
}

func pack(dst io.Writer, executable *os.File, id, version string, key ed25519.PrivateKey) (Verified, error) {
	identity, err := buildidentity.Read(executable)
	if err != nil || identity.Package != "app/modules/"+id {
		return Verified{}, errors.New("eseguibile Go del modulo inatteso")
	}
	stat, err := executable.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || stat.Size() > binaryLimit {
		return Verified{}, errors.New("dimensione o tipo del binario del modulo non valido")
	}
	if _, err := executable.Seek(0, io.SeekStart); err != nil {
		return Verified{}, err
	}
	digest, err := buildidentity.Digest(io.LimitReader(executable, stat.Size()+1))
	if err != nil {
		return Verified{}, err
	}
	manifest := Manifest{
		Descriptor: Descriptor{ID: id, Version: version, Protocol: Protocol, Capability: Capability(id)},
		OS:         identity.OS, Arch: identity.Arch, Size: stat.Size(), SHA256: digest,
	}
	if !manifest.valid() {
		return Verified{}, errors.New("manifest del modulo non valido")
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return Verified{}, err
	}
	format := magic
	if key != nil {
		format = signedMagic
	}
	header := append([]byte(format), binary.BigEndian.AppendUint32(nil, uint32(len(raw)))...)
	payload := append(header, raw...)
	info := verified(manifest, raw)
	if key != nil {
		payload = append(payload, ed25519.Sign(key, signingMessage(raw))...)
		info.Signer = Digest(key.Public().(ed25519.PublicKey))
	}
	if _, err := dst.Write(payload); err != nil {
		return Verified{}, err
	}
	if _, err := executable.Seek(0, io.SeekStart); err != nil {
		return Verified{}, err
	}
	if err := copyBinary(executable, dst, manifest); err != nil {
		return Verified{}, err
	}
	return info, nil
}

func Verify(input io.Reader, dst io.Writer, expected string) (Verified, error) {
	return verifyBundle(input, dst, expected, magic, nil)
}

func VerifySigned(input io.Reader, dst io.Writer, expected string, trusted []ed25519.PublicKey) (Verified, error) {
	return verifyBundle(input, dst, expected, signedMagic, trusted)
}

func verifyBundle(input io.Reader, dst io.Writer, expected, format string, trusted []ed25519.PublicKey) (Verified, error) {
	var header [len(magic) + 4]byte
	if _, err := io.ReadFull(input, header[:]); err != nil || string(header[:len(magic)]) != format {
		return Verified{}, errors.New("intestazione del pacchetto modulo non valida")
	}
	length := binary.BigEndian.Uint32(header[len(magic):])
	if length == 0 || length > manifestLimit {
		return Verified{}, errors.New("dimensione del manifest del modulo non valida")
	}
	raw := make([]byte, length)
	if _, err := io.ReadFull(input, raw); err != nil {
		return Verified{}, err
	}
	info, err := readManifest(raw)
	if err != nil {
		return Verified{}, err
	}
	if expected != "" && info.Digest != expected {
		return Verified{}, errors.New("il pacchetto non corrisponde all’impronta approvata")
	}
	if format == signedMagic {
		var signature [ed25519.SignatureSize]byte
		if _, err := io.ReadFull(input, signature[:]); err != nil {
			return Verified{}, errors.New("firma del pacchetto assente")
		}
		for _, key := range trusted {
			if len(key) == ed25519.PublicKeySize && ed25519.Verify(key, signingMessage(raw), signature[:]) {
				info.Signer = Digest(key)
				break
			}
		}
		if info.Signer == "" {
			return Verified{}, errors.New("firma del modulo non attendibile")
		}
	}
	if err := copyBinary(input, dst, info.Manifest); err != nil {
		return Verified{}, err
	}
	return info, nil
}

func signingMessage(raw []byte) []byte {
	return append([]byte(signingDomain), raw...)
}

func readManifest(raw []byte) (Verified, error) {
	var manifest Manifest
	if len(raw) > manifestLimit || json.Unmarshal(raw, &manifest) != nil || !manifest.valid() {
		return Verified{}, errors.New("manifest del modulo non compatibile")
	}
	encoded, err := json.Marshal(manifest)
	if err != nil || !bytes.Equal(raw, encoded) {
		return Verified{}, errors.New("codifica del manifest del modulo non valida")
	}
	return verified(manifest, raw), nil
}

func (m Manifest) valid() bool {
	return m.Protocol == Protocol && m.Capability != "" && m.Capability == Capability(m.ID) &&
		releasefeed.ValidVersion(m.Version) && (m.OS == "linux" || m.OS == "darwin") &&
		(m.Arch == "amd64" || m.Arch == "arm64") && m.Size > 0 && m.Size <= binaryLimit && releasefeed.ValidDigest(m.SHA256)
}

func verified(manifest Manifest, raw []byte) Verified {
	sum := sha256.Sum256(raw)
	return Verified{Manifest: manifest, Raw: raw, Digest: hex.EncodeToString(sum[:])}
}

func copyBinary(input io.Reader, dst io.Writer, manifest Manifest) error {
	sum := sha256.New()
	if _, err := io.CopyN(io.MultiWriter(dst, sum), input, manifest.Size); err != nil {
		return err
	}
	var extra [1]byte
	if _, err := io.ReadFull(input, extra[:]); err != io.EOF || hex.EncodeToString(sum.Sum(nil)) != manifest.SHA256 {
		return errors.New("il binario del modulo non corrisponde al manifest")
	}
	return nil
}
