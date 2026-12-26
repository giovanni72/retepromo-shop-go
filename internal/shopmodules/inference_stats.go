package shopmodules

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"time"
)

var (
	ErrInferenceAuth    = errors.New("authentication")
	ErrInferenceInvalid = errors.New("invalid_response")
	ErrInferenceBusy    = errors.New("busy")
	ErrInferenceConfig  = errors.New("configuration")
)

type InferenceStats struct {
	Since        time.Time         `json:"since"`
	Requests     uint64            `json:"requests"`
	Completed    uint64            `json:"completed"`
	Milliseconds uint64            `json:"milliseconds"`
	Input        uint64            `json:"input"`
	Output       uint64            `json:"output"`
	Running      int               `json:"running"`
	Waiting      int               `json:"waiting"`
	Failures     map[string]uint64 `json:"failures"`
	Last         string            `json:"last"`
}

func inferenceOutcome(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	for _, reason := range []error{ErrInferenceAuth, ErrInferenceInvalid, ErrInferenceBusy, ErrInferenceConfig} {
		if errors.Is(err, reason) {
			return reason.Error()
		}
	}
	return "unavailable"
}

func (q *inferenceQueue) record(scope string, start time.Time, out AIOutput, err error) {
	outcome := inferenceOutcome(err)
	if err != nil {
		slog.Warn("Inferenza AI non completata", "inference", scope, "reason", outcome)
	}
	q.Lock()
	defer q.Unlock()
	s := q.stats[scope]
	if s.Failures == nil {
		if len(q.stats) >= 4096 {
			var oldest string
			for id, entry := range q.stats {
				if oldest == "" || entry.Since.Before(q.stats[oldest].Since) {
					oldest = id
				}
			}
			delete(q.stats, oldest)
		}
		s.Since = start.UTC()
		s.Failures = map[string]uint64{}
	}
	s.Last = outcome
	s.Requests++
	s.Input += out.InputTokens
	s.Output += out.OutputTokens
	s.Milliseconds += uint64(time.Since(start).Milliseconds())
	if err == nil {
		s.Completed++
	} else {
		s.Failures[outcome]++
	}
	q.stats[scope] = s
}

func (q *inferenceQueue) snapshot(scope string) InferenceStats {
	q.Lock()
	defer q.Unlock()
	s := q.stats[scope]
	failures := make(map[string]uint64, len(s.Failures))
	for k, v := range s.Failures {
		failures[k] = v
	}
	s.Failures = failures
	if l := q.lanes[scope]; l != nil {
		s.Running = l.running
		s.Waiting = len(l.pending)
	}
	return s
}

func (c *AIClient) Stats(ctx context.Context, scope string) (InferenceStats, error) {
	var s InferenceStats
	if !ValidScope(scope) {
		return s, ErrAI
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err := c.call(ctx, "GET", "/stats?scope="+url.QueryEscape(scope), nil, &s)
	return s, err
}
