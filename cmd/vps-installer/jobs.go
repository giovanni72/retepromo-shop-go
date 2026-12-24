package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"app/internal/diskatomic"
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
}}, {"Ubuntu", remote(systemScript)}, {"PostgreSQL", database}, {"Release", distribute}, {"Systemd", remote(asService(servicesScript))}}

type queue struct {
	sync.Mutex
	running string
	dir     string
	jobs    map[string]vps.Job
}

var jobs queue

func alias(fp string) string { return fmt.Sprintf("vps-%x", sha256.Sum256([]byte(fp)))[:16] }
func (q *queue) load(dir string) error {
	q.dir = dir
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
	out := vps.Result{Jobs: map[string]vps.Job{}}
	for k, v := range q.jobs {
		out.Jobs[k] = v
	}
	return out
}
func (q *queue) start(c *ssh.Client, r vps.Request) vps.Result {
	q.Lock()
	defer q.Unlock()
	id := alias(r.Fingerprint)
	j, exists := q.jobs[id]
	if q.running != "" || exists && (j.IP != r.IP || j.Port != r.Port || j.User != r.User || j.Fingerprint != r.Fingerprint || j.State != "paused") {
		c.Close()
		return vps.Result{Error: "busy"}
	}
	if !exists {
		j = vps.Job{ID: id, IP: r.IP, User: r.User, Port: r.Port, Fingerprint: r.Fingerprint}
	}
	j.State = "running"
	j.Total = len(steps)
	if err := q.save(j); err != nil {
		c.Close()
		return vps.Result{Error: "journal"}
	}
	q.running = id
	go q.execute(c, j, steps)
	return vps.Result{Info: id}
}
func (q *queue) execute(c *ssh.Client, j vps.Job, plan []step) {
	defer c.Close()
	defer func() {
		q.Lock()
		defer q.Unlock()
		q.running = ""
		if j.Done == len(plan) {
			j.State = "done"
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
		err := q.save(j)
		q.Unlock()
		if err != nil {
			return
		}
		if err = s.apply(c, j); err != nil {
			fmt.Fprintln(os.Stderr, j.ID, s.name, "failed")
			return
		}
		j.Done++
	}
}
