package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"time"

	"app/internal/releaseagent"
	"app/internal/releasefeed"
	"app/internal/shopmodules"
)

const (
	modulePublishersEnv = "SHOP_MODULE_PUBLISHERS_DIR"
	modulePreviewFile   = "module-preview.json"
	modulePreviewBundle = "module-preview.rpmodule"
)

type modulePreviewRecord struct {
	releaseagent.PackagePreview
	Owner   string             `json:"owner"`
	Expires time.Time          `json:"expires"`
	Before  *shopmodules.Entry `json:"before,omitempty"`
}

func (s *updateSupervisor) trustsPublisher(fingerprint string) bool {
	publishers, err := s.modulePublishers()
	return err == nil && publishers.keys[fingerprint] != nil
}

func (s *updateSupervisor) previewModulePackage(w http.ResponseWriter, request *http.Request) {
	owner := request.Header.Get(releaseagent.ModuleOwnerHeader)
	if !releasefeed.ValidDigest(owner) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mutex.Lock()
	accepting := s.accepting()
	s.mutex.Unlock()
	if !accepting || !s.moduleUpload.TryLock() {
		w.WriteHeader(http.StatusConflict)
		return
	}
	defer s.moduleUpload.Unlock()
	publishers, err := s.modulePublishers()
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	deadline := time.Now().Add(35 * time.Second)
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, request.Body, shopmodules.MaxPackageBytes)
	defer body.Close()

	file, err := os.CreateTemp(s.root, ".module-upload-")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer os.Remove(file.Name())
	info, err := shopmodules.VerifySigned(io.TeeReader(body, file), io.Discard, "", publishers.signers())
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil || info.OS != runtime.GOOS || info.Arch != runtime.GOARCH {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if !s.accepting() || s.units.managedModules[info.ID] == "" || !s.trustsPublisher(info.Signer) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	before, err := s.packageEntry(info.ID)
	if err != nil || (before != nil && releasefeed.CompareVersion(info.Version, before.Version) <= 0) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	record, err := newPackagePreview(info, before, owner, time.Now())
	if err == nil {
		err = os.Rename(file.Name(), filepath.Join(s.root, modulePreviewBundle))
	}
	if err == nil {
		err = writeOperationJournal(s.root, modulePreviewFile, record)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(record.PackagePreview)
}

func newPackagePreview(info shopmodules.Verified, before *shopmodules.Entry, owner string, now time.Time) (modulePreviewRecord, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return modulePreviewRecord{}, err
	}
	preview := releaseagent.PackagePreview{
		Token: hex.EncodeToString(token[:]), Version: info.Version, Signer: info.Signer,
		Platform: info.OS + "/" + info.Arch,
		Proposal: releaseagent.ModuleProposal{ID: info.ID, Action: releaseagent.ModuleInstall, Digest: info.Digest},
	}
	if before != nil {
		preview.CurrentVersion = before.Version
		preview.Proposal.Action = releaseagent.ModuleUpdate
		preview.Proposal.Enabled = before.Enabled
	}
	return modulePreviewRecord{PackagePreview: preview, Owner: owner, Before: before, Expires: now.Add(20 * time.Minute)}, nil
}

func (s *updateSupervisor) packageEntry(id string) (*shopmodules.Entry, error) {
	entries, err := shopmodules.Load(s.units.moduleRoot)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(entries, func(entry shopmodules.Entry) bool { return entry.ID == id })
	if i < 0 {
		return nil, nil
	}
	return &entries[i], nil
}

func (s *updateSupervisor) readPackagePreview() (modulePreviewRecord, error) {
	raw, err := shopmodules.ReadPrivate(filepath.Join(s.root, modulePreviewFile), 4096)
	if err != nil {
		return modulePreviewRecord{}, err
	}
	var record modulePreviewRecord
	if releaseagent.Decode(bytes.NewReader(raw), &record) != nil || !record.Valid() || !releasefeed.ValidDigest(record.Owner) ||
		!validPackageBefore(record.PackagePreview, record.Before) {
		return modulePreviewRecord{}, errors.New("anteprima del pacchetto non valida")
	}
	return record, nil
}

func validPackageBefore(p releaseagent.PackagePreview, before *shopmodules.Entry) bool {
	if p.Proposal.Action == releaseagent.ModuleInstall {
		return before == nil
	}
	return before != nil && before.ID == p.Proposal.ID && before.Version == p.CurrentVersion &&
		before.Enabled == p.Proposal.Enabled && releasefeed.ValidDigest(before.Digest) && before.Digest != p.Proposal.Digest
}

func (s *updateSupervisor) approveModulePackage(w http.ResponseWriter, request *http.Request) {
	var approval releaseagent.PackageApproval
	if releaseagent.Decode(request.Body, &approval) != nil || !approval.Valid() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	preview, err := s.readPackagePreview()
	if err != nil || preview.Owner != approval.Owner || preview.Token != approval.Token {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if s.moduleJob != nil && s.moduleJob.Busy() && s.moduleJob.Package != nil && *s.moduleJob.Package == preview.PackagePreview {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if !s.accepting() || !preview.Expires.After(time.Now()) || s.units.managedModules[preview.Proposal.ID] == "" {
		w.WriteHeader(http.StatusConflict)
		return
	}
	before, err := s.packageEntry(preview.Proposal.ID)
	if err != nil || !reflect.DeepEqual(before, preview.Before) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if !s.trustsPublisher(preview.Signer) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if err := s.pinModuleArchive(preview.PackagePreview); err != nil {
		fmt.Fprintln(os.Stderr, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	job := moduleJournal{ModuleJob: releaseagent.ModuleJob{Proposal: preview.Proposal, Phase: releaseagent.Queued},
		Before: before, Package: &preview.PackagePreview, Pinned: true}
	s.queueModule(w, job)
}

func (s *updateSupervisor) stageApprovedPackage(job moduleJournal) (string, error) {
	active, err := s.packageEntry(job.Proposal.ID)
	if err != nil || !reflect.DeepEqual(active, job.Before) {
		return "", errors.New("il modulo è cambiato dopo l’anteprima")
	}
	publishers, err := s.modulePublishers()
	if err != nil {
		return "", err
	}
	file, err := s.openApprovedPackage(job)
	if err != nil {
		return "", err
	}
	defer file.Close()
	stage, info, err := shopmodules.StagePackage(s.units.moduleRoot, file, job.Proposal.Digest, publishers.signers())
	if err != nil {
		return "", err
	}
	if info.Signer != job.Package.Signer || info.ID != job.Proposal.ID || info.Version != job.Package.Version {
		_ = os.RemoveAll(stage)
		return "", errors.New("il pacchetto non coincide con l’anteprima approvata")
	}
	if err := s.checkApprovedPackage(stage, info, *job.after()); err != nil {
		_ = os.RemoveAll(stage)
		return "", err
	}
	return stage, nil
}

func (s *updateSupervisor) checkApprovedPackage(stage string, info shopmodules.Verified, entry shopmodules.Entry) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if !s.trustsPublisher(info.Signer) {
		return errors.New("il firmatario è stato revocato prima della verifica del modulo")
	}
	return shopmodules.CheckPackage(stage, info, entry)
}
