package shops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"app/internal/diskatomic"
)

type BackupPolicy struct {
	Rotate       bool `json:"rotate"`
	Registry     int  `json:"registry"`
	Database     int  `json:"database"`
	Media        int  `json:"media"`
	CentralMedia int  `json:"centralMedia"`
	StartUTC     int  `json:"startUTC"`
	Window       int  `json:"window"`
	Bandwidth    int  `json:"bandwidth"`
	Hourly       int  `json:"hourly"`
	Daily        int  `json:"daily"`
	Weekly       int  `json:"weekly"`
	Monthly      int  `json:"monthly"`
}

func DefaultBackupPolicy() BackupPolicy {
	return BackupPolicy{false, 30, 60, 30, 240, 2, 4, 0, 48, 30, 12, 12}
}
func (p BackupPolicy) Valid() bool {
	for _, v := range []int{p.Registry, p.Database, p.Media, p.CentralMedia} {
		if v < 5 || v > 1440 {
			return false
		}
	}
	return p.StartUTC >= 0 && p.StartUTC < 24 && p.Window >= 1 && p.Window <= 24 && p.Bandwidth >= 0 && p.Bandwidth <= 1048576 && p.Hourly >= 1 && p.Hourly <= 720 && p.Daily >= 1 && p.Daily <= 365 && p.Weekly >= 1 && p.Weekly <= 104 && p.Monthly >= 1 && p.Monthly <= 120
}
func (p BackupPolicy) fullWindow(at time.Time) bool {
	return (at.UTC().Hour()+24-p.StartUTC)%24 < p.Window
}
func (n *Network) BackupPolicy() (BackupPolicy, error) {
	b, e := os.ReadFile(filepath.Join(n.root, "backup-policy.json"))
	if os.IsNotExist(e) {
		return DefaultBackupPolicy(), nil
	}
	var p BackupPolicy
	if e != nil || json.Unmarshal(b, &p) != nil || !p.Valid() {
		return p, ErrBackup
	}
	return p, nil
}
func (n *Network) SetBackupPolicy(p BackupPolicy) error {
	if !p.Valid() {
		return ErrBackup
	}
	if current, e := n.BackupPolicy(); e == nil && current == p {
		return nil
	}
	f, e := os.CreateTemp(n.root, ".policy-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if e = json.NewEncoder(f).Encode(p); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = os.Rename(f.Name(), filepath.Join(n.root, "backup-policy.json")); e != nil {
		return e
	}
	return diskatomic.SyncDir(n.root)
}
func (n *Network) ControlsBackups() bool { return !n.satellite }
