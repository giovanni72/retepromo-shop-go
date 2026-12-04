package releaseagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"app/internal/releasefeed"
)

const (
	JobFile    = "update-request.json"
	Queued     = "queued"
	Preparing  = "preparing"
	Stopping   = "stopping"
	Activating = "activating"
	Starting   = "starting"
	Succeeded  = "succeeded"
	Failed     = "failed"
	Recovery   = "recovery"
)

var (
	ErrOffline  = errors.New("supervisore aggiornamenti non raggiungibile")
	ErrConflict = errors.New("richiesta incompatibile con lo stato dell’aggiornamento")
)

type Proposal struct {
	Version  string `json:"version"`
	Sequence int64  `json:"sequence"`
	Digest   string `json:"digest"`
}

func (proposal Proposal) Valid() bool {
	return releasefeed.ValidVersion(proposal.Version) && releasefeed.ValidDigest(proposal.Digest) &&
		proposal.Sequence > 0 && proposal.Sequence <= 1<<53-1
}

type Job struct {
	Proposal Proposal `json:"proposal"`
	Phase    string   `json:"phase"`
}

func (job Job) Busy() bool {
	switch job.Phase {
	case Queued, Preparing, Stopping, Activating, Starting:
		return true
	}
	return false
}

func (job Job) Valid() bool {
	return job.Proposal.Valid() && (job.Busy() || job.Phase == Succeeded || job.Phase == Failed || job.Phase == Recovery)
}

type Status struct {
	Accepting bool `json:"accepting"`
	Job       *Job `json:"job,omitempty"`
}

func ReadJob(root string) (*Job, error) {
	name := filepath.Join(root, JobFile)
	info, err := os.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("registro delle richieste non disponibile o con permessi incompatibili")
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var job Job
	if Decode(file, &job) != nil || !job.Valid() {
		return nil, errors.New("registro delle richieste non valido")
	}
	return &job, nil
}

func ReadStatus(ctx context.Context, socket string) (Status, error) {
	response, err := talk(ctx, socket, http.MethodGet, "/status", nil)
	if err != nil {
		return Status{}, err
	}
	defer response.Body.Close()
	var status Status
	if response.StatusCode != http.StatusOK || Decode(response.Body, &status) != nil || (status.Job != nil && !status.Job.Valid()) {
		return Status{}, ErrOffline
	}
	return status, nil
}

func Submit(ctx context.Context, socket string, proposal Proposal) error {
	raw, err := json.Marshal(proposal)
	if err != nil {
		return err
	}
	response, err := talk(ctx, socket, http.MethodPost, "/requests", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusAccepted:
		return nil
	case http.StatusConflict:
		return ErrConflict
	default:
		return ErrOffline
	}
}

func Decode(reader io.Reader, value any) error {
	const limit = 4096
	raw, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil || len(raw) > limit {
		return errors.New("messaggio del supervisore troppo grande o illeggibile")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("dati oltre il messaggio del supervisore")
	}
	return nil
}

func talk(ctx context.Context, socket, method, route string, body io.Reader) (*http.Response, error) {
	return talkWith(ctx, socket, method, route, body, 3*time.Second, nil)
}

func talkWith(ctx context.Context, socket, method, route string, body io.Reader, timeout time.Duration, headers http.Header) (*http.Response, error) {
	if !filepath.IsAbs(socket) {
		return nil, ErrOffline
	}
	info, err := os.Lstat(socket)
	if err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm()&0o007 != 0 {
		return nil, ErrOffline
	}
	dialer := net.Dialer{Timeout: time.Second}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		}}}
	request, err := http.NewRequestWithContext(ctx, method, "http://supervisor"+route, body)
	if err != nil {
		return nil, ErrOffline
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, values := range headers {
		request.Header[name] = values
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, ErrOffline
	}
	return response, nil
}
