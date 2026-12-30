package tenant

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"keystone/internal/atrest"
	"keystone/internal/secrets"
)

// Every name and word here is invented.

// watchFill writes the marker into a person's second database.
func watchFill(t *testing.T, in *Install, id string) {
	t.Helper()
	s, err := in.Store(id)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := s.Watch()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO watch_meta(key, value) VALUES('note', ?)", atRestMarker+" in the second database"); err != nil {
		t.Fatal(err)
	}
}

func watchNote(t *testing.T, in *Install, id string) string {
	t.Helper()
	s, err := in.Store(id)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	db, err := s.Watch()
	if err != nil {
		t.Fatal(err)
	}
	var note string
	if err := db.QueryRow("SELECT value FROM watch_meta WHERE key = 'note'").Scan(&note); err != nil {
		t.Fatal(err)
	}
	return note
}

func TestTheSecondFileIsMadeWhenItIsAskedFor(t *testing.T) {
	in := sealedInstall(t, t.TempDir(), secrets.NewMemoryKeeper())
	one, err := in.Create("Person One")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := in.Store(one.ID)
	if has, err := s.HasWatch(); err != nil || has {
		t.Fatalf("before it is asked for: %v, %v", has, err)
	}
	s.Close()
	fill(t, in, one.ID)
	watchFill(t, in, one.ID)
	noPlainOnDisk(t, in.folder(one.ID))
	if got := watchNote(t, in, one.ID); !strings.Contains(got, atRestMarker) {
		t.Fatalf("read back %q", got)
	}

	// Another person has none of it, and this file does not open as theirs.
	two, _ := in.Create("Person Two")
	raw, err := os.ReadFile(filepath.Join(in.folder(one.ID), atrest.WatchFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in.folder(two.ID), atrest.WatchFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err = in.Store(two.ID)
	if err != nil {
		t.Fatalf("a second file that does not open kept the person's chats shut: %v", err)
	}
	defer s.Close()
	if _, err := s.Watch(); err == nil {
		t.Fatal("one person's second file opened as another's")
	}
}

func TestTheSecondFileOfAPlainPersonIsTheirs(t *testing.T) {
	in, one := fullTenant(t)
	watchFill(t, in, one)
	two, _ := in.Create("Person Two")
	raw, err := os.ReadFile(filepath.Join(in.folder(one), atrest.WatchFile))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(in.folder(two.ID), atrest.WatchFile), raw, 0o600)
	s, _ := in.Store(two.ID)
	defer s.Close()
	if _, err := s.Watch(); err == nil || !strings.Contains(err.Error(), "another tenant") {
		t.Fatalf("gave %v", err)
	}
	// Nor does the first database pass for the second.
	raw, _ = os.ReadFile(filepath.Join(in.folder(one), atrest.DatabaseFile))
	os.WriteFile(filepath.Join(in.folder(one), atrest.WatchFile), raw, 0o600)
	os.Remove(filepath.Join(in.folder(one), atrest.WatchFile+"-wal"))
	os.Remove(filepath.Join(in.folder(one), atrest.WatchFile+"-shm"))
	s1, _ := in.Store(one)
	defer s1.Close()
	if _, err := s1.Watch(); err == nil {
		t.Fatal("the first database opened as the second")
	}
}

// Two handles of one person may ask for the file at the same moment, as a
// request and a sweep do.
func TestManyHandlesMakeTheSecondFileTogether(t *testing.T) {
	for _, seal := range []bool{false, true} {
		in, err := OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
		if err != nil {
			t.Fatal(err)
		}
		in.EncryptAtRest(AtRest{On: seal})
		one, err := in.Create("Person One")
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make([]error, 8)
		for i := range errs {
			wg.Go(func() {
				s, err := in.Store(one.ID)
				if err == nil {
					defer s.Close()
					var db *sql.DB
					if db, err = s.Watch(); err == nil {
						_, err = db.Exec("INSERT INTO watch_meta(key, value) VALUES(?, 'x')", fmt.Sprintf("n%d", i))
					}
				}
				errs[i] = err
			})
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			t.Fatalf("sealed %v: %v", seal, err)
		}
	}
}

func TestSealingAndBackupTakeTheSecondFile(t *testing.T) {
	src, id := fullTenant(t)
	watchFill(t, src, id)

	restored := func(raw []byte) *Install {
		t.Helper()
		dst, err := OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dst.Restore(bytes.NewReader(raw), backupPassphrase, RestoreOptions{}); err != nil {
			t.Fatal(err)
		}
		return dst
	}
	plain, _ := backupOf(t, src, id)
	if got := watchNote(t, restored(plain), id); !strings.Contains(got, atRestMarker) {
		t.Fatalf("a plain backup brought back %q", got)
	}

	src.EncryptAtRest(AtRest{On: true})
	if _, err := src.SealAll(SealOptions{Backup: testBackupOptions, BackupFolder: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(src.folder(id), atrest.WatchFile))
	if err != nil || !atrest.IsPageFile(raw) || bytes.Contains(raw, []byte(atRestMarker)) {
		t.Fatalf("after sealing the second file is not sealed: %v", err)
	}
	if got := watchNote(t, src, id); !strings.Contains(got, atRestMarker) {
		t.Fatalf("after sealing it reads %q", got)
	}
	sealed, _ := backupOf(t, src, id)
	if got := watchNote(t, restored(sealed), id); !strings.Contains(got, atRestMarker) {
		t.Fatalf("a sealed backup brought back %q", got)
	}
}

func TestEachGoesToEveryPersonWhateverOneDoes(t *testing.T) {
	in, err := OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, name := range []string{"Fails", "Panics", "Paused", "Unread", "Shut", "Last"} {
		p, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = p.ID
	}
	if err := os.WriteFile(filepath.Join(in.folder(ids["Shut"]), atrest.DatabaseFile), []byte("not a database, and long enough to be read as one"), 0o600); err != nil {
		t.Fatal(err)
	}
	var log, came []string
	var last *Store
	w := Walk{What: "a trial", Logf: func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) },
		Held: func(_ context.Context, s *Store) (bool, error) {
			switch s.TenantID() {
			case ids["Paused"]:
				return true, nil
			case ids["Unread"]:
				return false, errors.New("the switch does not read")
			}
			return false, nil
		}}
	n, err := in.Each(t.Context(), w, func(_ context.Context, p Tenant, s *Store) error {
		if last != nil && last.DB().Ping() == nil {
			t.Error("the person before was still open")
		}
		last = s
		came = append(came, p.Name)
		switch p.Name {
		case "Fails":
			return errors.New("an invented failure")
		case "Panics":
			panic("an invented panic")
		}
		return nil
	})
	if err != nil || strings.Join(came, " ") != "Fails Panics Last" || n != (Walked{Worked: 1, Held: 1, Failed: 4}) {
		t.Fatalf("came to %v, %+v, %v", came, n, err)
	}
	if last.DB().Ping() == nil {
		t.Error("the last person was left open")
	}
	if len(log) != 4 || !strings.Contains(log[1], "an invented panic") || !strings.HasPrefix(log[0], "a trial: tenant "+ids["Fails"]) {
		t.Errorf("the log: %q", log)
	}

	ctx, cancel := context.WithCancel(t.Context())
	n, err = in.Each(ctx, Walk{What: "a trial", Held: NeverHeld}, func(context.Context, Tenant, *Store) error { cancel(); return nil })
	if !errors.Is(err, context.Canceled) || n.Worked != 1 {
		t.Errorf("a walk that was ended gave %+v, %v", n, err)
	}
	if _, err := in.Each(t.Context(), Walk{What: "a trial"}, nil); err == nil {
		t.Error("a walk that does not say whether a pause holds it was let go")
	}
}
