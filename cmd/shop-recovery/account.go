package main

import (
	"context"
	"encoding/json"
	"io"
	"os"

	"app/internal/storagebox"
)

func account(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return storagebox.ErrBackup
	}
	home, e := os.Getwd()
	if e != nil {
		return e
	}
	m := storagebox.Manager{Node: args[1], Home: home}
	switch args[0] {
	case "scheduled-check":
		return m.ScheduledCheck(ctx)
	case "check":
		return m.Check(ctx)
	case "status":
		return json.NewEncoder(os.Stdout).Encode(m.Status())
	case "apply":
		var a storagebox.Action
		if json.NewDecoder(io.LimitReader(os.Stdin, 4096)).Decode(&a) != nil {
			return storagebox.ErrBackup
		}
		s := m.Apply(ctx, a)
		if e := json.NewEncoder(os.Stdout).Encode(s); e != nil {
			return e
		}
		if s.Error == "" {
			return nil
		}
	}
	return storagebox.ErrBackup
}
