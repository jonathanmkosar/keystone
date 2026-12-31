package nightly

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keystone/internal/backup"
	"keystone/internal/problems"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
	"keystone/settings"
)

type rig struct {
	t       *testing.T
	in      *tenant.Install
	k       *Keeper
	now     time.Time
	folder  string
	private string
	id      string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	one, err := in.Create("Invented Person")
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := backup.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	g := &rig{t: t, in: in, folder: t.TempDir(), private: private, id: one.ID, now: time.Date(2026, 3, 4, 3, 0, 0, 0, time.Local)}
	g.k = New(in, nil, func() time.Time { return g.now }, testtenant.IsTest)
	g.set(map[string]string{KeyFolder: g.folder, KeyPublic: public, KeyKeep: "3"})
	t.Cleanup(func() { settings.UseInstalled(nil) })
	return g
}

func (g *rig) set(more map[string]string) {
	all := settings.Installed()
	if all == nil {
		all = map[string]string{}
	}
	for k, v := range more {
		all[k] = v
	}
	settings.UseInstalled(all)
}

func (g *rig) names() []string {
	all, err := os.ReadDir(g.folder)
	if err != nil {
		g.t.Fatal(err)
	}
	var out []string
	for _, e := range all {
		out = append(out, e.Name())
	}
	return out
}

func (g *rig) onList() bool {
	s, err := g.in.Store(g.id)
	if err != nil {
		g.t.Fatal(err)
	}
	defer s.Close()
	all, err := problems.List(context.Background(), s)
	if err != nil {
		g.t.Fatal(err)
	}
	return len(all) == 1 && all[0].Key == Problem
}

func TestANightsBackupOpensWithThePrivateKeyAlone(t *testing.T) {
	g := newRig(t)
	if err := g.k.Run(context.Background(), time.Time{}); err != nil {
		t.Fatal(err)
	}
	names := g.names()
	if len(names) != 1 || !strings.HasPrefix(names[0], "keystone-"+g.id+"-2026") {
		t.Fatalf("the folder holds %v", names)
	}
	open := func(with string) error {
		f, err := os.Open(filepath.Join(g.folder, names[0]))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		got, err := tenant.CheckBackup(f, with)
		if err == nil && got.Tenant.ID != g.id {
			err = fmt.Errorf("it is of %s", got.Tenant.ID)
		}
		return err
	}
	if err := open(g.private); err != nil {
		t.Fatal(err)
	}
	_, another, _ := backup.NewKey()
	for _, with := range []string{another, "a passphrase", settings.Installed()[KeyPublic]} {
		if open(with) == nil {
			t.Error("it opened with something other than its private key")
		}
	}
	if st := g.k.Status(); !st.On || !st.KeySet || st.Files != 1 || st.Problem != "" || !st.Made.Equal(g.now) {
		t.Errorf("the status is %+v", st)
	}
}

func TestOldDaysGoAndOtherFilesStay(t *testing.T) {
	g := newRig(t)
	for _, name := range []string{"holiday.txt", "keystone-0000000000000000-20250101-030000.ksb", "keystone-" + g.id + "-notes.ksb", "keystone-" + g.id + "-20260101-030000.ksb.partial"} {
		if err := os.WriteFile(filepath.Join(g.folder, name), []byte("invented"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		for range 2 { // twice a day is one day
			if err := g.k.Run(context.Background(), time.Time{}); err != nil {
				t.Fatal(err)
			}
			g.now = g.now.Add(time.Minute)
		}
		g.now = g.now.AddDate(0, 0, 1)
	}
	if names := g.names(); len(names) != 3+3*2 {
		t.Errorf("the folder holds %v", names)
	}
}

func TestAMissingFolderIsSaidAndTriedAgain(t *testing.T) {
	g := newRig(t)
	away := g.folder + "-away"
	if err := os.Rename(g.folder, away); err != nil {
		t.Fatal(err)
	}
	c := readConfig()
	if err := g.k.Run(context.Background(), c.since(g.now)); err == nil {
		t.Fatal("a backup into no folder was said to be made")
	}
	if _, err := os.Stat(g.folder); err == nil {
		t.Error("the folder was made: a disk that is not plugged in would be hidden by it")
	}
	if !g.onList() || g.k.Status().Problem == "" {
		t.Error("nobody was told")
	}
	if c.due(g.k.lastTry(), g.now.Add(30*time.Minute)) || !c.due(g.k.lastTry(), g.now.Add(time.Hour)) {
		t.Error("it is not tried again after an hour")
	}
	if err := os.Rename(away, g.folder); err != nil {
		t.Fatal(err)
	}
	g.now = g.now.Add(time.Hour)
	// A restart reads what happened from the data folder.
	g.k = New(g.in, nil, func() time.Time { return g.now }, testtenant.IsTest)
	if g.k.Status().Problem == "" {
		t.Error("a restart forgot the failure")
	}
	for range 2 { // the second finds tonight's there
		if err := g.k.Run(context.Background(), c.since(g.now)); err != nil {
			t.Fatal(err)
		}
		g.now = g.now.Add(time.Hour)
	}
	if g.onList() || len(g.names()) != 1 {
		t.Errorf("the problem stays, or the folder holds %v", g.names())
	}
}

func TestWhenItIsDue(t *testing.T) {
	c := config{at: 3 * 60, retry: time.Hour}
	day := func(d, h, m int) time.Time { return time.Date(2026, 3, d, h, m, 0, 0, time.Local) }
	for _, x := range []struct {
		tried, now time.Time
		want       bool
	}{
		{time.Time{}, day(4, 12, 0), true}, // just set up
		{day(4, 12, 0), day(5, 2, 59), false},
		{day(4, 12, 0), day(5, 3, 0), true},
		{day(5, 3, 0), day(5, 23, 0), false},
		{day(5, 3, 0), day(9, 1, 0), true}, // it was off
	} {
		if got := c.due(record{Tried: x.tried}, x.now); got != x.want {
			t.Errorf("tried %v, now %v: due is %v", x.tried, x.now, got)
		}
	}
}

func TestTheFolderIsChecked(t *testing.T) {
	g := newRig(t)
	inside := filepath.Join(g.in.Dir(), "backups")
	file := filepath.Join(g.folder, "a.txt")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(g.folder, "link")
	if err := os.Symlink(inside, link); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "backups", "~/backups", filepath.Join(g.folder, "none"), file, inside, g.in.Dir(), link} {
		if CheckFolder(g.in.Dir(), bad) == nil {
			t.Errorf("%q is taken", bad)
		}
	}
	if err := CheckFolder(g.in.Dir(), g.folder); err != nil {
		t.Error(err)
	}
	settings.UseInstalled(nil)
	if err := g.k.Run(context.Background(), time.Time{}); err != ErrOff {
		t.Errorf("with nothing set it says %v", err)
	}
}
