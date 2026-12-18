//go:build darwin

package atrest

import (
	"os"

	"golang.org/x/sys/unix"
	"modernc.org/sqlite/vfs"
)

// syncFile makes what was written to f durable, as far as SQLite asked
// (decision 1026).
//
// On macOS there are three syncs. fsync hands the bytes to the drive and
// does not wait for them to leave its cache. F_FULLFSYNC, which is what
// os.File.Sync asks for, waits until the drive has written everything it
// holds; on an Apple drive that is about three milliseconds a call, and a
// rollback journal syncs several times a commit. F_BARRIERFSYNC is between
// the two: what was written before it reaches the disk before anything
// written after it, which is the order a rollback journal rests on (the
// journal before the database), without waiting for the cache to empty.
//
// SQLite says which it wants. It asks for a full sync only where PRAGMA
// fullfsync is on, and then the drive is made to write everything. For an
// ordinary sync Keystone asks for the barrier, which is more than SQLite's
// own code asks for on macOS (a plain fsync). A file system that has no
// barrier gets the full sync: never less than was asked for.
func syncFile(f *os.File, flag vfs.SyncFlag) error {
	if flag&^vfs.SyncDataOnly == vfs.SyncFull {
		return f.Sync()
	}
	for {
		_, err := unix.FcntlInt(f.Fd(), unix.F_BARRIERFSYNC, 0)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return f.Sync()
		}
		return nil
	}
}
