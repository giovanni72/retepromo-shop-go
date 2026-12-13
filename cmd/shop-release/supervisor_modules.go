package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

const moduleJournalFile = "module-operation.json"

type moduleJournal struct {
	releaseagent.ModuleJob
	Attempt string                       `json:"attempt,omitempty"`
	RetryOf string                       `json:"retry_of,omitempty"`
	Pinned  bool                         `json:"pinned,omitempty"`
	Before  *shopmodules.Entry           `json:"before,omitempty"`
	Package *releaseagent.PackagePreview `json:"package,omitempty"`
}

func readModuleJournal(root string) (*moduleJournal, error) {
	data, err := shopmodules.ReadPrivate(filepath.Join(root, moduleJournalFile), 4096)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var job moduleJournal
	if err != nil || releaseagent.Decode(bytes.NewReader(data), &job) != nil || !job.valid() {
		return nil, errors.New("registro delle operazioni sui moduli non valido")
	}
	return &job, nil
}

func (j moduleJournal) valid() bool {
	if !j.Valid() || (j.Attempt != "" && !releasefeed.ValidDigest(j.Attempt)) ||
		(j.RetryOf != "" && (!releasefeed.ValidDigest(j.RetryOf) || j.Attempt == "" || j.RetryOf == j.Attempt)) ||
		(j.Pinned && j.Package == nil) {
		return false
	}
	if j.Proposal.ChangesPackage() {
		return j.Package != nil && j.Package.Valid() && j.Package.Proposal == j.Proposal && validPackageBefore(*j.Package, j.Before)
	}
	if j.Package != nil || (j.Before != nil && !matchesModule(*j.Before, j.Proposal)) {
		return false
	}
	switch j.Phase {
	case releaseagent.Stopping, releaseagent.Activating, releaseagent.Starting, releaseagent.Recovery:
		return j.Before != nil
	default:
		return true
	}
}

func (s *updateSupervisor) recordModule(job moduleJournal, phase string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	job.Phase = phase
	if phase != releaseagent.Failed {
		job.Incompatible = false
	}
	if err := s.writeModuleJournal(job); err != nil {
		return err
	}
	if phase == releaseagent.Succeeded && job.Pinned {
		s.pruneApprovedArchives()
	}
	return nil
}

func (s *updateSupervisor) writeModuleJournal(job moduleJournal) error {
	if !job.valid() {
		return errors.New("registro delle operazioni sui moduli non valido")
	}
	if err := writeOperationJournal(s.root, moduleJournalFile, job); err != nil {
		return err
	}
	s.moduleJob = &job
	return nil
}

func (s *updateSupervisor) moduleOperationStatus(w http.ResponseWriter, _ *http.Request) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	managed := slices.Sorted(maps.Keys(s.units.managedModules))
	status := releaseagent.ModuleStatus{Managed: managed, Accepting: len(managed) > 0 && s.accepting()}
	if len(managed) != 0 {
		publishers, err := s.modulePublishers()
		if err == nil {
			status.Packages = len(publishers.keys) != 0
			status.Publishers = &releaseagent.PublisherStatus{
				Fingerprints: slices.Sorted(maps.Keys(publishers.keys)), Editable: publishers.editable,
			}
			if status.Publishers.Fingerprints == nil {
				status.Publishers.Fingerprints = []string{}
			}
		}
	}
	if s.moduleJob != nil {
		status.Job = &s.moduleJob.ModuleJob
		if status.Accepting && s.moduleCanRetry(*s.moduleJob) {
			status.Retry = &releaseagent.ModuleRetry{Attempt: s.moduleJob.attemptID()}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(status)
}

func (s *updateSupervisor) acceptModuleOperation(w http.ResponseWriter, request *http.Request) {
	var proposal releaseagent.ModuleProposal
	if releaseagent.Decode(request.Body, &proposal) != nil || !proposal.Valid() || proposal.ChangesPackage() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.moduleJob != nil && s.moduleJob.Busy() && s.moduleJob.Proposal == proposal {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if s.units.managedModules[proposal.ID] == "" || !s.accepting() {
		w.WriteHeader(http.StatusConflict)
		return
	}
	before, err := s.moduleBefore(proposal)
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		return
	}
	job := moduleJournal{ModuleJob: releaseagent.ModuleJob{Proposal: proposal, Phase: releaseagent.Queued}, Before: &before}
	s.queueModule(w, job)
}

func (s *updateSupervisor) queueModule(w http.ResponseWriter, job moduleJournal) {
	job.Attempt = shopmodules.Digest([]byte(rand.Text()))
	if err := s.writeModuleJournal(job); err != nil {
		fmt.Fprintln(os.Stderr, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	s.pruneApprovedArchives()
	w.WriteHeader(http.StatusAccepted)
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func matchesModule(entry shopmodules.Entry, proposal releaseagent.ModuleProposal) bool {
	return entry.ID == proposal.ID && entry.Digest == proposal.Digest && entry.Enabled == proposal.Enabled
}

func (s *updateSupervisor) moduleBefore(proposal releaseagent.ModuleProposal) (shopmodules.Entry, error) {
	entries, err := shopmodules.Load(s.units.moduleRoot)
	if err != nil {
		return shopmodules.Entry{}, err
	}
	i := slices.IndexFunc(entries, func(entry shopmodules.Entry) bool { return matchesModule(entry, proposal) })
	if i < 0 {
		return shopmodules.Entry{}, errors.New("il modulo è cambiato dopo la conferma")
	}
	entry := entries[i]
	if proposal.Action == releaseagent.ModuleEnable && shopmodules.Capability(entry.ID) == shopmodules.PaymentGateway && entry.Settings == nil {
		return shopmodules.Entry{}, errors.New("configura il modulo di pagamento sul server prima di abilitarlo")
	}
	return entry, nil
}

func (s *updateSupervisor) moduleDeployment(id string) (releasecontrol.Release, deploymentEnv, error) {
	if s.units.managedModules[id] == "" {
		return releasecontrol.Release{}, deploymentEnv{}, errors.New("il modulo non è gestito da questo supervisore")
	}
	state, err := releasecontrol.Load(s.root)
	fenced, fenceErr := releasecontrol.Fenced(s.root)
	if err != nil || fenceErr != nil || fenced || state.Pending != nil || !matchesCurrent(s.root, state.Active) {
		return releasecontrol.Release{}, deploymentEnv{}, errors.New("lo stato della release non consente l’operazione")
	}
	spec, err := readDeploymentEnv(s.env)
	if err != nil || spec.digest != state.ConfigSHA256 || s.units.moduleRoot != spec.values[shopmodules.RootEnv] ||
		s.units.host != probeHost(spec.values["APP_URL"]) {
		return releasecontrol.Release{}, deploymentEnv{}, errors.New("configurazione di deploy cambiata")
	}
	proxy, err := loadProxy(spec, s.root)
	if err != nil || !s.units.proxy.Matches(proxy) {
		return releasecontrol.Release{}, deploymentEnv{}, errors.New("configurazione del reverse proxy cambiata")
	}
	return state.Active, spec, nil
}

func (s *updateSupervisor) prepareInstalledModule(job moduleJournal) (*shopmodules.Entry, error) {
	proposal := job.Proposal
	entry, err := s.moduleBefore(proposal)
	if err != nil {
		return nil, err
	}
	if job.Before != nil && !reflect.DeepEqual(&entry, job.Before) {
		return nil, errors.New("l’installazione del modulo è cambiata dopo la conferma")
	}
	if proposal.Action == releaseagent.ModuleEnable || proposal.Action == releaseagent.ModuleRestart {
		if _, err := shopmodules.VerifyEntry(s.units.moduleRoot, entry); err != nil {
			return nil, err
		}
		if entry.Settings != nil {
			raw, err := shopmodules.ReadPrivate(entry.Settings.Path, 8192)
			if err != nil || shopmodules.Digest(raw) != entry.Settings.Digest {
				return nil, errors.New("impostazioni del modulo modificate o illeggibili")
			}
		}
	}
	return &entry, nil
}

func (s *updateSupervisor) applyModuleOperation(ctx context.Context, job moduleJournal) error {
	active, spec, err := s.moduleDeployment(job.Proposal.ID)
	if err != nil {
		return s.finishModule(job, releaseagent.Failed, err)
	}
	if err := spec.checkPendingPaymentWork(ctx, job.Proposal); err != nil {
		return s.finishModule(job, releaseagent.Failed, err)
	}
	stage := ""
	if job.Package != nil {
		stage, err = s.stageApprovedPackage(job)
		if err == nil {
			defer os.RemoveAll(stage)
		}
	} else {
		var before *shopmodules.Entry
		before, err = s.prepareInstalledModule(job)
		if err == nil {
			job.Before = before
		}
	}
	if err != nil {
		return s.finishModule(job, releaseagent.Failed, err)
	}
	if err := s.recordModule(job, releaseagent.Stopping); err != nil {
		return err
	}
	if err := s.units.proxy.Close(ctx); err != nil {
		return s.finishModule(job, releaseagent.Recovery, err)
	}
	if err := s.units.stop(ctx); err != nil {
		return s.finishModule(job, releaseagent.Recovery, err)
	}
	if err := spec.checkPendingPaymentWork(ctx, job.Proposal); err != nil {
		if restartErr := s.startAfterModule(ctx, active, ""); restartErr != nil {
			return s.finishModule(job, releaseagent.Recovery, s.fenceRestart(errors.Join(err, restartErr)))
		}
		return s.finishModule(job, releaseagent.Failed, err)
	}
	if err := s.recordModule(job, releaseagent.Activating); err != nil {
		return err
	}
	if err := s.activateModule(active, job, stage); err != nil {
		return s.rollbackModule(active, job, err)
	}
	if err := s.recordModule(job, releaseagent.Starting); err != nil {
		return err
	}
	if err := s.startAfterModule(ctx, active, job.Proposal.ID); err != nil {
		return s.rollbackModule(active, job, err)
	}
	return s.finishModule(job, releaseagent.Succeeded, nil)
}

func (s *updateSupervisor) activateModule(active releasecontrol.Release, job moduleJournal, stage string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if job.Package != nil && !s.trustsPublisher(job.Package.Signer) {
		return errors.New("il firmatario è stato revocato prima dell’attivazione")
	}
	return s.changeModule(active, job.Before, job.after(), stage)
}

func (j moduleJournal) after() *shopmodules.Entry {
	switch j.Proposal.Action {
	case releaseagent.ModuleRemove:
		return nil
	case releaseagent.ModuleInstall:
		return &shopmodules.Entry{ID: j.Proposal.ID, Version: j.Package.Version, Digest: j.Proposal.Digest, Installation: shopmodules.Digest([]byte("module-installation-v1:" + j.Package.Token))}
	case releaseagent.ModuleUpdate:
		entry := *j.Before
		entry.Installation = j.Before.InstallationID()
		entry.Version, entry.Digest = j.Package.Version, j.Proposal.Digest
		return &entry
	default:
		entry := *j.Before
		if j.Proposal.Action != releaseagent.ModuleRestart {
			entry.Enabled = j.Proposal.Action == releaseagent.ModuleEnable
		}
		return &entry
	}
}

func (s *updateSupervisor) changeModule(active releasecontrol.Release, from, to *shopmodules.Entry, stage string) error {
	application, err := releasecontrol.Acquire(s.root, true, false)
	if err != nil {
		return err
	}
	defer application.Close()
	state, err := releasecontrol.Load(s.root)
	fenced, fenceErr := releasecontrol.Fenced(s.root)
	if err != nil || fenceErr != nil || fenced || state.Pending != nil || state.Active != active || !matchesCurrent(s.root, active) {
		return errors.New("la release è cambiata durante l’operazione sul modulo")
	}
	return replaceModule(s.units.moduleRoot, from, to, stage)
}

func replaceModule(root string, from, to *shopmodules.Entry, stage string) error {
	id := ""
	if from != nil {
		id = from.ID
	} else if to != nil {
		id = to.ID
	}
	lease, err := shopmodules.Lock(root, true, false)
	if err != nil {
		return err
	}
	defer lease.Close()
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(entries, func(entry shopmodules.Entry) bool { return entry.ID == id })
	var current *shopmodules.Entry
	if i >= 0 {
		current = &entries[i]
	}
	if reflect.DeepEqual(current, to) {
		return nil
	}
	if !reflect.DeepEqual(current, from) {
		return errors.New("il modulo è cambiato durante l’operazione")
	}
	if stage != "" {
		if err := os.Mkdir(filepath.Join(root, id), 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	module, err := shopmodules.LockModule(root, id)
	if err != nil {
		return err
	}
	defer module.Close()
	if stage != "" {
		if err := shopmodules.PublishPackage(root, stage, *to); err != nil {
			return err
		}
	}
	if to != nil && to.Enabled {
		if _, err := shopmodules.VerifyEntry(root, *to); err != nil {
			return err
		}
		if err := shopmodules.EnsureToken(root, id); err != nil {
			return err
		}
	}
	switch {
	case to == nil:
		entries = slices.Delete(entries, i, i+1)
	case i < 0:
		entries = append(entries, *to)
	default:
		entries[i] = *to
	}
	return shopmodules.Save(root, entries)
}

func (s *updateSupervisor) startAfterModule(ctx context.Context, active releasecontrol.Release, target string) error {
	if err := s.units.startServices(ctx, active, false, target); err != nil {
		return err
	}
	return s.units.proxy.Open(ctx, active.BinarySHA256)
}

func (s *updateSupervisor) rollbackModule(active releasecontrol.Release, job moduleJournal, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := s.units.stop(ctx); err != nil {
		return s.finishModule(job, releaseagent.Recovery, errors.Join(cause, err))
	}
	if err := s.changeModule(active, job.after(), job.Before, ""); err != nil {
		return s.finishModule(job, releaseagent.Recovery, errors.Join(cause, err))
	}
	if err := s.startAfterModule(ctx, active, ""); err != nil {
		return s.finishModule(job, releaseagent.Recovery, s.fenceRestart(errors.Join(cause, err)))
	}
	return s.finishModule(job, releaseagent.Failed, cause)
}

func (s *updateSupervisor) finishModule(job moduleJournal, phase string, cause error) error {
	job.Incompatible = errors.Is(cause, shopmodules.ErrContract)
	if cause != nil {
		fmt.Fprintln(os.Stderr, cause)
	}
	return s.recordModule(job, phase)
}

func (s *updateSupervisor) reconcileModule(ctx context.Context, state releasecontrol.State, job moduleJournal) error {
	fenced, err := releasecontrol.Fenced(s.root)
	if err != nil || fenced || state.Pending != nil || !matchesCurrent(s.root, state.Active) ||
		s.units.managedModules[job.Proposal.ID] == "" {
		return errors.New("completa il recupero del negozio prima di riconciliare il modulo")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := s.units.proxy.Close(ctx); err != nil {
		return err
	}
	if err := s.units.stop(ctx); err != nil {
		return err
	}
	if err := s.changeModule(state.Active, job.after(), job.Before, ""); err != nil {
		return err
	}
	if err := s.startAfterModule(ctx, state.Active, ""); err != nil {
		return s.fenceRestart(err)
	}
	return s.finishModule(job, releaseagent.Failed, nil)
}
