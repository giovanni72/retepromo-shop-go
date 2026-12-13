package releaseagent

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"

	"app/internal/releasefeed"
)

const (
	ModuleEnable  = "enable"
	ModuleDisable = "disable"
	ModuleRestart = "restart"
	ModuleRemove  = "remove"
	ModuleInstall = "install"
	ModuleUpdate  = "update"
)

type ModuleProposal struct {
	ID      string `json:"id"`
	Action  string `json:"action"`
	Digest  string `json:"digest"`
	Enabled bool   `json:"enabled"`
}

func (p ModuleProposal) ChangesPackage() bool {
	return p.Action == ModuleInstall || p.Action == ModuleUpdate
}

func (p ModuleProposal) Valid() bool {
	if len(p.ID) == 0 || len(p.ID) > 40 || !releasefeed.ValidDigest(p.Digest) {
		return false
	}
	switch p.Action {
	case ModuleEnable, ModuleRemove, ModuleInstall:
		return !p.Enabled
	case ModuleDisable, ModuleRestart:
		return p.Enabled
	case ModuleUpdate:
		return true
	default:
		return false
	}
}

type ModuleJob struct {
	Incompatible bool           `json:"incompatible,omitempty"`
	Proposal     ModuleProposal `json:"proposal"`
	Phase        string         `json:"phase"`
}

func (j ModuleJob) Busy() bool { return (Job{Phase: j.Phase}).Busy() }

func (j ModuleJob) Valid() bool {
	return j.Proposal.Valid() && (j.Busy() || j.Phase == Succeeded || j.Phase == Failed || j.Phase == Recovery)
}

type ModuleStatus struct {
	Managed    []string         `json:"managed"`
	Accepting  bool             `json:"accepting"`
	Job        *ModuleJob       `json:"job,omitempty"`
	Packages   bool             `json:"packages,omitempty"`
	Publishers *PublisherStatus `json:"publishers,omitempty"`
	Retry      *ModuleRetry     `json:"retry,omitempty"`
}

func ReadModuleStatus(ctx context.Context, socket string) (ModuleStatus, error) {
	response, err := talk(ctx, socket, http.MethodGet, "/module-operations", nil)
	if err != nil {
		return ModuleStatus{}, err
	}
	defer response.Body.Close()
	var status ModuleStatus
	if response.StatusCode != http.StatusOK || Decode(response.Body, &status) != nil ||
		(status.Job != nil && !status.Job.Valid()) || len(status.Managed) > 32 ||
		(status.Publishers != nil && !status.Publishers.valid()) ||
		(status.Retry != nil && (status.Job == nil || status.Job.Phase != Failed || !status.Retry.Valid())) {
		return ModuleStatus{}, ErrOffline
	}
	return status, nil
}

func (s ModuleStatus) Manages(id string) bool { return slices.Contains(s.Managed, id) }

func SubmitModule(ctx context.Context, socket string, proposal ModuleProposal) error {
	raw, err := json.Marshal(proposal)
	if err != nil {
		return err
	}
	response, err := talk(ctx, socket, http.MethodPost, "/module-operations", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return requestResult(response)
}
