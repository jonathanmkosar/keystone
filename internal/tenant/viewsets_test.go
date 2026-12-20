package tenant

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"keystone/internal/secrets"
)

// The view sets live in keystone.json beside the tenant list, a set another
// program wrote is read, a failed change writes nothing, and every field
// this package does not know is kept (P15-04).
func TestViewSetsAreKeptInKeystoneJSON(t *testing.T) {
	dir := t.TempDir()
	in, err := OpenWithKeeper(dir, secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := in.createPlain("Test Person One"); err != nil {
		t.Fatal(err)
	}
	if sets, err := in.ViewSets(); err != nil || len(sets) != 0 {
		t.Fatalf("an install with no sets read as %v, %v", sets, err)
	}
	path := filepath.Join(dir, registryFile)
	var file map[string]json.RawMessage
	raw, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	file["someone_elses"] = json.RawMessage(`{"kept":true}`)
	file[ViewSetsField] = json.RawMessage(`{"family":["chat","projects"]}`)
	raw, _ = json.Marshal(file)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	sets, err := in.ViewSets()
	if err != nil || !slices.Equal(sets["family"], []string{"chat", "projects"}) {
		t.Fatalf("a set another program wrote read as %v, %v", sets, err)
	}
	if err := in.ChangeViewSets(func(m map[string][]string) error { m["guests"] = []string{"chat"}; return nil }); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("refused")
	if err := in.ChangeViewSets(func(m map[string][]string) error { delete(m, "family"); return refused }); !errors.Is(err, refused) {
		t.Fatalf("a refused change answered %v", err)
	}

	raw, _ = os.ReadFile(path)
	file = nil
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var theirs struct{ Kept bool }
	if json.Unmarshal(file["someone_elses"], &theirs) != nil || !theirs.Kept {
		t.Errorf("a field this package does not own was not kept: %s", raw)
	}
	var kept map[string][]string
	json.Unmarshal(file[ViewSetsField], &kept)
	if !slices.Equal(kept["family"], []string{"chat", "projects"}) || !slices.Equal(kept["guests"], []string{"chat"}) {
		t.Errorf("the sets on disk are %v", kept)
	}
	if len(in.Tenants()) != 1 {
		t.Errorf("the tenant list was not kept: %v", in.Tenants())
	}

	again, err := OpenWithKeeper(dir, secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	if sets, err := again.ViewSets(); err != nil || len(sets) != 2 {
		t.Errorf("a reopened install read %v, %v", sets, err)
	}
}
