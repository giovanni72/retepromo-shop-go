package shopmodules

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"app/internal/buildidentity"
	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
)

const RootEnv = "SHOP_MODULE_ROOT"
const registryFile = "registry.json"
const registryLimit = 64 << 10

type Entry struct {
	ID           string   `json:"id"`
	Version      string   `json:"version"`
	Digest       string   `json:"manifest_sha256"`
	Enabled      bool     `json:"enabled"`
	Settings     *Binding `json:"settings,omitempty"`
	Installation string   `json:"installation,omitempty"`
}

func (e Entry) InstallationID() string {
	if e.Installation != "" {
		return e.Installation
	}
	return e.Digest
}

func NewInstallationID() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

type Binding struct {
	Path   string `json:"path"`
	Digest string `json:"sha256"`
	Policy Policy `json:"policy"`
}

func Init(root string) (*os.File, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || len(Socket(root, Stripe)) > 103 {
		return nil, errors.New("usa un percorso assoluto e compatibile con il socket dei moduli")
	}
	if err := os.Mkdir(root, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	return Lock(root, true, true)
}

func Lock(root string, exclusive, create bool) (*os.File, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("serve la directory assoluta dei moduli")
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return nil, errors.New("serve una directory privata dei moduli con permessi 0700")
	}
	return releasecontrol.Acquire(root, exclusive, create)
}

func Load(root string) ([]Entry, error) {
	raw, err := ReadPrivate(filepath.Join(root, registryFile), registryLimit)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var entries []Entry
	if err != nil {
		return nil, err
	}
	if releaseagent.Decode(bytes.NewReader(raw), &entries) != nil || !validEntries(entries) {
		return nil, errors.New("registro dei moduli non valido")
	}
	return entries, nil
}

func Save(root string, entries []Entry) error {
	if !validEntries(entries) {
		return errors.New("registro dei moduli non valido")
	}
	return writeModuleState(root, registryFile, entries)
}

func writeModuleState(root, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if len(raw) > registryLimit {
		return errors.New("registro dei moduli troppo grande")
	}
	file, err := os.CreateTemp(root, ".module-state-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(raw)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(root, name)); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func validEntries(entries []Entry) bool {
	seen := map[string]bool{}
	for _, entry := range entries {
		if Capability(entry.ID) == "" || seen[entry.ID] || !releasefeed.ValidVersion(entry.Version) || !releasefeed.ValidDigest(entry.Digest) {
			return false
		}
		if entry.Installation != "" && !releasefeed.ValidDigest(entry.Installation) {
			return false
		}
		if b := entry.Settings; b != nil && (!filepath.IsAbs(b.Path) || !releasefeed.ValidDigest(b.Digest) || !b.Policy.Valid()) {
			return false
		}
		if (Capability(entry.ID) == PaymentGateway && entry.Enabled && entry.Settings == nil) ||
			(Capability(entry.ID) != PaymentGateway && entry.Settings != nil) {
			return false
		}
		seen[entry.ID] = true
	}
	return true
}

func LockModule(root, id string) (*os.File, error) {
	if Capability(id) == "" || len(Socket(root, id)) > 103 {
		return nil, errors.New("identificatore o percorso del socket del modulo non valido")
	}
	directory := filepath.Join(root, id)
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return nil, errors.New("directory privata del modulo non valida")
	}
	return releasecontrol.AcquireSupervisor(directory)
}

func OpenPrivate(path string, limit int64) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > limit {
		return nil, errors.New("file dei moduli non regolare, non privato o troppo grande")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) || actual.Mode().Perm()&0o077 != 0 || actual.Size() > limit {
		file.Close()
		return nil, errors.New("file dei moduli cambiato durante l’apertura")
	}
	return file, nil
}

func ReadPrivate(path string, limit int64) ([]byte, error) {
	file, err := OpenPrivate(path, limit)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("file dei moduli non leggibile")
	}
	return raw, nil
}

func Directory(root string, entry Entry) string {
	return filepath.Join(root, entry.ID, entry.Version+"-"+entry.Digest)
}

func Socket(root, id string) string { return filepath.Join(root, id+".sock") }

func Token(root, id string) (string, error) {
	raw, err := ReadPrivate(filepath.Join(root, id+".token"), 64)
	if err != nil {
		return "", err
	}
	if !releasefeed.ValidDigest(string(raw)) {
		return "", errors.New("token del modulo non valido")
	}
	return string(raw), nil
}

func EnsureToken(root, id string) error {
	if _, err := Token(root, id); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	file, err := os.CreateTemp(root, ".module-token-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(hex.EncodeToString(token[:]))
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(file.Name(), filepath.Join(root, id+".token")); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func VerifyDirectory(directory string) (Verified, error) {
	st, err := os.Lstat(directory)
	if err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
		return Verified{}, errors.New("directory della versione del modulo non valida")
	}
	files, err := os.ReadDir(directory)
	if err != nil || len(files) != 2 {
		return Verified{}, errors.New("contenuto della versione del modulo inatteso")
	}
	raw, err := ReadPrivate(filepath.Join(directory, ManifestFile), manifestLimit)
	if err != nil {
		return Verified{}, err
	}
	info, err := readManifest(raw)
	if err != nil {
		return Verified{}, err
	}
	file, err := openExecutable(filepath.Join(directory, Executable), info)
	if err != nil {
		return Verified{}, err
	}
	defer file.Close()
	if err := copyBinary(file, io.Discard, info.Manifest); err != nil {
		return Verified{}, err
	}
	return info, nil
}

func VerifyEntry(root string, entry Entry) (Verified, error) {
	parent, err := os.Lstat(filepath.Join(root, entry.ID))
	if err != nil || !parent.IsDir() || parent.Mode().Perm() != 0o700 {
		return Verified{}, errors.New("directory privata del modulo non valida")
	}
	info, err := VerifyDirectory(Directory(root, entry))
	if err != nil {
		return Verified{}, err
	}
	if info.ID != entry.ID || info.Version != entry.Version || info.Digest != entry.Digest {
		return Verified{}, errors.New("il modulo installato non corrisponde al registro")
	}
	return info, nil
}

func Digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func openExecutable(path string, info Verified) (*os.File, error) {
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm() != 0o700 || stat.Size() != info.Size {
		return nil, errors.New("tipo, permessi o dimensione del modulo non validi")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	identity, err := buildidentity.Read(file)
	if err != nil || identity.Package != "app/modules/"+info.ID || identity.OS != info.OS || identity.Arch != info.Arch ||
		info.OS != runtime.GOOS || info.Arch != runtime.GOARCH {
		file.Close()
		return nil, errors.New("binario del modulo non compatibile con questo sistema")
	}
	return file, nil
}
