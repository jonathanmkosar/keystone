// Package nightly backs everyone up each night by itself (P13-06, decision
// 1130): one file for each person, in the folder the admin named, sealed to
// a public key whose private half is not on this machine. The newest few of
// each person's are kept.
//
// It is off until the install has both a folder and a key.
// docs/architecture/backup.md describes it.
package nightly

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/api"
	"keystone/internal/backup"
	"keystone/internal/problems"
	"keystone/internal/tenant"
	"keystone/settings"
)

// The settings.
const (
	KeyFolder = "backup.nightly_folder"
	KeyPublic = "backup.nightly_key"
	KeyAt     = "backup.nightly_at"
	KeyKeep   = "backup.nightly_keep"
	KeyRetry  = "backup.nightly_retry"

	// Problem is the key of what a person is told when theirs was not made.
	Problem = "backup.nightly"

	stamp   = "20060102-150405"
	suffix  = ".ksb"
	partial = ".partial"
)

// ErrRunning says a backup is being made now.
var ErrRunning = errors.New("a backup is being made now")

// ErrOff says there is no folder or no key yet.
var ErrOff = errors.New("nightly backups need a folder and a key first")

// Goer runs a function until the server stops, and is waited for.
type Goer interface {
	Go(f func(ctx context.Context)) bool
}

// Keeper makes the backups of one install.
type Keeper struct {
	in  *tenant.Install
	log *api.Log
	now func() time.Time
	g   Goer
	// invented says a person is the test tenant, who has no backup.
	invented func(*tenant.Store) (bool, error)

	mu      sync.Mutex
	running bool
	last    record
	read    bool
}

// record is what the last try came to, kept in the data folder so a restart
// does not make a second backup in one night.
type record struct {
	Tried time.Time `json:"tried,omitzero"`
	// Made is when a try last backed everyone up.
	Made    time.Time `json:"made,omitzero"`
	Problem string    `json:"problem,omitempty"`
}

// New returns the keeper. now may be nil. invented says whether a store is
// the test tenant's: it is given, not imported, since the admin's routes
// reach this package and may reach none that holds a person's content.
func New(in *tenant.Install, log *api.Log, now func() time.Time, invented func(*tenant.Store) (bool, error)) *Keeper {
	if now == nil {
		now = time.Now
	}
	return &Keeper{in: in, log: log, now: now, invented: invented}
}

type config struct {
	folder, key string
	at          int // minutes after midnight, on this machine's clock
	keep        int
	retry       time.Duration
}

func (c config) on() bool { return c.folder != "" && c.key != "" }

func readConfig() config {
	reg, err := settings.Registry()
	if err != nil {
		return config{}
	}
	get := func(key string) string {
		st, _ := settings.Lookup(reg, key)
		return strings.TrimSpace(settings.DefaultFor(st))
	}
	c := config{folder: get(KeyFolder), key: get(KeyPublic), at: 3 * 60, keep: 14, retry: time.Hour}
	if m, ok := Minutes(get(KeyAt)); ok {
		c.at = m
	}
	if n, err := strconv.Atoi(get(KeyKeep)); err == nil && n > 0 {
		c.keep = n
	}
	if d, err := time.ParseDuration(get(KeyRetry)); err == nil && d >= time.Minute {
		c.retry = d
	}
	return c
}

// Minutes reads a time of day, such as 03:00, as minutes after midnight.
func Minutes(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), err == nil
}

// due says whether a backup is to be made now: one has not been tried since
// the last time of day it was to be made, or the last try failed and has
// waited long enough.
func (c config) due(last record, now time.Time) bool {
	if last.Problem != "" && now.Sub(last.Tried) >= c.retry {
		return true
	}
	return last.Tried.Before(c.since(now))
}

// since is when tonight's backups were first to be made: the last time of
// day of the setting that has passed.
func (c config) since(now time.Time) time.Time {
	at := time.Date(now.Year(), now.Month(), now.Day(), c.at/60, c.at%60, 0, 0, now.Location())
	if now.Before(at) {
		at = at.AddDate(0, 0, -1)
	}
	return at
}

// Start looks once a minute whether a backup is due, until the server stops.
func (k *Keeper) Start(g Goer) bool {
	k.g = g
	return g.Go(func(ctx context.Context) {
		for {
			if c := readConfig(); c.on() && c.due(k.lastTry(), k.now()) {
				if err := k.Run(ctx, c.since(k.now())); err != nil && ctx.Err() == nil {
					k.log.Printf("nightly backup: %v", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Minute):
			}
		}
	})
}

// RunSoon starts a backup now and does not wait for it.
func (k *Keeper) RunSoon() error {
	if !readConfig().on() {
		return ErrOff
	}
	k.mu.Lock()
	busy := k.running
	k.mu.Unlock()
	if busy {
		return ErrRunning
	}
	if k.g == nil || !k.g.Go(func(ctx context.Context) {
		if err := k.Run(ctx, time.Time{}); err != nil && ctx.Err() == nil {
			k.log.Printf("nightly backup: %v", err)
		}
	}) {
		return errors.New("the server is stopping")
	}
	return nil
}

// Run backs up everyone now. What went wrong for one person does not keep
// the others from theirs; it is on that person's list of problems, and all
// of it is returned. With since, a person who has a backup from then or later
// is left as they are, so trying again for one does not make the others' twice.
func (k *Keeper) Run(ctx context.Context, since time.Time) error {
	c := readConfig()
	if !c.on() {
		return ErrOff
	}
	k.mu.Lock()
	if k.running {
		k.mu.Unlock()
		return ErrRunning
	}
	k.running = true
	k.mu.Unlock()
	start := k.now().UTC()
	k.lastTry()

	// The walk says who it did not work for, and why, a line each.
	var failed []error
	where := CheckFolder(k.in.Dir(), c.folder)
	if _, err := k.in.Each(ctx, tenant.Walk{What: "backing up", Held: tenant.NeverHeld, Logf: func(format string, args ...any) {
		failed = append(failed, fmt.Errorf(format, args...))
	}}, func(ctx context.Context, t tenant.Tenant, s *tenant.Store) error {
		skip, err := false, where
		if err == nil {
			skip, err = k.one(t.ID, s, c, start, since)
		}
		if !skip {
			k.tell(ctx, t.ID, s, err != nil)
		}
		return err
	}); err != nil {
		failed = append(failed, errors.New("the server stopped before it was done"))
	}
	if where != nil {
		failed = []error{where}
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	k.running = false
	k.last.Tried, k.last.Problem = start, ""
	err := errors.Join(failed...)
	if err != nil {
		k.last.Problem = sentence(failed)
	} else {
		k.last.Made = start
	}
	if werr := k.write(); werr != nil {
		k.log.Printf("nightly backup: what it came to could not be kept: %v", werr)
	}
	return err
}

func sentence(failed []error) string {
	if len(failed) == 1 {
		return failed[0].Error()
	}
	return fmt.Sprintf("%s (and %d more)", failed[0], len(failed)-1)
}

// one makes one person's backup and removes their oldest. The test tenant
// has none: all of it is invented.
func (k *Keeper) one(id string, s *tenant.Store, c config, at, since time.Time) (skip bool, err error) {
	test, err := k.invented(s)
	if err != nil || test {
		return test, err
	}
	if !since.IsZero() {
		had, err := files(c.folder, id)
		if err != nil {
			return false, err
		}
		if len(had) > 0 {
			if last, _ := madeAt(had[0].Name(), id); !last.Before(since) {
				return false, nil
			}
		}
	}
	// What a try that was killed left. The name says it is ours, and this
	// person's.
	if left, err := filepath.Glob(filepath.Join(c.folder, prefix(id)+"*"+suffix+partial)); err == nil {
		for _, l := range left {
			os.Remove(l)
		}
	}
	name := filepath.Join(c.folder, prefix(id)+at.UTC().Format(stamp)+suffix)
	if err := write(name, func(f *os.File) (func(*os.File) error, error) {
		_, check, err := k.in.BackupTo(id, f, c.key)
		if err != nil {
			return nil, err
		}
		return func(f *os.File) error { return check(f) }, nil
	}); err != nil {
		return false, err
	}
	return false, prune(c.folder, id, c.keep)
}

// write makes a file whole or not at all: beside its name first, read back
// through, and only then given its name.
func write(name string, fill func(*os.File) (check func(*os.File) error, err error)) error {
	f, err := os.OpenFile(name+partial, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer os.Remove(name + partial) // gone already when all went well
	defer f.Close()
	check, err := fill(f)
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	if err := check(f); err != nil {
		return fmt.Errorf("the backup does not read back, so it was removed: %w", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(name+partial, name)
}

func prefix(id string) string { return "keystone-" + id + "-" }

// madeAt reads the time out of a file's name, if it is one of ours for id.
func madeAt(name, id string) (time.Time, bool) {
	rest, ours := strings.CutPrefix(name, prefix(id))
	rest, whole := strings.CutSuffix(rest, suffix)
	at, err := time.Parse(stamp, rest)
	return at, ours && whole && err == nil
}

// isBackup says whether a file's name is one of ours, whoever's it is.
func isBackup(name string) bool {
	rest, ours := strings.CutPrefix(name, "keystone-")
	id := len(rest) - len("-"+stamp+suffix)
	if !ours || id < 1 {
		return false
	}
	_, ours = madeAt(name, rest[:id])
	return ours
}

// files lists a person's backups in the folder, the newest first.
func files(folder, id string) ([]fs.DirEntry, error) {
	all, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var out []fs.DirEntry
	for _, e := range all {
		if _, ours := madeAt(e.Name(), id); ours && e.Type().IsRegular() {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(b.Name(), a.Name()) })
	return out, nil
}

// prune removes a person's backups past the newest keep days that have any,
// and nothing else in the folder. It goes by days, so backing up by hand a
// few times does not push out the nights before.
func prune(folder, id string, keep int) error {
	all, err := files(folder, id)
	if err != nil {
		return err
	}
	days, day := 0, ""
	for _, e := range all {
		at, _ := madeAt(e.Name(), id)
		if d := at.Format(time.DateOnly); d != day {
			days, day = days+1, d
		}
		if days <= keep {
			continue
		}
		if err := os.Remove(filepath.Join(folder, e.Name())); err != nil {
			return fmt.Errorf("an old backup could not be removed: %w", err)
		}
	}
	return nil
}

// tell puts what happened on the person's own list. It does not say where
// backups go: that is the admin's.
func (k *Keeper) tell(ctx context.Context, id string, s *tenant.Store, failed bool) {
	var err error
	if failed {
		err = problems.Raise(ctx, s, Problem, "Your nightly backup was not made. The admin's Backups page says why.", "", k.now())
	} else {
		_, err = problems.End(ctx, s, Problem, k.now())
	}
	if err != nil {
		k.log.Printf("nightly backup: tenant %s: telling them: %v", id, err)
	}
}

// CheckFolder says why backups cannot go to a folder. It is never made here:
// one that is missing may be a disk that is not plugged in.
func CheckFolder(data, folder string) error {
	if !filepath.IsAbs(folder) {
		return errors.New("write the folder's whole path, from the start of the disk")
	}
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return errors.New("there is no such folder. Make it, or plug in the disk it is on")
	}
	if fi, err := os.Stat(real); err != nil || !fi.IsDir() {
		return errors.New("that is not a folder")
	}
	if data, err = filepath.Abs(data); err == nil {
		data, err = filepath.EvalSymlinks(data)
	}
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(data, real); err == nil && filepath.IsLocal(rel) {
		return errors.New("that is inside Keystone's own data folder, which a backup is there to outlive")
	}
	f, err := os.CreateTemp(real, ".keystone-check-")
	if err != nil {
		return errors.New("Keystone may not write in that folder")
	}
	f.Close()
	return os.Remove(f.Name())
}

// CheckFolder says why this install's backups cannot go to a folder.
func (k *Keeper) CheckFolder(folder string) error { return CheckFolder(k.in.Dir(), folder) }

// Status is how nightly backups stand, for the admin.
type Status struct {
	// On says there is a folder and a key.
	On     bool   `json:"on"`
	Folder string `json:"folder"`
	KeySet bool   `json:"key_set"`
	// At is the time of day, on the server's own clock.
	At      string `json:"at"`
	Keep    int    `json:"keep"`
	Running bool   `json:"running"`
	// Made is when everyone was last backed up, Tried when it was last
	// tried, and Problem why the last try did not do it for all.
	Made    time.Time `json:"made,omitzero"`
	Tried   time.Time `json:"tried,omitzero"`
	Problem string    `json:"problem,omitempty"`
	// Files and Bytes count what is in the folder now.
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// Status reads how it stands.
func (k *Keeper) Status() Status {
	c, last := readConfig(), k.lastTry()
	k.mu.Lock()
	out := Status{On: c.on(), Folder: c.folder, KeySet: c.key != "", At: fmt.Sprintf("%02d:%02d", c.at/60, c.at%60), Keep: c.keep,
		Running: k.running, Made: last.Made, Tried: last.Tried, Problem: last.Problem}
	k.mu.Unlock()
	if c.folder == "" {
		return out
	}
	all, err := os.ReadDir(c.folder)
	if err != nil {
		return out // the next try says why
	}
	for _, e := range all {
		if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() && isBackup(e.Name()) {
			out.Files++
			out.Bytes += fi.Size()
		}
	}
	return out
}

// CheckKey says why a public key cannot be sealed to.
func CheckKey(public string) error { return backup.CheckPublicKey(public) }

func (k *Keeper) file() string { return filepath.Join(k.in.Dir(), "backups", "nightly.json") }

func (k *Keeper) lastTry() record {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.read {
		k.read = true
		if raw, err := os.ReadFile(k.file()); err == nil {
			_ = json.Unmarshal(raw, &k.last) // one that does not read is as none: a backup is made
		}
	}
	return k.last
}

// write keeps the record. k.mu is held.
func (k *Keeper) write() error {
	raw, err := json.Marshal(k.last)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(k.file()), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(k.file()+partial, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(k.file()+partial, k.file())
}
