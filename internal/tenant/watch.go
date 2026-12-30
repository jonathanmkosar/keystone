package tenant

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"keystone/internal/atrest"
)

// The second file (P22-02, decision 1108). What Keystone gathers on its own
// for a person, their signals, goals, promises, briefs and problems, is in
// watch.db beside their keystone.db, sealed the same way and under the same
// keys. Keystone seals a whole file under one key, so a key that opens less
// than everything (P29) needs a file of its own to open.
//
// The file is made the first time something asks for it, and is not opened
// with the store: a watch.db that is damaged stops the brief and not the
// person's chats.

// Watch returns the person's second database, opened and brought up to date
// the first time it is asked for. The store closes it.
func (s *Store) Watch() (*sql.DB, error) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.watch != nil {
		return s.watch, nil
	}
	db, err := openWatch(s.folder, s.id, s.keys != nil)
	if err != nil {
		return nil, fmt.Errorf("tenant %s: %s: %w", s.id, atrest.WatchFile, err)
	}
	s.watch = db
	return db, nil
}

// HasWatch reports whether the person has a second database yet, and makes
// none.
func (s *Store) HasWatch() (bool, error) { return hasWatch(s.folder) }

func hasWatch(folder string) (bool, error) {
	_, err := os.Lstat(filepath.Join(folder, atrest.WatchFile))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func openWatch(folder, id string, sealed bool) (*sql.DB, error) {
	path := filepath.Join(folder, atrest.WatchFile)
	open := openDB
	if sealed {
		open = openSealedDB
	}
	db, err := open(path)
	if err != nil {
		return nil, err
	}
	err = func() error {
		if err := migrateWatch(db); err != nil {
			return err
		}
		if _, err := db.Exec("INSERT INTO watch_meta(key, value) VALUES('tenant_id', ?) ON CONFLICT(key) DO NOTHING", id); err != nil {
			return err
		}
		var have string
		if err := db.QueryRow("SELECT value FROM watch_meta WHERE key = 'tenant_id'").Scan(&have); err != nil {
			return err
		}
		if have != id {
			return errors.New("it belongs to another tenant")
		}
		return nil
	}()
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// snapshotWatch copies the second database into the folder work for a
// backup, as one snapshot, and says which migrations it has had. A person
// with none has no copy.
func (s *Store) snapshotWatch(work string) (path string, applied []string, err error) {
	has, err := s.HasWatch()
	if err != nil || !has {
		return "", nil, err
	}
	db, err := s.Watch()
	if err != nil {
		return "", nil, err
	}
	path = filepath.Join(work, atrest.WatchFile)
	if _, err := db.Exec("VACUUM INTO ?", path); err != nil {
		return "", nil, fmt.Errorf("%s could not be copied: %w", atrest.WatchFile, err)
	}
	applied, err = appliedTo(db)
	return path, applied, err
}

// checkWatch opens the second database, if there is one, and has SQLite check
// it: a restore and a sealing do, before anything older is given up.
func (s *Store) checkWatch() error {
	has, err := s.HasWatch()
	if err != nil || !has {
		return err
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	var result string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("SQLite's check of %s says: %s", atrest.WatchFile, result)
	}
	return nil
}
