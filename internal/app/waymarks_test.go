package app

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"keystone/internal/api"
	"keystone/internal/backup"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/secrets"
	"keystone/internal/signin"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// The whole of P12-06 with a real Waymarks: a person who chose one has it,
// connected, after the server starts, and it answers Keystone's reader. It
// runs only when KEYSTONE_WAYMARKS_BIN names the program, so verify needs none.
func TestAPersonWhoChoseItHasARealWaymarks(t *testing.T) {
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
	s, err := in.Store(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, knowledge.SettingAdapter, waymarks.Name); err != nil {
		t.Fatal(err)
	}
	s.Close()
	log := &bytes.Buffer{}
	// Made on the first start, and started again on the second.
	h, stop := startWithWaymarks(t, in, bin, log)
	var source knowledge.Source
	withPersonsStore(t, in, p.ID, log, func(ctx context.Context, store knowledge.Store) (err error) {
		source, err = store.AddSource(ctx, knowledge.NewSource{Space: "personal", Name: "An invented note", Facts: []knowledge.Fact{{Text: "The invented boat is blue."}}})
		return err
	})
	opensInsideKeystone(t, h, in, p.ID)
	stop()
	_, stop = startWithWaymarks(t, in, bin, log)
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
	_, stopOther := startWithWaymarks(t, other, bin, log)
	withPersonsStore(t, other, p.ID, log, kept)
	withPersonsStore(t, in, p.ID, log, kept)
	stopOther()
	stop()
	if strings.Contains(log.String(), "connecting to it") {
		t.Errorf("the log: %s", log)
	}
}

// startWithWaymarks starts a server that offers everyone a Waymarks.
func startWithWaymarks(t *testing.T, in *tenant.Install, bin string, log *bytes.Buffer) (http.Handler, func()) {
	t.Helper()
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	c.Install, c.Log = in, log
	c.Waymarks.On, c.Waymarks.Program, c.Waymarks.Every = func() bool { return true }, bin, 100*time.Millisecond
	h, stop, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	stop = sync.OnceFunc(stop)
	t.Cleanup(stop)
	return h, stop
}

// opensInsideKeystone reads the real Waymarks' page and its first call as a
// signed-in person's browser does.
func opensInsideKeystone(t *testing.T, h http.Handler, in *tenant.Install, id string) {
	t.Helper()
	s, err := in.Store(id)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	const password = "an invented person's phrase"
	if err := signin.SetPassword(s, password, c.SignIn); err != nil {
		t.Fatal(err)
	}
	token, _, err := signin.SignIn(s, password, c.SignIn)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/waymarks/":                    `name="waymarks-api" content="/api/v1/waymarks"`,
		"/api/v1/waymarks":              `"open":"/waymarks/"`,
		"/api/v1/waymarks/v1/whoami":    `"owner"`,
		"/api/v1/waymarks/v1/sources":   "An invented note",
		"/api/v1/waymarks/v1/not-there": "not",
	} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: api.CookieName, Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d, no %s in %s", path, w.Code, want, w.Body)
		}
	}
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
