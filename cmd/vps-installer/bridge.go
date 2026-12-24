package main

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"app/internal/vps"
)

// Only the installer reads the per-node SSH identity. The socket exposes the
// existing shop-node protocol, with no caller-supplied SSH arguments.
var bridges sync.Map

func bridgePath(j vps.Job) string {
	if dir := os.Getenv("VPS_BRIDGES"); dir != "" {
		return filepath.Join(dir, j.ID)
	}
	return profile(j)
}

func bridge(j vps.Job) error {
	if os.Getenv("VPS_BRIDGES") == "" {
		return nil
	}
	if _, ok := bridges.Load(j.ID); ok {
		return nil
	}
	path := bridgePath(j)
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: path + ".sock", Net: "unix"})
	if e != nil {
		return e
	}
	if e = os.Chmod(path+".sock", 0660); e != nil {
		l.Close()
		return e
	}
	bridges.Store(j.ID, l)
	slots := make(chan struct{}, 8)
	go func() {
		for {
			c, e := l.AcceptUnix()
			if e != nil {
				return
			}
			select {
			case slots <- struct{}{}:
			default:
				c.Close()
				continue
			}
			go func() {
				defer func() { c.Close(); <-slots }()
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
				defer cancel()
				c.SetDeadline(time.Now().Add(30 * time.Minute))
				cmd := exec.CommandContext(ctx, "ssh", "-T", "-oBatchMode=yes", "-oStrictHostKeyChecking=yes", "-oConnectTimeout=5", "-oClearAllForwardings=yes", "-F", profile(j)+".ssh", "--", j.ID)
				in, e := cmd.StdinPipe()
				if e != nil {
					return
				}
				cmd.Stdout = c
				if cmd.Start() != nil {
					in.Close()
					return
				}
				go func() { io.Copy(in, c); in.Close() }()
				cmd.Wait()
			}()
		}
	}()
	return nil
}

func expose(j vps.Job, addr string) error {
	if err := bridge(j); err != nil {
		return err
	}
	forwardFeed(j)
	path := bridgePath(j) + ".profile"
	f, err := os.OpenFile(path+".ready", os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	f.Close()
	if err := os.Chmod(path+".ready", 0660); err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", []byte(addr), 0600); err != nil {
		return err
	}
	if err := os.Chmod(path+".tmp", 0640); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func hide(j vps.Job) error {
	if cancel, ok := feeds.LoadAndDelete(j.ID); ok {
		cancel.(context.CancelFunc)()
	}
	if v, ok := bridges.LoadAndDelete(j.ID); ok {
		v.(*net.UnixListener).Close()
	}
	for _, ext := range []string{".profile", ".profile.ready"} {
		if err := os.Remove(bridgePath(j) + ext); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
