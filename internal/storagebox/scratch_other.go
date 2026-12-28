//go:build !linux

package storagebox

func privateTmpfs(string) bool { return false }
