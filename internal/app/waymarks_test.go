package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"keystone/internal/backup"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// The whole of P12-06 with a real Waymarks: a person with no memory has one,
// connected, after the server starts, and it answers Keystone's reader. It
// runs only when KEYSTONE_WAYMARKS_BIN names the program, so verify needs none.
func TestEveryoneIsGivenARealWaymarks(t *testing.T) {
	bin := strings.TrimSpace(os.Getenv("KEYSTONE_WAYMARKS_BIN"))
	if bin == "" {
		t.Skip("no real Waymarks: set KEYSTONE_WAYMARKS_BIN to the path of a Waymarks program")
	}
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	p, err := in.Create("Test Person")
	if err != nil {
		t.Fatal(err)
	}
	log := &bytes.Buffer{}
	// Made on the first start, and started again on the second.
	stop := startWithWaymarks(t, in, bin, log)
	var source knowledge.Source
	withPersonsStore(t, in, p.ID, log, func(ctx context.Context, store knowledge.Store) (err error) {
		source, err = store.AddSource(ctx, knowledge.NewSource{Space: "personal", Name: "An invented note", Facts: []knowledge.Fact{{Text: "The invented boat is blue."}}})
		return err
	})
	stop()
	stop = startWithWaymarks(t, in, bin, log)
	kept := func(ctx context.Context, store knowledge.Store) error {
		got, err := store.ReadSource(ctx, source.ID)
		if err == nil && !strings.Contains(got.Text, "The invented boat is blue.") {
			err = errors.New("the source reads " + got.Text)
		}
		return err
	}
	withPersonsStore(t, in, p.ID, log, kept)

	// A backup made while it runs brings it to another install, where it
	// runs, and Keystone knows it, with nothing to connect.
	var file bytes.Buffer
	const passphrase = "an invented passphrase"
	info, err := in.Backup(p.ID, &file, passphrase, tenant.BackupOptions{Rounds: backup.MinRounds, MinPassphrase: 12})
	if err != nil || !info.Waymarks {
		t.Fatalf("%+v %v", info, err)
	}
	other, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Restore(bytes.NewReader(file.Bytes()), passphrase, tenant.RestoreOptions{}); err != nil {
		t.Fatal(err)
	}
	stopOther := startWithWaymarks(t, other, bin, log)
	withPersonsStore(t, other, p.ID, log, kept)
	withPersonsStore(t, in, p.ID, log, kept)
	stopOther()
	stop()
	if strings.Contains(log.String(), "connecting to it") {
		t.Errorf("the log: %s", log)
	}
}

// startWithWaymarks starts a server that gives everyone a Waymarks.
func startWithWaymarks(t *testing.T, in *tenant.Install, bin string, log *bytes.Buffer) func() {
	t.Helper()
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	c.Install, c.Log = in, log
	c.Waymarks.On, c.Waymarks.Program, c.Waymarks.Every = true, bin, 100*time.Millisecond
	_, stop, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	stop = sync.OnceFunc(stop)
	t.Cleanup(stop)
	return stop
}

// withPersonsStore runs f on the person's store as a chat opens it, as soon
// as it is their Waymarks and f goes well.
func withPersonsStore(t *testing.T, in *tenant.Install, id string, log *bytes.Buffer, f func(context.Context, knowledge.Store) error) {
	t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	try := func() error {
		s, err := in.Store(id)
		if err != nil {
			return err
		}
		defer s.Close()
		if v, err := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter); err != nil || v != waymarks.Name {
			return errors.New("the person's store is " + v)
		}
		store, err := knowledge.Open(ctx, waymarks.Name, s)
		if err != nil {
			return err
		}
		defer store.Close()
		return f(ctx, store)
	}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if err = try(); err == nil {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the person's Waymarks does not serve Keystone: %v", err)
		}
	}
}
