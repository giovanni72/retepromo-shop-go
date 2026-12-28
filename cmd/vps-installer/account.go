package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"app/internal/storagebox"
	"app/internal/vps"
	"golang.org/x/crypto/ssh"
)

//go:embed account.sh
var accountScript string

type awaitingKey struct{ public string }

func (a awaitingKey) Error() string { return "autorizzare la chiave SFTP" }

func provisionAccount(c *ssh.Client, j vps.Job) error {
	if j.ID != alias(j.Fingerprint) {
		return errors.New("node")
	}
	setup, e := vaultSetup(os.Getenv("VPS_VAULT_TMP_MIB"), os.Getenv("VPS_VAULT_ALLOW_SWAP"))
	if e != nil {
		return e
	}
	var hosts string
	if a := j.Storage; a != nil {
		if !a.Valid() {
			return errors.New("account")
		}
		target, e := vaultTarget(a.Host+" 23 "+storagebox.HetznerHostKey+" "+a.Recipient, a.User)
		if e != nil {
			return e
		}
		hosts = target.pgHosts
	} else {
		setup = "scratch_only=true\n" + setup
	}
	if _, e = run(c, j.User, setup, strings.NewReader(hosts)); e != nil {
		return e
	}
	if _, e = run(c, j.User, asService("node="+j.ID+"\n"+accountScript), nil); e != nil || j.Storage == nil {
		return e
	}
	call := func(a storagebox.Action) (storagebox.AccountStatus, error) {
		raw, _ := json.Marshal(a)
		op := "apply"
		if a.Operation == "" {
			op = "status"
		}
		out, e := run(c, j.User, asService("control/current/bin/shop-recovery account "+op+" "+j.ID), bytes.NewReader(raw))
		var s storagebox.AccountStatus
		if e != nil || json.Unmarshal([]byte(out), &s) != nil || s.Error != "" {
			return s, errors.New("storage account")
		}
		return s, nil
	}
	return linkStorage(j, call)
}

func linkStorage(j vps.Job, call func(storagebox.Action) (storagebox.AccountStatus, error)) error {
	s, e := call(storagebox.Action{})
	if e != nil {
		return e
	}
	if s.Active != nil {
		if s.Active.Account != *j.Storage || s.Active.PublicKey != j.StorageKey {
			return errors.New("different active account")
		}
		return nil
	}
	s, e = call(storagebox.Action{Operation: "prepare", Account: *j.Storage})
	if e != nil || s.Pending == nil || s.Pending.Account != *j.Storage {
		return errors.New("storage preparation")
	}
	pending := s.Pending
	if j.StorageKey != pending.PublicKey {
		if !storagebox.ValidPublicKey(pending.PublicKey) {
			return errors.New("invalid public key")
		}
		return awaitingKey{pending.PublicKey}
	}
	if _, e = call(storagebox.Action{Operation: "test", ID: pending.ID}); e != nil {
		return e
	}
	s, e = call(storagebox.Action{Operation: "activate", ID: pending.ID})
	if e != nil || s.Active == nil || s.Active.ID != pending.ID || s.Active.Account != *j.Storage || s.Active.PublicKey != j.StorageKey {
		return errors.New("storage activation")
	}
	return nil
}
