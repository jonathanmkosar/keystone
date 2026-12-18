package atrest

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"modernc.org/sqlite/vfs"
)

// TestSyncTakesEveryFlag: a page file syncs with each flag SQLite can pass,
// an ordinary sync and a full one, with and without "data only", on every
// system (decision 1026), and what was written reads back after each.
func TestSyncTakesEveryFlag(t *testing.T) {
	k := testKeys(t, "aaaaaaaaaaaaaaaa")
	p := openPage(t, filepath.Join(t.TempDir(), "keystone.db"), k, false)
	flags := []vfs.SyncFlag{vfs.SyncNormal, vfs.SyncFull, vfs.SyncNormal | vfs.SyncDataOnly, vfs.SyncFull | vfs.SyncDataOnly}
	var want []byte
	for i, flag := range flags {
		b := bytes.Repeat([]byte{byte('a' + i)}, Block+17)
		if _, err := p.WriteAt(b, int64(len(want))); err != nil {
			t.Fatalf("flag %d: write: %v", flag, err)
		}
		want = append(want, b...)
		if err := p.Sync(flag); err != nil {
			t.Fatalf("flag %d: sync: %v", flag, err)
		}
		got := make([]byte, len(want)+1)
		n, err := p.ReadAt(got, 0)
		if n != len(want) || !errors.Is(err, io.EOF) || !bytes.Equal(got[:n], want) {
			t.Fatalf("flag %d: after the sync, read %d of %d (%v)", flag, n, len(want), err)
		}
	}
}
