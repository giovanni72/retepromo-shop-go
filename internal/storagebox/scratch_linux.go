package storagebox

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func privateTmpfs(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	var fs unix.Statfs_t
	var dir, parent unix.Stat_t
	// /run may itself be tmpfs. Require a separate mount with its own limit.
	return unix.Lstat(path, &dir) == nil && dir.Mode == unix.S_IFDIR|0700 &&
		dir.Uid == uint32(os.Geteuid()) && unix.Stat(filepath.Dir(path), &parent) == nil &&
		dir.Dev != parent.Dev && unix.Statfs(path, &fs) == nil && fs.Type == unix.TMPFS_MAGIC
}
