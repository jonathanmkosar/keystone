package app

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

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
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	c.Install, c.Log = in, &log
	c.Waymarks.On, c.Waymarks.Program, c.Waymarks.Every = true, bin, 100*time.Millisecond
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for round := range 2 { // made, then started again
		_, stop, err := Open(c)
		if err != nil {
			t.Fatal(err)
		}
		pages := -1
		for end := time.Now().Add(30 * time.Second); pages < 0 && time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			s, err := in.Store(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if v, _ := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter); v == waymarks.Name {
				if store, err := knowledge.Open(ctx, waymarks.Name, s); err == nil {
					if entries, err := store.Catalog(ctx); err == nil {
						pages = len(entries)
					}
					store.Close()
				}
			}
			s.Close()
		}
		stop()
		if pages < 0 {
			t.Fatalf("round %d: the person's Waymarks does not answer Keystone: %s", round, log.String())
		}
	}
}
