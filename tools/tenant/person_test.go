package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keystone/internal/tenant"
)

// Every name here is invented.

func personList(in *tenant.Install) map[string]string {
	out := map[string]string{}
	for _, t := range in.Tenants() {
		out[t.ID] = t.Name
	}
	return out
}

func TestRenameFromTheCommandLine(t *testing.T) {
	dir := t.TempDir()
	in, err := tenant.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := in.Create("Command Person One")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	// The name may come as several words, as the shell splits it.
	if err := runPerson(in, []string{"rename", p.ID, "Command", "Person", "Renamed"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"Command Person One"`) || !strings.Contains(out.String(), `"Command Person Renamed"`) {
		t.Errorf("rename said: %s", out.String())
	}
	again, err := tenant.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if have := personList(again); have[p.ID] != "Command Person Renamed" {
		t.Errorf("after rename the list is %v", have)
	}
	if err := runPerson(in, []string{"rename", p.ID}, &out); !errors.Is(err, errPersonUsage) {
		t.Errorf("rename with no name: %v", err)
	}
	if err := runPerson(in, []string{"rename", "0123456789abcdef", "Nobody"}, &out); err == nil {
		t.Error("rename of a person who is not there succeeded")
	}
	if err := runPerson(in, []string{"rename"}, &out); !errors.Is(err, errPersonUsage) {
		t.Errorf("rename with nothing: %v", err)
	}
}

// remove with the id alone says who it is and removes nothing; a wrong
// name removes nothing; the right name removes the person.
func TestRemoveFromTheCommandLineAsksTwice(t *testing.T) {
	dir := t.TempDir()
	in, err := tenant.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	keep, err := in.Create("Command Person Kept")
	if err != nil {
		t.Fatal(err)
	}
	gone, err := in.Create("Command Person Gone")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "tenants", gone.ID)
	there := func() bool {
		t.Helper()
		_, err := os.Lstat(folder)
		return err == nil
	}

	var out bytes.Buffer
	if err := runPerson(in, []string{"remove", gone.ID}, &out); err != nil {
		t.Fatal(err)
	}
	said := out.String()
	for _, want := range []string{`"Command Person Gone"`, "Nothing was removed", "go run ./tools/tenant remove " + gone.ID + ` "Command Person Gone"`} {
		if !strings.Contains(said, want) {
			t.Errorf("remove with the id alone did not say %q:\n%s", want, said)
		}
	}
	if !there() || len(in.Tenants()) != 2 {
		t.Fatal("remove with the id alone removed something")
	}

	for _, name := range [][]string{{"Command Person Kept"}, {"command person gone"}, {"Command Person"}, {gone.ID}} {
		out.Reset()
		err := runPerson(in, append([]string{"remove", gone.ID}, name...), &out)
		if err == nil || !strings.Contains(err.Error(), "nothing was removed") {
			t.Errorf("remove with the name %q: %v", name, err)
		}
		if !there() || len(in.Tenants()) != 2 {
			t.Fatalf("remove with the name %q removed something", name)
		}
	}

	out.Reset()
	if err := runPerson(in, []string{"remove", gone.ID, "Command", "Person", "Gone"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Removed tenant "+gone.ID) || !strings.Contains(out.String(), "Backups of them are not removed") {
		t.Errorf("remove said: %s", out.String())
	}
	if there() {
		t.Error("the removed person's folder is still there")
	}
	again, err := tenant.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if have := personList(again); len(have) != 1 || have[keep.ID] != "Command Person Kept" {
		t.Errorf("after remove the list is %v", have)
	}

	// Nobody, and what is not an id.
	for _, id := range []string{gone.ID, "0123456789abcdef", "..", "../" + keep.ID, ""} {
		if err := runPerson(again, []string{"remove", id, id}, &out); err == nil {
			t.Errorf("remove of %q succeeded", id)
		}
	}
	if have := personList(again); len(have) != 1 {
		t.Errorf("the list after the refused removals: %v", have)
	}
}

// A folder that is not on the list, as a removal cut short leaves it, is
// deleted only when the id is given twice.
func TestRemoveFromTheCommandLineFinishesARemovalCutShort(t *testing.T) {
	dir := t.TempDir()
	in, err := tenant.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	const id = "0123456789abcdef"
	folder := filepath.Join(dir, "tenants", id)
	if err := os.MkdirAll(filepath.Join(folder, "files"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "files", "invented.txt"), []byte("invented"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	for _, confirm := range [][]string{nil, {"yes"}, {"Leftover Person"}} {
		err := runPerson(in, append([]string{"remove", id}, confirm...), &out)
		if err == nil || !strings.Contains(err.Error(), "Nothing was removed") {
			t.Errorf("remove of a leftover with %q: %v", confirm, err)
		}
		if _, err := os.Lstat(folder); err != nil {
			t.Fatalf("remove of a leftover with %q deleted it", confirm)
		}
	}
	if err := runPerson(in, []string{"remove", id, id}, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the leftover folder is still there: %v", err)
	}
}
