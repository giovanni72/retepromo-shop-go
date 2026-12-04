package appupdates

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/buildidentity"
	"app/internal/releaseagent"
	"app/internal/releasefeed"
)

var (
	checks          = db.Table("application_release_feed_checks")
	ErrUnconfigured = errors.New("aggiornamenti non configurati")
	ErrStale        = errors.New("il candidato visualizzato non corrisponde al catalogo corrente")
)

type Catalog struct {
	URL       string
	KeyFile   string
	Channel   string
	Transport http.RoundTripper
	Socket    string
}

func New(env *config.Env) Catalog {
	return Catalog{URL: env.String("RELEASE_FEED_URL", ""), KeyFile: env.String("RELEASE_PUBLIC_KEY", ""),
		Channel: env.String("RELEASE_CHANNEL", releasefeed.Stable), Socket: env.String("RELEASE_UPDATE_SOCKET", "")}
}

type View struct {
	State            string                 `json:"state"`
	Channel          string                 `json:"channel"`
	Platform         string                 `json:"platform"`
	InstalledVersion string                 `json:"installed_version,omitempty"`
	CatalogVersion   string                 `json:"catalog_version,omitempty"`
	Sequence         int64                  `json:"sequence,omitempty"`
	CheckedAt        *time.Time             `json:"checked_at,omitempty"`
	Approval         *releaseagent.Proposal `json:"approval,omitempty"`
	Job              *releaseagent.Job      `json:"job,omitempty"`
}

type checkedFeed struct {
	Sequence  int64
	Digest    string
	Feed      string
	CheckedAt time.Time
}

type verifiedSource struct {
	address *url.URL
	public  ed25519.PublicKey
	id      string
}

func (c Catalog) Status(ctx context.Context) (View, error) {
	view := View{State: "unchecked", Channel: c.Channel, Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if c.URL == "" && c.KeyFile == "" {
		view.State = "disabled"
		return view, nil
	}
	source, err := c.source()
	if err != nil {
		view.State = "unconfigured"
		return view, nil
	}
	running, err := buildidentity.Current()
	var installed releasefeed.Installation
	if err == nil {
		installed = releasefeed.Installed(config.Root(), source.public, running)
		view.InstalledVersion = installed.Version
	}
	checked, err := checks.WhereEq("source_key", source.id).First[checkedFeed](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	distribution, err := releasefeed.Verify([]byte(checked.Feed), c.Channel, source.public)
	if err != nil || distribution.Sequence != checked.Sequence || distribution.Digest != checked.Digest {
		view.State = "invalid"
		return view, nil
	}
	view.CheckedAt, view.CatalogVersion, view.Sequence = &checked.CheckedAt, distribution.Version, distribution.Sequence
	artifact, found := distribution.Find(view.Platform)
	switch {
	case !found:
		view.State = "unsupported"
	case artifact.ManifestSHA256 == installed.ManifestSHA256 && artifact.BinarySHA256 == running.SHA256 && installed.Version == distribution.Version:
		view.State = "current"
	case view.InstalledVersion != "" && releasefeed.CompareVersion(distribution.Version, view.InstalledVersion) <= 0:
		view.State = "older"
	default:
		view.State = "available"
	}
	if c.Socket != "" && view.InstalledVersion != "" {
		status, err := releaseagent.ReadStatus(ctx, c.Socket)
		if err == nil {
			view.Job = status.Job
			if view.State == "available" && status.Accepting {
				view.Approval = &releaseagent.Proposal{Version: distribution.Version, Sequence: distribution.Sequence, Digest: distribution.Digest}
			}
		}
	}
	return view, nil
}

func (c Catalog) Approve(ctx context.Context, approval releaseagent.Proposal) error {
	view, err := c.Status(ctx)
	if err != nil {
		return err
	}
	if view.Approval == nil || *view.Approval != approval {
		return ErrStale
	}
	return releaseagent.Submit(ctx, c.Socket, approval)
}

func (c Catalog) Refresh(ctx context.Context) error {
	source, err := c.source()
	if err != nil {
		return err
	}
	raw, err := releasefeed.Fetch(ctx, source.address, c.Transport)
	if err != nil {
		return err
	}
	distribution, err := releasefeed.Verify(raw, c.Channel, source.public)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"sequence": distribution.Sequence, "digest": distribution.Digest,
			"feed": string(raw), "checked_at": date.Now(ctx).UTC()}
		row := checks.WhereEq("source_key", source.id)
		insert := db.Values{"source_key": source.id}
		for key, value := range values {
			insert[key] = value
		}
		inserted, err := checks.InsertOrIgnore(ctx, insert)
		if err != nil || inserted == 1 {
			return err
		}
		previous, err := row.LockForUpdate().First[checkedFeed](ctx)
		if err != nil {
			return err
		}
		if err := distribution.Advance(previous.Sequence, previous.Digest); err != nil {
			return err
		}
		_, err = row.Update(ctx, values)
		return err
	})
}

func (c Catalog) source() (verifiedSource, error) {
	address, err := releasefeed.FeedURL(c.URL)
	if err != nil || c.KeyFile == "" || !releasefeed.ValidChannel(c.Channel) {
		return verifiedSource{}, ErrUnconfigured
	}
	public, err := releasefeed.ReadPublicKey(c.KeyFile)
	if err != nil {
		return verifiedSource{}, ErrUnconfigured
	}
	// Mirrors of the same signing key and channel share a sequence watermark.
	sum := sha256.Sum256(append([]byte(c.Channel+"\x00"), public...))
	return verifiedSource{address: address, public: public, id: hex.EncodeToString(sum[:])}, nil
}
