package adminapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/nightly"
	"keystone/internal/tenant"
	"keystone/settings"
)

// The admin names a folder, makes a key and backs everyone up. The private
// half is said once, opens what was made, and is nowhere in the data folder.
func TestNightlyBackupsAreSetUp(t *testing.T) {
	g := newRig(t, false)
	t.Cleanup(func() { settings.UseInstalled(nil) })
	keeper := nightly.New(g.in, nil, nil, func(*tenant.Store) (bool, error) { return false, nil })
	g.routes = append(g.routes, BackupRoutes(BackupOptions{View: adminview.New(g.in), Keeper: keeper})...)
	var err error
	if g.h, err = api.Handler(api.Options{Install: g.in, MaxBodyBytes: 1 << 16, Heartbeat: time.Second, Admin: g.o}, g.routes); err != nil {
		t.Fatal(err)
	}
	const path = api.AdminPrefix + "backups"
	admin, _ := g.adminSignIn(SignInBody{Account: g.admin.Name, Password: passwordAdmin})
	person := g.personSignIn(g.one, passwordOne)
	for _, call := range [][2]string{{"GET", path}, {"PUT", path}, {"POST", path + "/key"}, {"POST", path + "/run"}} {
		if rec := g.do(call[0], call[1], person, "", map[string]string{}); rec.Code != http.StatusForbidden {
			t.Errorf("a person's %s %s answered %d", call[0], call[1], rec.Code)
		}
	}
	status := func(rec interface{ Result() *http.Response }, into any) int {
		res := rec.Result()
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(into); err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	var said api.ErrorBody
	if code := status(g.do("POST", path+"/run", "", admin, nil), &said); code != http.StatusConflict || said.Code != "off" {
		t.Fatalf("with nothing set, a run answered %d %+v", code, said)
	}
	for body, want := range map[string]string{`{"folder":"backups"}`: "bad_folder", `{"at":"late"}`: "bad_time", `{"keep":0}`: "bad_keep"} {
		if code := status(g.do("PUT", path, "", admin, json.RawMessage(body)), &said); code != http.StatusBadRequest || said.Code != want {
			t.Errorf("%s answered %d %s", body, code, said.Code)
		}
	}
	folder := t.TempDir()
	var st nightly.Status
	if code := status(g.do("PUT", path, "", admin, map[string]any{"folder": folder, "at": "02:30", "keep": 7}), &st); code != http.StatusOK || st.On || st.Folder != folder || st.At != "02:30" || st.Keep != 7 {
		t.Fatalf("the folder answered %d %+v", code, st)
	}
	var key BackupKeyReply
	if code := status(g.do("POST", path+"/key", "", admin, nil), &key); code != http.StatusOK || !key.Backups.On || !strings.HasPrefix(key.PrivateKey, "ksb-private-") {
		t.Fatalf("the key answered %d, on %v", code, key.Backups.On)
	}
	if err := keeper.Run(t.Context(), time.Time{}); err != nil {
		t.Fatal(err)
	}
	if code := status(g.do("GET", path, "", admin, nil), &st); code != http.StatusOK || st.Files != 2 || st.Made.IsZero() {
		t.Fatalf("the status is %d %+v", code, st)
	}
	made, err := filepath.Glob(filepath.Join(folder, "keystone-"+g.one+"-*.ksb"))
	if err != nil || len(made) != 1 {
		t.Fatalf("the folder holds %v, %v", made, err)
	}
	f, err := os.Open(made[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := tenant.CheckBackup(f, key.PrivateKey); err != nil {
		t.Error(err)
	}
	err = filepath.WalkDir(g.in.Dir(), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		if strings.Contains(string(raw), key.PrivateKey) {
			t.Errorf("%s holds the private key", d.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
