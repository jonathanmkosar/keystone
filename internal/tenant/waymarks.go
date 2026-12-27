package tenant

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// A person's Waymarks, when Keystone runs it (P12-06): where it is, its
// removal, and its part of a backup. This package knows its folder and
// starts nothing: internal/knowledge/waymarks/keeper runs it.

// WaymarksFolder is the folder, in the data folder, of the Waymarks Keystone
// runs for its people: <id> is an instance's own data folder, with what
// Keystone keeps about it in files named after the id beside it.
const WaymarksFolder = "waymarks"

// In a backup, what is under waymarksPrefix is the instance's own folder,
// and waymarksRecord is what Keystone keeps about it. An instance is its
// database and the source files named by their hash: Waymarks makes the rest
// again, and its own backup takes the same.
const (
	waymarksPrefix = "waymarks/"
	waymarksRecord = "waymarks.json"
	waymarksDB     = "waymarks.db"
	maxRecord      = 4 << 10
	// replacedMark, after the id, names a Waymarks a restore set aside.
	replacedMark = ".replaced-"
)

var sourceName = regexp.MustCompile(`^sources/([0-9A-Za-z_-]+/)*[0-9a-f]{64}$`)

func (in *Install) waymarksAt(id string) string {
	return filepath.Join(in.dir, WaymarksFolder, id)
}

// removeWaymarks deletes the Waymarks Keystone ran for a person who is gone,
// and returns what it could not delete, or "".
func (in *Install) removeWaymarks(id string) string {
	at := in.waymarksAt(id)
	all := []string{at, at + ".new", at + ".json", at + ".json.tmp", at + ".pid"}
	old, _ := filepath.Glob(at + replacedMark + "*") // a restore set these aside
	for _, one := range append(all, old...) {
		if os.RemoveAll(one) != nil {
			return one
		}
	}
	return ""
}

// hasWaymarks says Keystone made this person a Waymarks.
func (in *Install) hasWaymarks(id string) (bool, error) {
	_, err := os.Lstat(filepath.Join(in.waymarksAt(id), waymarksDB))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// backupWaymarks adds a person's Waymarks to a backup. The instance may be
// running: its database is copied by SQLite as one snapshot, into work,
// which is a folder the caller made and removes.
func (in *Install) backupWaymarks(id, work string, add func(name string, size int64, mod time.Time, r io.Reader) error) error {
	at := in.waymarksAt(id)
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(at, waymarksDB))+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	snapshot := filepath.Join(work, waymarksDB)
	_, err = db.Exec("VACUUM INTO ?", snapshot)
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("the Waymarks of tenant %s could not be copied: %w", id, err)
	}
	put := func(path, name string) error {
		return addFile(path, func(size int64, mod time.Time, r io.Reader) error { return add(name, size, mod, r) })
	}
	// The record is there once the instance has been started. Without it a
	// restore would take the address in the person's settings for a
	// Waymarks of their own.
	if err := put(at+".json", waymarksRecord); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := put(snapshot, waymarksPrefix+waymarksDB); err != nil {
		return err
	}
	// The sources are listed after the copy: Waymarks stores a file before
	// its record, so every record in the copy has its file here.
	root, err := os.OpenRoot(at)
	if err != nil {
		return err
	}
	defer root.Close()
	fsys := root.FS()
	err = fs.WalkDir(fsys, "sources", func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || d.IsDir() || !d.Type().IsRegular() || !sourceName.MatchString(p) {
			return err
		}
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return err
		}
		return add(waymarksPrefix+p, fi.Size(), fi.ModTime(), f)
	})
	return err
}

// waymarksEntry says whether a backup's entry belongs to the person's
// Waymarks, and refuses one that a backup never takes.
func waymarksEntry(name string, dir bool, size int64) (bool, error) {
	rel, ok := strings.CutPrefix(name, waymarksPrefix)
	if name != waymarksRecord && !ok {
		return false, nil
	}
	switch {
	case dir, name == waymarksRecord && size > maxRecord, ok && rel != waymarksDB && !sourceName.MatchString(rel):
		return true, damaged("it holds %s, which a backup never takes", name)
	}
	return true, nil
}

// placeWaymarks puts the Waymarks restored into stage in place, once the
// person is. An empty stage is a backup that holds none. One
// that was there is never deleted: it is moved aside, and its place returned.
func (in *Install) placeWaymarks(stage, id string) (aside string, err error) {
	at := in.waymarksAt(id)
	if _, err := os.Lstat(at); err == nil {
		aside = at + replacedMark + time.Now().UTC().Format("20060102-150405")
		if err := os.Rename(at, aside); err != nil {
			return "", err
		}
	}
	// What was kept about the old one is not true of the new one.
	if err := os.RemoveAll(at + ".json"); err != nil {
		return aside, err
	}
	if stage == "" {
		return aside, nil
	}
	if err := os.Rename(filepath.Join(stage, waymarksRecord), at+".json"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return aside, err
	}
	return aside, os.Rename(filepath.Join(stage, WaymarksFolder), at)
}
