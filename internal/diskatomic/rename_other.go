//go:build !linux && !darwin

package diskatomic

import "errors"

func RenameNew(source, target string) error {
	return errors.New("La pubblicazione atomica è supportata su macOS e Linux.")
}
