package releaseagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"app/internal/releasefeed"
)

const ModuleOwnerHeader = "X-RetePromo-Preview-Owner"

var ErrPackageRejected = errors.New("firma del pacchetto assente o non valida per questo server")

type PackagePreview struct {
	Token          string         `json:"token"`
	Proposal       ModuleProposal `json:"proposal"`
	Version        string         `json:"version"`
	CurrentVersion string         `json:"current_version,omitempty"`
	Platform       string         `json:"platform"`
	Signer         string         `json:"signer_sha256"`
}

func (p PackagePreview) Valid() bool {
	update := p.Proposal.Action == ModuleUpdate
	return p.Proposal.Valid() && p.Proposal.ChangesPackage() && releasefeed.ValidDigest(p.Token) &&
		releasefeed.ValidDigest(p.Signer) && releasefeed.ValidVersion(p.Version) &&
		((update && releasefeed.ValidVersion(p.CurrentVersion) && releasefeed.CompareVersion(p.Version, p.CurrentVersion) > 0) ||
			(!update && p.CurrentVersion == "")) &&
		(p.Platform == "linux/arm64" || p.Platform == "linux/amd64" || p.Platform == "darwin/arm64" || p.Platform == "darwin/amd64")
}

type PackageApproval struct {
	Token string `json:"token"`
	Owner string `json:"owner"`
}

func (a PackageApproval) Valid() bool {
	return releasefeed.ValidDigest(a.Token) && releasefeed.ValidDigest(a.Owner)
}

func PreviewModulePackage(ctx context.Context, socket, owner string, archive io.Reader) (PackagePreview, error) {
	header := http.Header{"Content-Type": {"application/octet-stream"}, ModuleOwnerHeader: {owner}}
	response, err := talkWith(ctx, socket, http.MethodPost, "/module-packages/preview", archive, 40*time.Second, header)
	if err != nil {
		return PackagePreview{}, err
	}
	defer response.Body.Close()
	var preview PackagePreview
	switch response.StatusCode {
	case http.StatusOK:
		if Decode(response.Body, &preview) == nil && preview.Valid() {
			return preview, nil
		}
	case http.StatusUnprocessableEntity, http.StatusRequestEntityTooLarge:
		return PackagePreview{}, ErrPackageRejected
	case http.StatusConflict:
		return PackagePreview{}, ErrConflict
	}
	return PackagePreview{}, ErrOffline
}

func ApproveModulePackage(ctx context.Context, socket string, approval PackageApproval) error {
	raw, err := json.Marshal(approval)
	if err != nil {
		return err
	}
	response, err := talk(ctx, socket, http.MethodPost, "/module-packages/approval", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return requestResult(response)
}

func requestResult(response *http.Response) error {
	switch response.StatusCode {
	case http.StatusAccepted:
		return nil
	case http.StatusConflict:
		return ErrConflict
	default:
		return ErrOffline
	}
}
