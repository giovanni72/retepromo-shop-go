package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"app/internal/releaseagent"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

const (
	modulePublisherEditsEnv = "SHOP_MODULE_MANAGE_PUBLISHERS"
	modulePublisherFile     = "module-publishers.json"
	publisherOverrideLimit  = 128
)

type publishers struct {
	keys      map[string]ed25519.PublicKey
	overrides map[string]string
	editable  bool
}

func (p publishers) signers() []ed25519.PublicKey {
	return slices.AppendSeq([]ed25519.PublicKey{}, maps.Values(p.keys))
}

func (s *updateSupervisor) modulePublishers() (publishers, error) {
	if s.units.moduleRoot == "" || len(s.units.managedModules) == 0 {
		return publishers{}, errors.New("gestione dei pacchetti non disponibile")
	}
	spec, err := readDeploymentEnv(s.env)
	if err != nil || spec.values[shopmodules.RootEnv] != s.units.moduleRoot {
		return publishers{}, errors.New("configurazione dei moduli cambiata")
	}
	keys, err := moduleSignerFiles(spec.values[modulePublishersEnv])
	if err != nil {
		return publishers{}, err
	}
	overrides, err := readPublisherOverrides(s.root)
	if err != nil {
		return publishers{}, err
	}
	for fingerprint, value := range overrides {
		if value == "" {
			delete(keys, fingerprint)
		} else {
			raw, _ := hex.DecodeString(value)
			keys[fingerprint] = ed25519.PublicKey(raw)
		}
	}
	if len(keys) > releaseagent.PublisherLimit {
		return publishers{}, errors.New("troppi firmatari autorizzati")
	}
	return publishers{keys: keys, overrides: overrides, editable: spec.values[modulePublisherEditsEnv] == "true"}, nil
}

func moduleSignerFiles(directory string) (map[string]ed25519.PublicKey, error) {
	info, err := os.Lstat(directory)
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory || err != nil ||
		!info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return nil, errors.New("directory dei firmatari dei moduli non configurata o non valida")
	}
	files, err := os.ReadDir(directory)
	if err != nil {
		return nil, errors.New("directory dei firmatari dei moduli illeggibile")
	}
	keys := make(map[string]ed25519.PublicKey)
	for _, file := range files {
		if filepath.Ext(file.Name()) != ".pem" {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
			return nil, errors.New("file dei firmatari dei moduli non regolare o scrivibile da terzi")
		}
		key, err := releasefeed.ReadPublicKey(filepath.Join(directory, file.Name()))
		if err != nil {
			return nil, err
		}
		keys[shopmodules.Digest(key)] = key
	}
	return keys, nil
}

func readPublisherOverrides(root string) (map[string]string, error) {
	raw, err := shopmodules.ReadPrivate(filepath.Join(root, modulePublisherFile), 24<<10)
	overrides := make(map[string]string)
	if errors.Is(err, os.ErrNotExist) {
		return overrides, nil
	}
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &overrides) != nil || overrides == nil || len(overrides) > publisherOverrideLimit {
		return nil, errors.New("registro dei firmatari dei moduli non valido")
	}
	for fingerprint, value := range overrides {
		if !releasefeed.ValidDigest(fingerprint) {
			return nil, errors.New("impronta del firmatario non valida")
		}
		if value == "" {
			continue
		}
		key, err := hex.DecodeString(value)
		if err != nil || len(key) != ed25519.PublicKeySize || shopmodules.Digest(key) != fingerprint {
			return nil, errors.New("chiave del registro dei firmatari non valida")
		}
	}
	return overrides, nil
}

func (s *updateSupervisor) trustModulePublisher(w http.ResponseWriter, r *http.Request) {
	var input releaseagent.PublisherKey
	if releaseagent.Decode(r.Body, &input) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	key, err := releasefeed.ParsePublicKey([]byte(input.PublicKey))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.changeModulePublisher(w, shopmodules.Digest(key), key)
}

func (s *updateSupervisor) revokeModulePublisher(w http.ResponseWriter, r *http.Request) {
	var input releaseagent.PublisherFingerprint
	if releaseagent.Decode(r.Body, &input) != nil || !releasefeed.ValidDigest(input.Fingerprint) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.changeModulePublisher(w, input.Fingerprint, nil)
}

func (s *updateSupervisor) changeModulePublisher(w http.ResponseWriter, fingerprint string, key ed25519.PublicKey) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	publishers, err := s.modulePublishers()
	if err != nil || !publishers.editable {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	_, trusted := publishers.keys[fingerprint]
	value, recorded := publishers.overrides[fingerprint]
	unchanged := (key != nil && trusted) || (key == nil && !trusted && recorded && value == "")
	if unchanged {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if (!trusted && key == nil) || (key != nil && len(publishers.keys) >= releaseagent.PublisherLimit) ||
		(!recorded && len(publishers.overrides) >= publisherOverrideLimit) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	publishers.overrides[fingerprint] = hex.EncodeToString(key)
	if err := writeOperationJournal(s.root, modulePublisherFile, publishers.overrides); err != nil {
		fmt.Fprintln(os.Stderr, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
