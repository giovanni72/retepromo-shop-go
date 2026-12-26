package shopmodules

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
)

const requiredAI = "required." + Assistant
const readinessFile = "readiness.json"

var ErrReadinessConflict = errors.New("l’installazione del modulo è cambiata")

// Readiness records optional modules by installation ID so reinstalling starts with the default policy.
type Readiness map[string]string

func (p Readiness) Required(entry Entry) bool {
	if entry.ID == Assistant {
		id, required := p[requiredAI]
		return required && id == entry.InstallationID()
	}
	installation, optional := p[entry.ID]
	return !optional || installation != entry.InstallationID()
}

func LoadReadiness(root string) (Readiness, error) {
	data, err := ReadPrivate(filepath.Join(root, readinessFile), registryLimit)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var policy Readiness
	if releaseagent.Decode(bytes.NewReader(data), &policy) != nil || policy == nil {
		return nil, errors.New("configurazione di disponibilità dei moduli non valida")
	}
	for id, installation := range policy {
		if (id != requiredAI && Capability(id) == "") || !releasefeed.ValidDigest(installation) {
			return nil, errors.New("configurazione di disponibilità dei moduli non valida")
		}
	}
	return policy, nil
}

func SetRequired(root string, change releaseagent.ModuleReadinessChange) error {
	if !change.Valid() {
		return ErrReadinessConflict
	}
	registryLease, err := Lock(root, false, false)
	if err != nil {
		return err
	}
	defer registryLease.Close()
	writeLease, err := releasecontrol.AcquireSupervisor(root)
	if err != nil {
		return err
	}
	defer writeLease.Close()
	entries, err := Load(root)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(entries, func(entry Entry) bool {
		return entry.ID == change.ID && entry.Digest == change.Digest && entry.InstallationID() == change.Installation
	})
	if index < 0 {
		return ErrReadinessConflict
	}
	policy, err := LoadReadiness(root)
	if err != nil {
		return err
	}
	if policy.Required(entries[index]) == *change.Required {
		return nil
	}
	if change.ID == Assistant {
		if policy == nil {
			policy = make(Readiness)
		}
		delete(policy, Assistant)
		if *change.Required {
			policy[requiredAI] = change.Installation
		} else {
			delete(policy, requiredAI)
		}
		return writeModuleState(root, readinessFile, policy)
	}
	if *change.Required {
		delete(policy, change.ID)
	} else {
		if policy == nil {
			policy = make(Readiness)
		}
		policy[change.ID] = change.Installation
	}
	return writeModuleState(root, readinessFile, policy)
}
