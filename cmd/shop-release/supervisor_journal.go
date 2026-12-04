package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasecontrol"
)

func (s *updateSupervisor) record(proposal releaseagent.Proposal, phase string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.writeJob(releaseagent.Job{Proposal: proposal, Phase: phase})
}

func (s *updateSupervisor) writeJob(job releaseagent.Job) error {
	if err := writeOperationJournal(s.root, releaseagent.JobFile, job); err != nil {
		return err
	}
	s.job = &job
	return nil
}

func writeOperationJournal(root, name string, job any) error {
	file, err := os.CreateTemp(root, ".operation-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(job)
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

func (s *updateSupervisor) reconcile(ctx context.Context, state releasecontrol.State) error {
	if s.job == nil || s.job.Phase != releaseagent.Recovery {
		return errors.New("nessuna richiesta da riconciliare")
	}
	fenced, err := releasecontrol.Fenced(s.root)
	if err != nil || fenced || state.Pending != nil || !matchesCurrent(s.root, state.Active) {
		return errors.New("completa il recupero dell’attivazione prima di riconciliare la richiesta")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := s.units.proxy.Close(ctx); err != nil {
		return err
	}
	proposal := s.job.Proposal
	if err := s.record(proposal, releaseagent.Starting); err != nil {
		return err
	}
	if err := s.startAfterUpdate(ctx, state.Active); err != nil {
		return errors.Join(s.fenceRestart(err), s.record(proposal, releaseagent.Recovery))
	}
	phase := releaseagent.Failed
	if state.Active.FeedSHA256 == proposal.Digest {
		phase = releaseagent.Succeeded
	}
	return s.record(proposal, phase)
}

func (s *updateSupervisor) work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		}
		if ctx.Err() != nil {
			return
		}
		s.mutex.Lock()
		job, module := s.job, s.moduleJob
		s.mutex.Unlock()
		if module != nil && (module.Phase == releaseagent.Queued || module.Phase == releaseagent.Preparing) {
			attempt, cancel := context.WithTimeout(ctx, s.timeout)
			err := s.applyModuleOperation(attempt, *module)
			cancel()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			continue
		}
		if job == nil || (job.Phase != releaseagent.Queued && job.Phase != releaseagent.Preparing) {
			continue
		}
		attempt, cancel := context.WithTimeout(ctx, s.timeout)
		phase, err := s.install(attempt, job.Proposal)
		cancel()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if writeErr := s.record(job.Proposal, phase); writeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr)
			return
		}
	}
}
