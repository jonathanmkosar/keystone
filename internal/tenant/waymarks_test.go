package tenant

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keystone/internal/backup"
	"keystone/internal/secrets"
)

const inventedHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// withWaymarks gives a person the folder of an invented Waymarks.
func withWaymarks(t *testing.T, in *Install, id, note string) {
	t.Helper()
	at := in.waymarksAt(id)
	if err := os.MkdirAll(filepath.Join(at, "sources", "01"), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(at, waymarksDB)+"?_pragma=journal_mode(wal)")
	if err != nil {
		t.Fatal(err)
	}
	// It is left open, as a running instance has it: what was written is in
	// its log and not in the file yet.
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS pages(body TEXT); INSERT INTO pages VALUES(?)", note); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		filepath.Join("sources", "01", inventedHash): "an invented source", filepath.Join("sources", "arriving.tmp"): "half", "mirror.txt": "made again",
	} {
		if err := os.WriteFile(filepath.Join(at, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(at+".json", []byte(`{"address":"http://127.0.0.1:7","connected":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func noteIn(t *testing.T, folder string) (note string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(folder, waymarksDB))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow("SELECT group_concat(body) FROM pages").Scan(&note); err != nil {
		t.Fatal(err)
	}
	return note
}

func TestABackupHoldsThePersonsWaymarks(t *testing.T) {
	src, id := fullTenant(t)
	withWaymarks(t, src, id, "an invented page")
	raw, info := backupOf(t, src, id)
	if !info.Waymarks || bytes.Contains(raw, []byte("an invented page")) || bytes.Contains(raw, []byte("an invented source")) {
		t.Fatalf("it holds none, or holds it in the open: %+v", info)
	}
	if left, _ := filepath.Glob(filepath.Join(src.dir, ".backup-*")); len(left) != 0 {
		t.Errorf("a copy was left: %v", left)
	}
	if got, err := CheckBackup(bytes.NewReader(raw), backupPassphrase); err != nil || !got.Waymarks || got.Files != info.Files {
		t.Errorf("checked: %+v %v, made %+v", got, err, info)
	}
	dst, err := OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Restore(bytes.NewReader(raw), backupPassphrase, RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	at := dst.waymarksAt(id)
	if got := noteIn(t, at); got != "an invented page" {
		t.Errorf("its page is %q", got)
	}
	if got, err := os.ReadFile(filepath.Join(at, "sources", "01", inventedHash)); err != nil || string(got) != "an invented source" {
		t.Errorf("its source: %q %v", got, err)
	}
	if got, err := os.ReadFile(at + ".json"); err != nil || !strings.Contains(string(got), `"connected":true`) {
		t.Errorf("what Keystone keeps about it: %q %v", got, err)
	}
	for _, no := range []string{"mirror.txt", filepath.Join("sources", "arriving.tmp")} {
		if _, err := os.Stat(filepath.Join(at, no)); err == nil {
			t.Errorf("%s was taken", no)
		}
	}
	all, _ := os.ReadDir(filepath.Dir(at))
	if len(all) != 2 {
		t.Errorf("beside it: %v", all)
	}
}

func TestAReplacedPersonsWaymarksIsSetAsideAndNotDeleted(t *testing.T) {
	for name, held := range map[string]bool{"the backup holds one": true, "the backup holds none": false} {
		t.Run(name, func(t *testing.T) {
			in, id := fullTenant(t)
			if held {
				withWaymarks(t, in, id, "first")
			}
			raw, _ := backupOf(t, in, id)
			withWaymarks(t, in, id, "later")
			res, err := in.Restore(bytes.NewReader(raw), backupPassphrase, RestoreOptions{Replace: true})
			if err != nil || res.OldWaymarks == "" || !strings.HasSuffix(noteIn(t, res.OldWaymarks), "later") {
				t.Fatalf("%+v %v", res, err)
			}
			_, err = os.Stat(in.waymarksAt(id))
			if held != (err == nil) || held && noteIn(t, in.waymarksAt(id)) != "first" {
				t.Errorf("in its place: %v", err)
			}
			if _, err := os.Stat(in.waymarksAt(id) + ".json"); held != (err == nil) {
				t.Errorf("what is kept about it: %v", err)
			}
			if gone, err := in.Remove(id); err != nil || gone.Leftover != "" {
				t.Fatalf("%+v %v", gone, err)
			}
			if left, _ := os.ReadDir(filepath.Join(in.dir, WaymarksFolder)); len(left) != 0 {
				t.Errorf("removed, and left: %v", left)
			}
		})
	}
}

func TestABackupsWaymarksIsCheckedAsTheRestIs(t *testing.T) {
	src, id := fullTenant(t)
	db, err := os.ReadFile(filepath.Join(src.dir, "tenants", id, "keystone.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, info := backupOf(t, src, id)
	for name, c := range map[string]struct {
		version int
		extra   string
	}{
		"a file that is no source":            {2, "waymarks/program"},
		"a Waymarks an old manifest does not": {1, "waymarks/waymarks.db"},
		"none, and a manifest that says one":  {2, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := manifest{Format: backupFormat, Version: c.version, MadeAt: info.MadeAt, Tenant: info.Tenant}
			files, order := map[string][]byte{"tenant/keystone.db": db}, []string{"tenant/keystone.db"}
			if c.extra != "" {
				files[c.extra], order = []byte("invented"), append(order, c.extra)
			}
			if _, err := CheckBackup(bytes.NewReader(crafted(t, m, files, order)), backupPassphrase); !errors.Is(err, backup.ErrDamaged) {
				t.Errorf("got %v", err)
			}
		})
	}
}
