package releaseagent

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"app/internal/releasefeed"
)

type ModuleReadinessChange struct {
	ID           string `json:"id"`
	Digest       string `json:"digest"`
	Installation string `json:"installation"`
	Required     *bool  `json:"required"`
}

func (c ModuleReadinessChange) Valid() bool {
	return c.ID != "" && len(c.ID) <= 40 && releasefeed.ValidDigest(c.Digest) &&
		releasefeed.ValidDigest(c.Installation) && c.Required != nil
}

func UpdateModuleReadiness(ctx context.Context, socket string, change ModuleReadinessChange) error {
	data, err := json.Marshal(change)
	if err != nil {
		return err
	}
	response, err := talk(ctx, socket, http.MethodPut, "/module-readiness", bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusConflict:
		return ErrConflict
	default:
		return ErrOffline
	}
}
