package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
	"app/internal/supervisorbundle"
)

func changeEngine(root string, config launchConfig, key ed25519.PublicKey, action, artifact, expected string) error {
	launcher, err := releasecontrol.Acquire(root, true, action == "install")
	if err != nil {
		return err
	}
	defer launcher.Close()
	updater, err := releasecontrol.AcquireSupervisor(config.ControlRoot)
	if err != nil {
		return err
	}
	defer updater.Close()
	application, err := releasecontrol.Acquire(config.ControlRoot, false, false)
	if err != nil {
		return err
	}
	defer application.Close()
	if err := applicationIdle(config); err != nil {
		return err
	}
	state, err := loadState(root)
	fresh := errors.Is(err, os.ErrNotExist) && action == "install"
	if err != nil && !fresh {
		return err
	}
	if fresh {
		state = engineState{Format: 1, ControlRoot: config.ControlRoot, Application: fingerprint(config.appPublic), Signing: fingerprint(key)}
	} else if !state.matches(config, key) {
		return errors.New("la configurazione o le chiavi differiscono da quelle del supervisore installato")
	}
	if action == "rollback" {
		if state.Previous == nil || state.Previous.Digest != expected {
			return errors.New("il manifest selezionato non è quello del supervisore precedente")
		}
		previous, err := verifyRecord(root, *state.Previous, key)
		if err != nil {
			return err
		}
		if err := selfCheck(engineDirectory(root, *state.Previous), previous); err != nil {
			return err
		}
		former := state.Active
		state.Active, state.Previous = *state.Previous, &former
	} else {
		candidate, err := installEngine(root, artifact, expected, state, key)
		if err != nil {
			return err
		}
		if !fresh && candidate != state.Active {
			former := state.Active
			state.Previous = &former
		}
		state.Active = candidate
		if fresh || releasefeed.CompareVersion(candidate.Version, state.Highest.Version) > 0 {
			state.Highest = candidate
		}
	}
	if err := saveState(root, state); err != nil {
		return err
	}
	return showState(root, key)
}

func applicationIdle(config launchConfig) error {
	state, err := releasecontrol.Load(config.ControlRoot)
	fenced, fenceErr := releasecontrol.Fenced(config.ControlRoot)
	if err != nil || fenceErr != nil || state.Pending != nil || fenced || state.Active.Channel != config.Channel {
		return errors.New("installazione del negozio non inizializzata o con un’attivazione da verificare")
	}
	job, err := releaseagent.ReadJob(config.ControlRoot)
	if err != nil {
		return err
	}
	if job != nil && (job.Busy() || job.Phase == releaseagent.Recovery) {
		return errors.New("gestisci la richiesta di aggiornamento del negozio prima di cambiare il supervisore")
	}
	return nil
}

func installEngine(root, artifact, expected string, state engineState, key ed25519.PublicKey) (engineRecord, error) {
	if err := os.Mkdir(filepath.Join(root, "engines"), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return engineRecord{}, err
	}
	engines, err := engineBase(root)
	if err != nil {
		return engineRecord{}, err
	}
	scratch, err := os.MkdirTemp(engines, ".engine-")
	if err != nil {
		return engineRecord{}, err
	}
	defer os.RemoveAll(scratch)
	verified, err := extractEngine(artifact, scratch, key)
	if err != nil {
		return engineRecord{}, err
	}
	if verified.Digest != expected || !runnable(verified) {
		return engineRecord{}, errors.New("il pacchetto non corrisponde al manifest selezionato o alla piattaforma corrente")
	}
	candidate := recordFor(verified)
	if state.Highest.Version != "" {
		if err := refuseOld(state, candidate); err != nil {
			return engineRecord{}, err
		}
	}
	checked, err := supervisorbundle.VerifyInstalled(scratch, key)
	if err != nil {
		return engineRecord{}, err
	}
	if err := selfCheck(scratch, checked); err != nil {
		return engineRecord{}, err
	}
	if err := diskatomic.SyncDir(scratch); err != nil {
		return engineRecord{}, err
	}
	if err := diskatomic.RenameNew(scratch, engineDirectory(root, candidate)); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return engineRecord{}, err
		}
		if _, err := verifyRecord(root, candidate, key); err != nil {
			return engineRecord{}, err
		}
	}
	if err := diskatomic.SyncDir(engines); err != nil {
		return engineRecord{}, err
	}
	return candidate, nil
}

func extractEngine(artifact, scratch string, key ed25519.PublicKey) (supervisorbundle.Verified, error) {
	archive, err := regular(artifact)
	if err != nil {
		return supervisorbundle.Verified{}, err
	}
	defer archive.Close()
	var info supervisorbundle.Verified
	err = saveComponent(scratch, supervisorbundle.EngineFile, 0o755, func(target io.Writer) error {
		verified, err := supervisorbundle.Verify(archive, key, target)
		info = verified
		return err
	})
	if err != nil {
		return supervisorbundle.Verified{}, err
	}
	for name, data := range map[string][]byte{supervisorbundle.ManifestFile: info.Raw, supervisorbundle.SignatureFile: info.Signature} {
		if err := saveComponent(scratch, name, 0o644, func(output io.Writer) error {
			_, err := output.Write(data)
			return err
		}); err != nil {
			return supervisorbundle.Verified{}, err
		}
	}
	return info, nil
}

func saveComponent(directory, name string, mode os.FileMode, write func(io.Writer) error) error {
	file, err := os.OpenFile(filepath.Join(directory, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = write(file)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

func selfCheck(directory string, engine supervisorbundle.Verified) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(directory, supervisorbundle.EngineFile), "supervisor-info")
	command.Dir = directory
	command.Env = []string{"LANG=C"}
	output, err := command.Output()
	if err != nil {
		return fmt.Errorf("il binario del supervisore non supera il controllo di avvio: %w", err)
	}
	var result supervisorbundle.SelfCheck
	if json.Unmarshal(output, &result) != nil || result.Protocol != engine.Protocol || result.Identity != engine.Engine || result.SHA256 != engine.SHA256 {
		return errors.New("il controllo di avvio del supervisore non coincide con il manifest firmato")
	}
	return nil
}

func runnable(engine supervisorbundle.Verified) bool {
	return engine.Engine.OS == runtime.GOOS && engine.Engine.Arch == runtime.GOARCH
}
