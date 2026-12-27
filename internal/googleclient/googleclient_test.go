package googleclient

import (
	"path/filepath"
	"testing"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

// Every value is invented.
func TestAClientIsKeptWholeAndItsSecretIsNotAskedForAgain(t *testing.T) {
	in, err := tenant.OpenWithKeeper(filepath.Join(t.TempDir(), "data"), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	if c, err := Load(in); err != nil || c.Set() {
		t.Fatalf("with none set: %+v, %v", c, err)
	}
	const back = "https://keystone.example" + ReturnPath
	for _, bad := range []struct {
		c    Client
		want error
	}{
		{Client{Secret: "word"}, ErrID},
		{Client{ID: "two words", Secret: "word"}, ErrID},
		{Client{ID: "id"}, ErrSecret},
		{Client{ID: "id", Secret: "two\nlines"}, ErrSecret},
		{Client{ID: "id", Secret: "word", Return: "http://192.0.2.4:9080" + ReturnPath}, ErrReturn},
		{Client{ID: "id", Secret: "word", Return: "https://keystone.example/elsewhere"}, ErrReturn},
		{Client{ID: "id", Secret: "word", Return: back + "?x=1"}, ErrReturn},
		{Client{ID: "id", Secret: "word", Return: "https://who@keystone.example" + ReturnPath}, ErrReturn},
	} {
		if err := Save(in, bad.c); err != bad.want {
			t.Errorf("%+v: %v, want %v", bad.c, err, bad.want)
		}
	}
	if err := Save(in, Client{ID: " id ", Secret: " word ", Return: "http://localhost:9080" + ReturnPath}); err != nil {
		t.Fatal(err)
	}
	// The address changes and the secret stays; another id needs its own.
	if err := Save(in, Client{ID: "id", Return: back}); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(in); err != nil || c != (Client{ID: "id", Secret: "word", Return: back}) {
		t.Errorf("kept %+v, %v", c, err)
	}
	if err := Save(in, Client{ID: "other"}); err != ErrSecret {
		t.Errorf("another id with no secret: %v", err)
	}
	if err := Remove(in); err != nil {
		t.Fatal(err)
	}
	if c, err := Load(in); err != nil || c.Set() {
		t.Errorf("after it is removed: %+v, %v", c, err)
	}
}
