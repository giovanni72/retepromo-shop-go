package shops

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"app/internal/storagebox"
)

// Called with exclusive local access, after a successful repository check.
func forgetIncomplete(ctx context.Context, v vault, now time.Time) error {
	raw, e := v.Command(ctx, "snapshots", "--host", v.Node, "--tag", "rp-v1,pending", "--json").Output()
	if e != nil {
		return e
	}
	var points []struct {
		ID, Hostname string
		Time         time.Time
		Tags         []string
	}
	if json.Unmarshal(raw, &points) != nil {
		return ErrBackup
	}
	for _, p := range points {
		if !storagebox.ID.MatchString(p.ID) || p.Hostname != v.Node || p.Time.IsZero() || !slices.Contains(p.Tags, "rp-v1") || !slices.Contains(p.Tags, "pending") {
			return ErrBackup
		}
		if now.Sub(p.Time) < 48*time.Hour || slices.Contains(p.Tags, "verified") || slices.Contains(p.Tags, "protected") {
			continue
		}
		if e = v.Command(ctx, "forget", p.ID).Run(); e != nil {
			return e
		}
	}
	return nil
}
