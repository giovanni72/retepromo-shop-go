package releaseagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"app/internal/releasefeed"
)

const PublisherLimit = 32

var ErrPublisherKey = errors.New("chiave pubblica del firmatario non valida")

type PublisherStatus struct {
	Fingerprints []string `json:"fingerprints"`
	Editable     bool     `json:"editable"`
}

func (s PublisherStatus) valid() bool {
	if len(s.Fingerprints) > PublisherLimit {
		return false
	}
	for _, fingerprint := range s.Fingerprints {
		if !releasefeed.ValidDigest(fingerprint) {
			return false
		}
	}
	return true
}

type PublisherKey struct {
	PublicKey string `json:"public_key"`
}

type PublisherFingerprint struct {
	Fingerprint string `json:"fingerprint"`
}

func TrustPublisher(ctx context.Context, socket string, value PublisherKey) error {
	return changePublisher(ctx, socket, http.MethodPost, value)
}

func RevokePublisher(ctx context.Context, socket string, value PublisherFingerprint) error {
	return changePublisher(ctx, socket, http.MethodDelete, value)
}

func changePublisher(ctx context.Context, socket, method string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	response, err := talk(ctx, socket, method, "/module-publishers", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusBadRequest:
		return ErrPublisherKey
	case http.StatusConflict:
		return ErrConflict
	default:
		return ErrOffline
	}
}
