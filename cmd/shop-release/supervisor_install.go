package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
)

func (s *updateSupervisor) install(ctx context.Context, proposal releaseagent.Proposal) (string, error) {
	if err := s.record(proposal, releaseagent.Preparing); err != nil {
		return releaseagent.Failed, err
	}
	previous, err := releasecontrol.Load(s.root)
	fenced, fenceErr := releasecontrol.Fenced(s.root)
	if err != nil || fenceErr != nil || fenced || previous.Pending != nil || !newerProposal(proposal, previous.Active) {
		return releaseagent.Failed, errors.New("la release di partenza è cambiata")
	}
	files, err := os.MkdirTemp(s.root, ".update-input-")
	if err != nil {
		return releaseagent.Failed, err
	}
	defer os.RemoveAll(files)
	request, err := s.prepare(ctx, files, proposal, previous)
	if err != nil {
		return releaseagent.Failed, err
	}
	if err := s.record(proposal, releaseagent.Stopping); err != nil {
		return releaseagent.Failed, err
	}
	if err := s.units.proxy.Close(ctx); err != nil {
		return releaseagent.Recovery, err
	}
	if err := s.units.stop(ctx); err != nil {
		return releaseagent.Recovery, err
	}
	if err := s.record(proposal, releaseagent.Activating); err != nil {
		return releaseagent.Recovery, err
	}
	if err := request.apply(ctx, "activate"); err != nil {
		return s.resumePrevious(ctx, proposal, previous.Active, err)
	}
	if err := s.record(proposal, releaseagent.Starting); err != nil {
		return releaseagent.Recovery, err
	}
	active, err := releasecontrol.Load(s.root)
	if err != nil || active.Active.FeedSHA256 != proposal.Digest {
		return releaseagent.Recovery, errors.New("il registro non conferma la release selezionata")
	}
	if err := s.startAfterUpdate(ctx, active.Active); err != nil {
		return releaseagent.Recovery, s.fenceRestart(err)
	}
	return releaseagent.Succeeded, nil
}

func (s *updateSupervisor) prepare(ctx context.Context, files string, proposal releaseagent.Proposal, previous releasecontrol.State) (activation, error) {
	spec, err := readDeploymentEnv(s.env)
	if err != nil || spec.digest != previous.ConfigSHA256 || s.units.host != probeHost(spec.values["APP_URL"]) {
		return activation{}, errors.New("configurazione di deploy cambiata")
	}
	proxy, err := loadProxy(spec, s.root)
	if err != nil || !s.units.proxy.Matches(proxy) {
		return activation{}, errors.New("configurazione del reverse proxy cambiata")
	}
	public, err := releasefeed.ReadPublicKey(s.keyPath)
	if err != nil {
		return activation{}, err
	}
	approved := func() ([]byte, releasefeed.Verified, error) {
		raw, err := releasefeed.Fetch(ctx, s.feed, nil)
		if err != nil {
			return nil, releasefeed.Verified{}, err
		}
		distribution, err := releasefeed.Verify(raw, s.channel, public)
		if err != nil || distribution.Digest != proposal.Digest || distribution.Sequence != proposal.Sequence || distribution.Version != proposal.Version {
			return nil, releasefeed.Verified{}, errors.New("la proposta firmata è cambiata dopo la richiesta")
		}
		return raw, distribution, nil
	}
	raw, distribution, err := approved()
	if err != nil {
		return activation{}, err
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH
	artifact, ok := distribution.Find(platform)
	if !ok {
		return activation{}, errors.New("distribuzione priva del pacchetto della piattaforma")
	}
	releases := filepath.Join(s.root, "releases")
	candidate := filepath.Join(releases, distribution.Version+"-"+runtime.GOOS+"-"+runtime.GOARCH+"-"+artifact.ManifestSHA256[:16])
	if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
		archive := filepath.Join(files, artifact.Asset)
		if err := downloadBundle(ctx, s.feed, artifact, archive, nil); err != nil {
			return activation{}, err
		}
		if err := stageRelease(archive, releases, public, &distribution); err != nil {
			return activation{}, err
		}
	} else if err != nil {
		return activation{}, err
	}
	feedFile := filepath.Join(files, "distribution.json")
	if err := os.WriteFile(feedFile, raw, 0o600); err != nil {
		return activation{}, err
	}
	request := activation{root: s.root, candidate: candidate, env: s.env, keyPath: s.keyPath, feed: feedFile, expected: proposal.Digest, channel: s.channel}
	selected, err := request.selection(public)
	if err != nil {
		return activation{}, err
	}
	if err := request.checkActive(previous, selected, spec, public); err != nil {
		return activation{}, err
	}
	if err := spec.checkBackup(ctx, s.root); err != nil {
		return activation{}, err
	}
	if err := s.units.ready(ctx, previous.Active); err != nil {
		return activation{}, err
	}
	if err := s.units.proxy.Verify(ctx, previous.Active.BinarySHA256); err != nil {
		return activation{}, err
	}
	if _, _, err := approved(); err != nil {
		return activation{}, err
	}
	return request, nil
}

func downloadBundle(ctx context.Context, feed *url.URL, artifact releasefeed.Artifact, path string, transport http.RoundTripper) error {
	asset := feed.ResolveReference(&url.URL{Path: artifact.Asset})
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.String(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept-Encoding", "identity")
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return errors.New("download del pacchetto non riuscito")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || (response.ContentLength >= 0 && response.ContentLength != artifact.Size) {
		return errors.New("download del pacchetto con esito o dimensione inattesi")
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, digest), io.LimitReader(response.Body, artifact.Size+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if size != artifact.Size || hex.EncodeToString(digest.Sum(nil)) != artifact.SHA256 {
		return errors.New("dimensione o impronta del pacchetto diversa dalla distribuzione firmata")
	}
	return nil
}

func (s *updateSupervisor) resumePrevious(ctx context.Context, proposal releaseagent.Proposal, previous releasecontrol.Release, cause error) (string, error) {
	state, err := releasecontrol.Load(s.root)
	if err != nil || state.Active != previous || !matchesCurrent(s.root, previous) {
		return releaseagent.Recovery, cause
	}
	if state.Pending != nil {
		if state.Pending.Phase != releasecontrol.Preflight && state.Pending.Phase != releasecontrol.BackedUp {
			return releaseagent.Recovery, cause
		}
		if err := cancelActivation(s.root); err != nil {
			return releaseagent.Recovery, errors.Join(cause, err)
		}
	}
	fenced, err := releasecontrol.Fenced(s.root)
	if err != nil || fenced {
		return releaseagent.Recovery, cause
	}
	if err := s.record(proposal, releaseagent.Starting); err != nil {
		return releaseagent.Recovery, errors.Join(cause, err)
	}
	if err := s.startAfterUpdate(ctx, previous); err != nil {
		return releaseagent.Recovery, errors.Join(cause, s.fenceRestart(err))
	}
	return releaseagent.Failed, cause
}

func (s *updateSupervisor) startAfterUpdate(ctx context.Context, active releasecontrol.Release) error {
	if err := s.units.start(ctx, active); err != nil {
		return err
	}
	return s.units.proxy.Open(ctx, active.BinarySHA256)
}

func (s *updateSupervisor) fenceRestart(cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	gate, stop := context.WithTimeout(ctx, 8*time.Second)
	cause = errors.Join(cause, s.units.proxy.Close(gate))
	stop()
	if err := s.units.stop(ctx); err != nil {
		return errors.Join(cause, err)
	}
	lock, err := releasecontrol.Acquire(s.root, true, false)
	if err != nil {
		return errors.Join(cause, err)
	}
	defer lock.Close()
	if err := releasecontrol.Fence(s.root); err != nil {
		return fmt.Errorf("arresto eseguito, registrazione del blocco non riuscita: %w", errors.Join(cause, err))
	}
	return cause
}
