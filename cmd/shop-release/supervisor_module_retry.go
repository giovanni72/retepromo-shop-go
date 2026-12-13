package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

const approvedModulesDirectory = "module-approved"
const approvedModuleSuffix = ".rpmodule"

func (j moduleJournal) attemptID() string {
	if j.Attempt != "" {
		return j.Attempt
	}
	data, _ := json.Marshal(j)
	return shopmodules.Digest(data)
}

func (s *updateSupervisor) retryModule(w http.ResponseWriter, r *http.Request) {
	var request releaseagent.ModuleRetry
	if releaseagent.Decode(r.Body, &request) != nil || !request.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	job := s.moduleJob
	if job != nil && job.Busy() && job.RetryOf == request.Attempt {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if job == nil || job.attemptID() != request.Attempt || !s.accepting() || !s.moduleCanRetry(*job) {
		w.WriteHeader(http.StatusConflict)
		return
	}

	next := *job
	if next.Package != nil && !next.Pinned {
		if err := s.pinModuleArchive(*next.Package); err != nil {
			fmt.Fprintln(os.Stderr, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		next.Pinned = true
	}
	next.Incompatible = false
	next.Phase, next.Attempt, next.RetryOf = releaseagent.Queued, "", request.Attempt
	s.queueModule(w, next)
}

func (s *updateSupervisor) moduleCanRetry(job moduleJournal) bool {
	if job.Phase != releaseagent.Failed || s.units.managedModules[job.Proposal.ID] == "" ||
		(job.Before == nil && job.Package == nil) {
		return false
	}
	active, err := s.packageEntry(job.Proposal.ID)
	if err != nil || !reflect.DeepEqual(active, job.Before) {
		return false
	}
	if job.Package == nil {
		return true
	}
	if !s.trustsPublisher(job.Package.Signer) {
		return false
	}
	file, err := s.openApprovedPackage(job)
	if err != nil {
		return false
	}
	file.Close()
	return true
}

func (s *updateSupervisor) approvedModulePath(token string) string {
	return filepath.Join(s.root, approvedModulesDirectory, token+approvedModuleSuffix)
}

func (s *updateSupervisor) pinModuleArchive(preview releaseagent.PackagePreview) error {
	source := filepath.Join(s.root, modulePreviewBundle)
	file, err := shopmodules.OpenPrivate(source, shopmodules.MaxPackageBytes)
	if err != nil {
		return err
	}
	file.Close()

	directory := filepath.Join(s.root, approvedModulesDirectory)
	if err := os.Mkdir(directory, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := checkApprovedModuleDirectory(directory); err != nil {
		return err
	}
	target := s.approvedModulePath(preview.Token)
	if err := os.Link(source, target); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return diskatomic.SyncDir(directory)
}

func (s *updateSupervisor) openApprovedPackage(job moduleJournal) (*os.File, error) {
	if job.Pinned {
		path := s.approvedModulePath(job.Package.Token)
		if err := checkApprovedModuleDirectory(filepath.Dir(path)); err != nil {
			return nil, err
		}
		return shopmodules.OpenPrivate(path, shopmodules.MaxPackageBytes)
	}
	// Queued operations from before archive pinning still use their original preview.
	approved, err := s.readPackagePreview()
	if err != nil || approved.PackagePreview != *job.Package || !reflect.DeepEqual(approved.Before, job.Before) {
		return nil, errors.New("l’anteprima del pacchetto è cambiata dopo la conferma")
	}
	return shopmodules.OpenPrivate(filepath.Join(s.root, modulePreviewBundle), shopmodules.MaxPackageBytes)
}

func (s *updateSupervisor) pruneApprovedArchives() {
	keep := ""
	if job := s.moduleJob; job != nil && job.Pinned && job.Phase != releaseagent.Succeeded {
		keep = job.Package.Token
	}
	directory := filepath.Join(s.root, approvedModulesDirectory)
	if err := checkApprovedModuleDirectory(directory); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, err)
		}
		return
	}
	files, err := os.ReadDir(directory)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	for _, file := range files {
		token, suffix := strings.CutSuffix(file.Name(), approvedModuleSuffix)
		if suffix && releasefeed.ValidDigest(token) && token != keep && file.Type().IsRegular() {
			if err := os.Remove(filepath.Join(directory, file.Name())); err != nil && !errors.Is(err, os.ErrNotExist) {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
}

func checkApprovedModuleDirectory(directory string) error {
	info, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 {
		return errors.New("directory privata dei pacchetti approvati non valida")
	}
	return nil
}
