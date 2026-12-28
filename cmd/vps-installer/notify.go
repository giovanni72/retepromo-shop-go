package main

import (
	"app/internal/vps"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"
)

func alert(h vps.Health) string {
	switch {
	case !h.Reachable:
		return "offline"
	case h.RepositoryError || !h.PolicyChecked && (h.Registry == nil || time.Since(*h.Registry) > 2*time.Hour):
		return "backup"
	case h.Internal == nil || time.Until(*h.Internal) < 15*24*time.Hour || h.Domain != "" && (h.Expires == nil || time.Until(*h.Expires) < 24*time.Hour):
		return "tls"
	}
	return "ok"
}
func notify(ctx context.Context, id, state string, client *http.Client, issues ...string) bool {
	endpoint := os.Getenv("VPS_ALERT_URL")
	if !strings.HasPrefix(endpoint, "https://") {
		return false
	}
	b, _ := json.Marshal(map[string]any{"node": id, "status": state, "issues": issues})
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(b))
	if e != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode >= 200 && res.StatusCode < 300
}
