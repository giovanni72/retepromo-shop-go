package releasecontrol

import (
	"errors"
	"os"
	"slices"

	"app/internal/buildidentity"
	"app/internal/releaseagent"
)

func Protect(root, passedFD string, args []string, configSHA string) (*os.File, error) {
	if passedFD != "" {
		return protectMaintenance(root, passedFD, args, configSHA)
	}
	return protectRuntime(root, configSHA)
}

func protectRuntime(root, configSHA string) (*os.File, error) {
	file, err := Acquire(root, false, false)
	if err != nil {
		return nil, err
	}
	if err := CheckInstallation(root, false); err != nil {
		file.Close()
		return nil, err
	}
	state, err := Load(root)
	if err != nil {
		file.Close()
		return nil, err
	}
	fenced, err := Fenced(root)
	if err != nil || fenced || state.Pending != nil {
		file.Close()
		return nil, errors.New("avvio sospeso da un’attivazione in corso o da verificare")
	}
	if err := checkSupervisor(root); err != nil {
		file.Close()
		return nil, err
	}
	if state.ConfigSHA256 != configSHA || !runningFrom(root, state.Active) {
		file.Close()
		return nil, errors.New("la build o la configurazione dei dati non corrisponde alla release attiva")
	}
	return file, nil
}

func checkSupervisor(root string) error {
	job, err := releaseagent.ReadJob(root)
	if err != nil || job == nil {
		return err
	}
	switch job.Phase {
	case releaseagent.Stopping, releaseagent.Activating, releaseagent.Recovery:
		return errors.New("avvio sospeso dal supervisore aggiornamenti")
	case releaseagent.Starting:
		lease, err := acquire(root, supervisorLock, false, false)
		if errors.Is(err, ErrBusy) {
			return nil
		}
		if lease != nil {
			lease.Close()
		}
		return errors.New("supervisore assente durante la ripartenza")
	}
	return nil
}

// AcquireCompanion holds the same release lease as web for a separately started service.
func AcquireCompanion(root string) (*os.File, error) {
	file, err := Acquire(root, false, false)
	if err != nil {
		return nil, err
	}
	state, err := Load(root)
	fenced, fenceErr := Fenced(root)
	if err != nil || fenceErr != nil || fenced || state.Pending != nil {
		file.Close()
		return nil, errors.New("avvio del servizio sospeso durante l’attivazione")
	}
	if err := CheckInstallation(root, false); err != nil {
		file.Close()
		return nil, err
	}
	if err := checkSupervisor(root); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func protectMaintenance(root, passedFD string, args []string, configSHA string) (*os.File, error) {
	plan := slices.Equal(args, []string{"deployment-check", "plan"})
	ready := slices.Equal(args, []string{"deployment-check", "ready"})
	migrate := slices.Equal(args, []string{"migrate"})
	initialMigrate := slices.Equal(args, []string{"migrate", "--force"})
	doctor := slices.Equal(args, []string{"doctor"})
	if !plan && !ready && !migrate && !initialMigrate && !doctor {
		return nil, errors.New("comando non previsto durante l’attivazione")
	}
	file, err := inherited(root, passedFD)
	if err != nil {
		return nil, err
	}
	state, err := Load(root)
	if errors.Is(err, os.ErrNotExist) {
		installation, installErr := LoadInstallation(root)
		if installErr == nil && installation.Phase == InstallPreparing && installation.ConfigSHA256 == configSHA &&
			runningFrom(root, installation.Target) && (initialMigrate || ready) {
			return file, nil
		}
		if ready && errors.Is(installErr, os.ErrNotExist) && CheckInstallation(root, false) == nil {
			return file, nil
		}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	fenced, fenceErr := Fenced(root)
	if fenceErr != nil || state.ConfigSHA256 != configSHA {
		file.Close()
		return nil, errors.New("configurazione di attivazione non valida")
	}
	if ready && state.Pending == nil && runningFrom(root, state.Active) {
		return file, nil
	}
	if initialMigrate || !fenced || state.Pending == nil || !runningFrom(root, state.Pending.Target) {
		file.Close()
		return nil, errors.New("comando estraneo all’attivazione registrata")
	}
	phase := state.Pending.Phase
	if (plan && phase != Preflight) || (!plan && phase != Migrating) {
		file.Close()
		return nil, errors.New("comando fuori dalla fase di attivazione prevista")
	}
	return file, nil
}

func runningFrom(root string, release Release) bool {
	actual, err := os.Stat(".")
	if err != nil {
		return false
	}
	selected, err := os.Stat(Directory(root, release))
	if err != nil || !os.SameFile(actual, selected) {
		return false
	}
	current, err := buildidentity.Current()
	return err == nil && current.SHA256 == release.BinarySHA256
}
