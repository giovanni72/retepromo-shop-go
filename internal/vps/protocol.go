// Package vps defines the private, local installer protocol.
package vps

import (
	"app/internal/storagebox"
	"context"
	"encoding/json"
	"net"
	"os"
	"time"
)

type Request struct {
	StoragePassword string              `json:"storage_password,omitempty"`
	Storage         *storagebox.Account `json:"storage,omitempty"`
	Confirm         string              `json:"confirm"`
	Action          string              `json:"action"`
	IP              string              `json:"ip"`
	Port            int                 `json:"port"`
	User            string              `json:"user"`
	Fingerprint     string              `json:"fingerprint"`
	Secret          string              `json:"secret"`
}
type Job struct {
	Storage                                        *storagebox.Account `json:",omitempty"`
	StorageKey                                     string              `json:",omitempty"`
	History                                        []string
	Retiring                                       bool
	ID, IP, User, Fingerprint, State, Step, Tunnel string
	Port, Done, Total                              int
}
type Health struct {
	Checked                     time.Time
	Reachable, RepositoryError  bool
	PolicyChecked               bool
	BackupIssues                []string
	Domain                      string
	Escrow                      *time.Time
	Internal, Expires, Registry *time.Time
}
type Result struct {
	Approval    string            `json:"approval,omitempty"`
	Health      map[string]Health `json:"health,omitempty"`
	Jobs        map[string]Job    `json:"jobs"`
	Error       string            `json:"error,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Info        string            `json:"info,omitempty"`
}

func Call(ctx context.Context, r Request) Result {
	fail := Result{Error: "unavailable"}
	d := net.Dialer{Timeout: time.Second}
	c, e := d.DialContext(ctx, "unix", os.Getenv("VPS_INSTALLER_SOCKET"))
	if e != nil {
		return fail
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	var out Result
	if json.NewEncoder(c).Encode(r) != nil || json.NewDecoder(c).Decode(&out) != nil {
		return fail
	}
	return out
}
