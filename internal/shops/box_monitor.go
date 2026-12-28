package shops

import (
	"app/internal/storagebox"
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type BoxStatus struct {
	DatabaseTarget bool                  `json:"databaseTarget,omitempty"`
	MediaTarget    bool                  `json:"mediaTarget,omitempty"`
	PolicyChecked  bool                  `json:"policyChecked,omitempty"`
	Late           []string              `json:"late,omitempty"`
	Integrity      *storagebox.Integrity `json:"integrity,omitempty"`
	State          string                `json:"state"`
	Checked        time.Time             `json:"checked"`
	Total          uint64                `json:"totalKiB"`
	Free           uint64                `json:"freeKiB"`
}

var boxHost = regexp.MustCompile(`^sftp:([a-zA-Z0-9][a-zA-Z0-9_.-]*):`)

func (v *BoxStatus) capacity(raw string) {
	for line := range strings.SplitSeq(raw, "\n") {
		cols := strings.Fields(line)
		if len(cols) < 4 {
			continue
		}
		total, e := strconv.ParseUint(cols[0], 10, 64)
		free, f := strconv.ParseUint(cols[3], 10, 64)
		if e == nil && f == nil && total > 0 && free <= total {
			v.Total, v.Free = total, free
			return
		}
	}
}
func (n *Network) probeBox(ctx context.Context, v vault, ok bool) {
	sample := &BoxStatus{State: "error", Checked: time.Now().UTC()}
	if ok {
		sample.State = "online"
		if m := boxHost.FindStringSubmatch(v.URL); m != nil {
			args := []string{"-q", "-b", "-"}
			if v.SSHConfig != "" {
				args = append(args, "-F", v.SSHConfig)
			}
			cmd := exec.CommandContext(ctx, "sftp", append(args, m[1])...)
			cmd.Stdin = strings.NewReader("df .\n")
			if raw, e := cmd.Output(); e == nil {
				sample.capacity(string(raw))
			}
		}
	}
	n.box.Store(sample)
}
func (n *Network) boxStatus() *BoxStatus {
	if n.currentVault().URL == "" || n.currentVault().Disconnected() {
		return &BoxStatus{State: "off"}
	}
	if !n.currentVault().Valid() {
		return &BoxStatus{State: "invalid"}
	}
	if status := n.box.Load(); status != nil {
		return status
	}
	return &BoxStatus{State: "waiting"}
}

func rotateBox(ctx context.Context, v vault, p BackupPolicy) error {
	if !p.Valid() || !p.Rotate {
		return ErrBackup
	}
	for i, part := range v.Repositories() {
		budget := 3 * time.Minute
		if v.Split && i == 0 {
			budget = 90 * time.Minute
		}
		bounded, cancel := context.WithTimeout(ctx, budget)
		err := rotateRepository(bounded, part, p)
		cancel()
		if err != nil {
			return err
		}
	}
	return nil
}
func rotateRepository(ctx context.Context, v vault, p BackupPolicy) error {
	lock, e := v.Acquire(ctx)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = v.Command(ctx, "check").Run(); e != nil {
		return e
	}
	if e = forgetIncomplete(ctx, v, time.Now()); e != nil {
		return e
	}
	retention := []string{"--keep-tag", "protected", "--keep-last", "1", "--keep-within", "24h", "--keep-hourly", strconv.Itoa(p.Hourly), "--keep-daily", strconv.Itoa(p.Daily), "--keep-weekly", strconv.Itoa(p.Weekly), "--keep-monthly", strconv.Itoa(p.Monthly)}
	args := []string{"forget", "--host", v.Node, "--tag", "rp-v1,verified", "--group-by", "host,tags"}
	if e = v.Command(ctx, append(args, retention...)...).Run(); e != nil {
		return e
	}
	if v.Split {
		if e = rotateCatalog(ctx, v, retention); e != nil {
			return e
		}
	}
	return v.Command(ctx, "prune").Run()
}

type WALStatus struct {
	Enabled  bool       `json:"enabled"`
	Archived *time.Time `json:"archived"`
	Error    bool       `json:"error"`
}

func (n *Network) sampleWAL(ctx context.Context) {
	var s WALStatus
	err := n.registry.QueryRow(ctx, `SELECT current_setting('archive_mode') <> 'off', last_archived_time,
 current_setting('archive_mode') <> 'off' AND last_failed_time IS NOT NULL AND
 (last_archived_time IS NULL OR last_failed_time > last_archived_time)
 FROM pg_catalog.pg_stat_archiver`).Scan(&s.Enabled, &s.Archived, &s.Error)
	if err != nil {
		s.Error = true
	}
	n.wal.Store(&s)
}
