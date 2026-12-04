package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasefeed"
	"app/internal/supervisorbundle"
)

const stateFile = "supervisor-state.json"

type engineRecord struct {
	Version string `json:"version"`
	Arch    string `json:"arch"`
	Digest  string `json:"manifest_sha256"`
}

type engineState struct {
	Format      int           `json:"format"`
	ControlRoot string        `json:"control_root"`
	Application string        `json:"application_key_sha256"`
	Signing     string        `json:"supervisor_key_sha256"`
	Active      engineRecord  `json:"active"`
	Highest     engineRecord  `json:"highest"`
	Previous    *engineRecord `json:"previous,omitempty"`
}

func loadState(root string) (engineState, error) {
	name := filepath.Join(root, stateFile)
	info, err := os.Lstat(name)
	if err != nil {
		return engineState{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return engineState{}, errors.New("registro del supervisore non regolare o privo di permessi privati")
	}
	file, err := os.Open(name)
	if err != nil {
		return engineState{}, err
	}
	defer file.Close()
	var state engineState
	if releaseagent.Decode(file, &state) != nil || !state.valid() {
		return engineState{}, errors.New("registro del supervisore non valido")
	}
	return state, nil
}

func saveState(root string, state engineState) error {
	if !state.valid() {
		return errors.New("registro del supervisore non valido")
	}
	file, err := os.CreateTemp(root, ".supervisor-state-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(state)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(root, stateFile)); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func (state engineState) valid() bool {
	if state.Format != 1 || !filepath.IsAbs(state.ControlRoot) || !releasefeed.ValidDigest(state.Application) || !releasefeed.ValidDigest(state.Signing) ||
		state.Application == state.Signing || !state.Active.valid() || !state.Highest.valid() ||
		state.Active.Arch != state.Highest.Arch || !state.withinHighest(state.Active) {
		return false
	}
	return state.Previous == nil || (state.Previous.valid() && *state.Previous != state.Active &&
		state.Previous.Arch == state.Highest.Arch && state.withinHighest(*state.Previous))
}

func (state engineState) withinHighest(record engineRecord) bool {
	return releasefeed.CompareVersion(record.Version, state.Highest.Version) < 0 || record == state.Highest
}

func (state engineState) matches(config launchConfig, public ed25519.PublicKey) bool {
	return state.ControlRoot == config.ControlRoot && state.Application == fingerprint(config.appPublic) && state.Signing == fingerprint(public)
}

func (record engineRecord) valid() bool {
	return releasefeed.ValidVersion(record.Version) && (record.Arch == "amd64" || record.Arch == "arm64") && releasefeed.ValidDigest(record.Digest)
}

func recordFor(verified supervisorbundle.Verified) engineRecord {
	return engineRecord{Version: verified.Version, Arch: verified.Engine.Arch, Digest: verified.Digest}
}

func engineDirectory(root string, record engineRecord) string {
	return filepath.Join(root, "engines", record.Version+"-linux-"+record.Arch+"-"+record.Digest[:16])
}

func engineBase(root string) (string, error) {
	directory := filepath.Join(root, "engines")
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return "", errors.New("directory delle versioni del supervisore non disponibile o scrivibile da terzi")
	}
	return directory, nil
}

func verifyRecord(root string, record engineRecord, key ed25519.PublicKey) (supervisorbundle.Verified, error) {
	if _, err := engineBase(root); err != nil {
		return supervisorbundle.Verified{}, err
	}
	verified, err := supervisorbundle.VerifyInstalled(engineDirectory(root, record), key)
	if err != nil {
		return supervisorbundle.Verified{}, err
	}
	if recordFor(verified) != record {
		return supervisorbundle.Verified{}, errors.New("il supervisore installato non corrisponde al registro")
	}
	return verified, nil
}

func showState(root string, key ed25519.PublicKey) error {
	state, err := loadState(root)
	if err != nil {
		return err
	}
	if state.Signing != fingerprint(key) {
		return errors.New("chiave diversa dal registro del supervisore")
	}
	verified, err := verifyRecord(root, state.Active, key)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		engineState
		Path string `json:"engine_path"`
	}{state, filepath.Join(engineDirectory(root, recordFor(verified)), supervisorbundle.EngineFile)})
}

func fingerprint(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return hex.EncodeToString(sum[:])
}

func refuseOld(state engineState, candidate engineRecord) error {
	if order := releasefeed.CompareVersion(candidate.Version, state.Highest.Version); order < 0 || (order == 0 && candidate != state.Highest) {
		return fmt.Errorf("versione precedente o riutilizzata: versione più recente registrata %s", state.Highest.Version)
	}
	return nil
}
