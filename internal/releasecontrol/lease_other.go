//go:build !darwin && !linux

package releasecontrol

import (
	"errors"
	"os"
)

var unsupported = errors.New("attivazione coordinata supportata su macOS e Linux")

func openLock(string, int) (*os.File, error) { return nil, unsupported }
func tryLock(*os.File, bool) error           { return unsupported }
