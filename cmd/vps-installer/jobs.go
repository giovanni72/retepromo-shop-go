package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"app/internal/diskatomic"
	"app/internal/storagebox"
	"app/internal/vps"
	"golang.org/x/crypto/ssh"
)

type step struct {
	name  string
	apply func(*ssh.Client, vps.Job) error
}

var steps = []step{{"SSH", func(c *ssh.Client, j vps.Job) error {
	_, err := run(c, j.User, inspect, nil)
	return err
}}, {"Ubuntu", remote(systemScript)}, {"PostgreSQL", database}, {"Release", distribute}, {"Systemd", services}, {"WireGuard", tunnel}, {"TLS", edge}, {"Gateway", register}}

type queue struct {
	sync.Mutex
	running string
	pause   bool
	dir     string
	jobs    map[string]vps.Job
	health  map[string]vps.Health
}

var jobs queue

func alias(fp string) string { return fmt.Sprintf("vps-%x", sha256.Sum256([]byte(fp)))[:16] }
func (q *queue) load(dir string) error {
	q.dir = dir
	q.health = make(map[string]vps.Health)
	q.jobs = map[string]vps.Job{}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	b, e := os.ReadFile(filepath.Join(dir, "jobs.json"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, &q.jobs); e != nil {
		return e
	}
	for id, j := range q.jobs {
		if j.State == "running" {
			j.State = "paused"
			q.jobs[id] = j
		}
	}
	return nil
}
func (q *queue) save(j vps.Job) error {
	q.jobs[j.ID] = j
	b, e := json.Marshal(q.jobs)
	if e != nil {
		return e
	}
	tmp := filepath.Join(q.dir, "jobs.tmp")
	f, e := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(tmp, filepath.Join(q.dir, "jobs.json")); e != nil {
		return e
	}
	return diskatomic.SyncDir(q.dir)
}
func (q *queue) list() vps.Result {
	q.Lock()
	defer q.Unlock()
	out := vps.Result{Jobs: map[string]vps.Job{}, Health: map[string]vps.Health{}}
	for k, v := range q.jobs {
		out.Jobs[k] = v
		if h, ok := q.health[k]; ok && v.State == "done" {
			out.Health[k] = h
		}
	}
	return out
}
func (q *queue) start(c *ssh.Client, r vps.Request) vps.Result {
	q.Lock()
	defer q.Unlock()
	id := alias(r.Fingerprint)
	j, exists := q.jobs[id]
	plan := steps
	if r.Action == "retire" {
		if q.running != "" || !mayRetire(j, r) {
			c.Close()
			return vps.Result{Error: "busy"}
		}
		if !j.Retiring {
			j.Done = 0
		}
		j.Retiring = true
		plan = retirement
	} else if q.running != "" || exists && (!canResume(j, r)) {
		c.Close()
		return vps.Result{Error: "busy"}
	}
	if r.Action == "install" && r.Storage != nil {
		if !r.Storage.Valid() || os.Getenv("VPS_VAULTS") != "" || exists && (j.Storage == nil || *j.Storage != *r.Storage) {
			c.Close()
			return vps.Result{Error: "storage"}
		}
	}
	if exists && r.Action == "install" {
		j.IP = r.IP
	}
	if !exists {
		j = vps.Job{Storage: r.Storage, ID: id, IP: r.IP, User: r.User, Port: r.Port, Fingerprint: r.Fingerprint}
	}
	if !netip.MustParseAddr(j.IP).IsPrivate() && j.Tunnel == "" {
		j.Tunnel = q.freeIP()
	}
	if _, _, e := addresses(j); e != nil {
		c.Close()
		return vps.Result{Error: "target"}
	}
	j.State = "running"
	j.Total = len(plan)
	if err := q.save(j); err != nil {
		c.Close()
		return vps.Result{Error: "journal"}
	}
	q.pause = false
	q.running = id
	go q.execute(c, j, plan, r.StoragePassword)
	return vps.Result{Info: id}
}
func (q *queue) execute(c *ssh.Client, j vps.Job, plan []step, password string) {
	defer c.Close()
	q.runPlan(c, j, plan, password, storagebox.Authorize)
}
func (q *queue) runPlan(c *ssh.Client, j vps.Job, plan []step, password string, authorize func(context.Context, storagebox.Account, string, string) error) {
	defer func() {
		q.Lock()
		defer q.Unlock()
		q.running = ""
		if j.Done == len(plan) {
			j.State = "done"
			if j.Retiring {
				j.State = "retired"
			}
		} else {
			j.State = "paused"
		}
		if err := q.save(j); err != nil {
			fmt.Fprintln(os.Stderr, "journal error", j.ID)
		}
	}()
	for j.Done < len(plan) {
		s := plan[j.Done]
		j.Step = s.name
		q.Lock()
		if q.pause {
			q.Unlock()
			j.History = append(j.History, "⏸ "+s.name)
			return
		}
		err := q.save(j)
		q.Unlock()
		if err != nil {
			return
		}
		if err = s.apply(c, j); err != nil {
			var pending awaitingKey
			if errors.As(err, &pending) {
				j.StorageKey = pending.public
				j.Step = "Storage Box"
				if password != "" && j.Storage != nil {
					q.Lock()
					saved := q.save(j)
					q.Unlock()
					if saved != nil {
						return
					}
					err = authorize(context.Background(), *j.Storage, j.StorageKey, password)
					password = ""
					if err == nil {
						continue
					}
				}
				j.History = append(j.History, "⏸ Storage Box · SFTP")
				return
			}
			j.History = append(j.History, time.Now().UTC().Format(time.RFC3339)+" ✗ "+s.name)
			fmt.Fprintln(os.Stderr, j.ID, s.name, "failed")
			return
		}
		j.History = append(j.History, time.Now().UTC().Format(time.RFC3339)+" ✓ "+s.name)
		j.Done++
	}
}

func (q *queue) freeIP() string {
	used := map[string]bool{}
	for _, j := range q.jobs {
		if j.State != "retired" {
			used[j.Tunnel] = true
		}
	}
	for i := 2; i <= 254; i++ {
		ip := fmt.Sprintf("10.50.0.%d", i)
		if !used[ip] {
			return ip
		}
	}
	return ""
}

func (q *queue) pauseAfterStep(id string) vps.Result {
	q.Lock()
	defer q.Unlock()
	if id == "" || q.running != id || q.jobs[id].Retiring {
		return vps.Result{Error: "invalid"}
	}
	q.pause = true
	return vps.Result{Info: id}
}

// connect has already pinned the host key. After gateway publication the IP
// also identifies a route and can no longer be changed by simply resuming.
func canResume(j vps.Job, r vps.Request) bool {
	if j.Retiring || j.Port != r.Port || j.User != r.User || j.Fingerprint != r.Fingerprint || j.State != "paused" {
		return false
	}
	if j.IP == r.IP {
		return true
	}
	old, e1 := netip.ParseAddr(j.IP)
	next, e2 := netip.ParseAddr(r.IP)
	return e1 == nil && e2 == nil && old.IsPrivate() == next.IsPrivate() && j.Done < 7 && r.Confirm == j.ID && j.ID != ""
}
