package tenant

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keystone/internal/secrets"
)

// Every name and address here is invented.

func names(in *Install) map[string]string {
	out := map[string]string{}
	for _, t := range in.Tenants() {
		out[t.ID] = t.Name
	}
	return out
}

func asideFolders(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "tenants"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

// A rename changes the label and nothing else, and is there after the
// install is opened again.
func TestRenameChangesTheNameAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	in, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	one, err := in.Create("Rename Person One")
	if err != nil {
		t.Fatal(err)
	}
	two, err := in.Create("Rename Person Two")
	if err != nil {
		t.Fatal(err)
	}
	if err := in.SetEmail(one.ID, "one@rename.example"); err != nil {
		t.Fatal(err)
	}
	got, err := in.Rename(one.ID, "  Rename Person Renamed  ")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Rename Person Renamed" || got.ID != one.ID || !got.Created.Equal(one.Created) {
		t.Errorf("Rename returned %+v", got)
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", maxNameLength+1)} {
		if _, err := in.Rename(one.ID, name); err == nil {
			t.Errorf("Rename took the name %q", name)
		}
	}
	if _, err := in.Rename("0123456789abcdef", "Nobody"); !errors.Is(err, ErrNoTenant) {
		t.Errorf("renaming a person who is not there: %v", err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	have := names(again)
	if have[one.ID] != "Rename Person Renamed" || have[two.ID] != "Rename Person Two" || len(have) != 2 {
		t.Errorf("after a rename the list is %v", have)
	}
	emails, err := again.Emails()
	if err != nil {
		t.Fatal(err)
	}
	if emails[one.ID] != "one@rename.example" {
		t.Errorf("a rename lost the person's email: %v", emails)
	}
	s, err := again.Store(one.ID)
	if err != nil {
		t.Fatalf("the renamed person does not open: %v", err)
	}
	s.Close()
}

// A removed person is gone from the list, the emails and the disk; the
// others are as they were; fields this package does not own are kept.
func TestRemoveTakesThePersonTheirEmailAndTheirFolder(t *testing.T) {
	dir := t.TempDir()
	k := secrets.NewMemoryKeeper()
	in, err := OpenWithKeeper(dir, k)
	if err != nil {
		t.Fatal(err)
	}
	in.EncryptAtRest(AtRest{On: true})
	keep, err := in.Create("Remove Person Kept")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := in.Create("Remove Person Gone") // sealed: removing needs no key
	if err != nil {
		t.Fatal(err)
	}
	for id, email := range map[string]string{keep.ID: "kept@remove.example", gone.ID: "gone@remove.example"} {
		if err := in.SetEmail(id, email); err != nil {
			t.Fatal(err)
		}
	}
	gs, err := in.Store(gone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := gs.Secrets().Set("provider.invented", "an invented value"); err != nil {
		t.Fatal(err)
	}
	if err := gs.Close(); err != nil {
		t.Fatal(err)
	}
	if err := in.ChangeInstallValues(SettingsField, func(v map[string]string) error { v["invented.key"] = "kept"; return nil }); err != nil {
		t.Fatal(err)
	}

	if _, err := in.Remove("0123456789abcdef"); !errors.Is(err, ErrNoTenant) {
		t.Errorf("removing a person who is not there: %v", err)
	}
	res, err := in.Remove(gone.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Tenant.ID != gone.ID || res.Tenant.Name != "Remove Person Gone" || res.Leftover != "" {
		t.Errorf("Remove returned %+v", res)
	}
	if _, err := os.Lstat(filepath.Join(dir, "tenants", gone.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the removed person's folder is still there: %v", err)
	}
	if left := asideFolders(t, dir); len(left) != 0 {
		t.Errorf("a folder was left aside: %v", left)
	}
	if _, err := in.Store(gone.ID); err == nil {
		t.Error("the removed person still opens")
	}
	if _, err := in.Remove(gone.ID); !errors.Is(err, ErrNoTenant) {
		t.Errorf("removing a person twice: %v", err)
	}

	// Opened again, as after a restart.
	again, err := OpenWithKeeper(dir, k)
	if err != nil {
		t.Fatal(err)
	}
	if have := names(again); len(have) != 1 || have[keep.ID] != "Remove Person Kept" {
		t.Errorf("after a removal the list is %v", have)
	}
	emails, err := again.Emails()
	if err != nil {
		t.Fatal(err)
	}
	if len(emails) != 1 || emails[keep.ID] != "kept@remove.example" {
		t.Errorf("after a removal the emails are %v", emails)
	}
	raw, err := os.ReadFile(filepath.Join(dir, registryFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), gone.ID) || strings.Contains(string(raw), "gone@remove.example") {
		t.Errorf("keystone.json still names the removed person:\n%s", raw)
	}
	values, err := again.InstallValues(SettingsField)
	if err != nil {
		t.Fatal(err)
	}
	if values["invented.key"] != "kept" {
		t.Errorf("a removal lost an install setting: %v", values)
	}
	s, err := again.Store(keep.ID)
	if err != nil {
		t.Fatalf("the person who was kept does not open: %v", err)
	}
	s.Close()
	// The address is free for someone else.
	if err := again.SetEmail(keep.ID, "gone@remove.example"); err != nil {
		t.Errorf("the removed person's address is still taken: %v", err)
	}
}

// askedKeeper fails the test when it is asked for anything.
type askedKeeper struct{ t *testing.T }

func (k askedKeeper) Name() string { return "asked" }

func (k askedKeeper) Wrap([]byte, string) ([]byte, error) {
	k.t.Error("the keeper was asked to wrap a key")
	return nil, errors.New("not asked for")
}

func (k askedKeeper) Unwrap([]byte, string) ([]byte, error) {
	k.t.Error("the keeper was asked to unwrap a key")
	return nil, errors.New("not asked for")
}

// Adding, renaming and removing a plain person ask the keeper for nothing,
// so on a new install none of them touches the machine's key store.
func TestAddRenameAndRemoveAskTheKeeperForNothing(t *testing.T) {
	dir := t.TempDir()
	in, err := OpenWithKeeper(dir, askedKeeper{t})
	if err != nil {
		t.Fatal(err)
	}
	p, err := in.Create("Keeper Person One")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := in.Rename(p.ID, "Keeper Person Renamed"); err != nil {
		t.Fatal(err)
	}
	again, err := OpenWithKeeper(dir, askedKeeper{t})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.Remove(p.ID); err != nil {
		t.Fatal(err)
	}
	if len(again.Tenants()) != 0 {
		t.Errorf("the list after the removal: %v", again.Tenants())
	}
}

// A removal that was cut short after the list was saved leaves a folder the
// list does not name. The install opens, nothing serves the folder, Remove
// says there is no such person, and RemoveLeftover deletes it.
func TestALeftoverFolderIsRemovedOnlyWhenItIsNotOnTheList(t *testing.T) {
	dir := t.TempDir()
	in, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	keep, err := in.Create("Leftover Person Kept")
	if err != nil {
		t.Fatal(err)
	}
	cut, err := in.Create("Leftover Person Cut Short")
	if err != nil {
		t.Fatal(err)
	}
	// Cut short: the entry is gone from the file, the folder is not.
	raw, err := os.ReadFile(filepath.Join(dir, registryFile))
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	if all["tenants"], err = json.Marshal([]Tenant{keep}); err != nil {
		t.Fatal(err)
	}
	if raw, err = json.Marshal(all); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, registryFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}

	again, err := Open(dir)
	if err != nil {
		t.Fatalf("an install with a leftover folder does not open: %v", err)
	}
	if _, err := again.Store(cut.ID); err == nil {
		t.Error("a folder that is not on the list opens")
	}
	if _, err := again.Remove(cut.ID); !errors.Is(err, ErrNoTenant) {
		t.Errorf("Remove of a person who is not on the list: %v", err)
	}
	if _, err := again.RemoveLeftover(keep.ID); err == nil {
		t.Fatal("RemoveLeftover removed a person who is on the list")
	}
	if _, err := again.RemoveLeftover("0123456789abcdef"); !errors.Is(err, ErrNoTenant) {
		t.Errorf("RemoveLeftover of a folder that is not there: %v", err)
	}
	for _, id := range []string{"..", ".", "", "tenants", keep.ID + "/..", "../" + keep.ID} {
		if _, err := again.RemoveLeftover(id); err == nil {
			t.Errorf("RemoveLeftover took %q for an id", id)
		}
	}
	res, err := again.RemoveLeftover(cut.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Tenant.ID != cut.ID || res.Leftover != "" {
		t.Errorf("RemoveLeftover returned %+v", res)
	}
	if _, err := os.Lstat(filepath.Join(dir, "tenants", cut.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the leftover folder is still there: %v", err)
	}
	s, err := again.Store(keep.ID)
	if err != nil {
		t.Fatalf("the person who was kept does not open: %v", err)
	}
	s.Close()
}

// A person removed by another process, as the command line removes one
// while a server that should have been stopped still runs, is not written
// back to the list by that server's next save: the install still opens
// (decision 1030). A person the disk still lists is kept though their
// folder is gone, so real damage stays loud.
func TestASaveDoesNotListAgainAPersonRemovedElsewhere(t *testing.T) {
	dir := t.TempDir()
	k := secrets.NewMemoryKeeper()
	server, err := OpenWithKeeper(dir, k)
	if err != nil {
		t.Fatal(err)
	}
	stays, err := server.Create("Stale Person Stays")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := server.Create("Stale Person Gone")
	if err != nil {
		t.Fatal(err)
	}
	command, err := OpenWithKeeper(dir, k)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := command.Remove(gone.ID); err != nil {
		t.Fatal(err)
	}
	// The server, which still holds the removed person, saves.
	added, err := server.Create("Stale Person Added")
	if err != nil {
		t.Fatal(err)
	}
	again, err := OpenWithKeeper(dir, k)
	if err != nil {
		t.Fatalf("the install does not open after the server saved: %v", err)
	}
	have := names(again)
	if len(have) != 2 || have[stays.ID] == "" || have[added.ID] == "" {
		t.Errorf("the list after the server saved: %v", have)
	}
	if have := names(server); len(have) != 2 || have[gone.ID] != "" {
		t.Errorf("the server still lists the removed person: %v", have)
	}

	// A folder that is gone while the file still lists the person: kept on
	// the list by a save.
	if err := os.RemoveAll(filepath.Join(dir, "tenants", stays.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Create("Stale Person Last"); err != nil {
		t.Fatal(err)
	}
	if have := names(server); have[stays.ID] == "" {
		t.Errorf("a save dropped a person the file still lists: %v", have)
	}
}
