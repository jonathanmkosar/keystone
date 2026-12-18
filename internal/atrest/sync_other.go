//go:build !darwin

package atrest

import (
	"os"

	"modernc.org/sqlite/vfs"
)

// syncFile makes what was written to f durable. Off macOS the system has
// one sync that waits for the disk, FlushFileBuffers on Windows and fsync
// on Linux, and it is used whatever SQLite asked for (decision 1026).
func syncFile(f *os.File, _ vfs.SyncFlag) error { return f.Sync() }
