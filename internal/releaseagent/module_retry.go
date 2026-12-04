package releaseagent

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"app/internal/releasefeed"
)

type ModuleRetry struct {
	Attempt string `json:"attempt"`
}

func (r ModuleRetry) Valid() bool {
	return releasefeed.ValidDigest(r.Attempt)
}

func RetryModule(ctx context.Context, socket string, retry ModuleRetry) error {
	raw, err := json.Marshal(retry)
	if err != nil {
		return err
	}
	response, err := talk(ctx, socket, http.MethodPost, "/module-operations/retry", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return requestResult(response)
}
