package memfile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"keystone/internal/backup"
)

const roomy = 1 << 20

func sample(t *testing.T) (Bundle, map[string][]byte) {
	t.Helper()
	b := Bundle{Generator: "keystone/1", Created: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)}
	for _, r := range []map[string]any{{"id": "ep_1", "details": "The gate sticks.\n<b> & é"}, {"id": "ep_2", "weight": 0.5}} {
		if err := b.Add("episode", r); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Add("example.note", map[string]any{"id": "n1"}); err != nil {
		t.Fatal(err)
	}
	files, err := b.Files()
	if err != nil {
		t.Fatal(err)
	}
	return b, files
}

// The format fixes every byte, so another program's checksums agree. The
// cases follow its own section 1.1.
func TestCanonicalJSON(t *testing.T) {
	for in, want := range map[string]string{
		`{"b":1,"a":{"z":null,"y":[true,false]}}`: `{"a":{"y":[true,false],"z":null},"b":1}`,
		`{"a":1.0,"b":-0.0,"c":-0,"d":0.70}`:      `{"a":1,"b":0,"c":0,"d":0.7}`,
		`[1e21,1e-7,1.5e300,123456789012345678]`:  `[1e+21,1e-7,1.5e+300,123456789012345678]`,
		`{"k":"a\/b \u00e9 \u2028 \u0001 <&>"}`:   "{\"k\":\"a/b é \u2028 \\u0001 <&>\"}",
		`{"k":"tab\t line\n quote\" back\\"}`:     `{"k":"tab\t line\n quote\" back\\"}`,
	} {
		if got, err := canonicalText([]byte(in)); err != nil || string(got) != want {
			t.Errorf("%s is written %s, want %s (%v)", in, got, want, err)
		}
	}
}

func TestABundleReadsBackFromBothForms(t *testing.T) {
	b, files := sample(t)
	var open, sealed bytes.Buffer
	if err := Zip(&open, files, b.Created); err != nil {
		t.Fatal(err)
	}
	if err := Seal(&sealed, "a long passphrase", backup.MinRounds, files, b.Created); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed.Bytes(), []byte("gate")) || !IsSealed(sealed.Bytes()) || IsSealed(open.Bytes()) {
		t.Error("the sealed form shows its words, or does not look sealed")
	}
	zr, err := zip.NewReader(bytes.NewReader(open.Bytes()), int64(open.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if !IsBundle(zr) {
		t.Error("an open copy is not known for one")
	}
	fromZip, err := Unzip(zr, roomy)
	if err != nil {
		t.Fatal(err)
	}
	fromSeal, err := Unseal(bytes.NewReader(sealed.Bytes()), "a long passphrase", roomy)
	if err != nil {
		t.Fatal(err)
	}
	for how, got := range map[string]map[string][]byte{"zip": fromZip, "sealed": fromSeal} {
		back, err := Read(got)
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		if len(back.Items["episode"]) != 2 || string(back.Items["episode"][0]) != string(b.Items["episode"][0]) || len(back.Items["example.note"]) != 1 {
			t.Errorf("%s reads back as %v", how, back.Items)
		}
	}
	if _, err := Unseal(bytes.NewReader(sealed.Bytes()), "another passphrase", roomy); !errors.Is(err, ErrPassphrase) {
		t.Errorf("a wrong passphrase: %v", err)
	}
	bent := bytes.Clone(sealed.Bytes())
	bent[len(bent)-3] ^= 1
	if _, err := Unseal(bytes.NewReader(bent), "a long passphrase", roomy); !errors.Is(err, ErrDamaged) {
		t.Errorf("one changed bit: %v", err)
	}
	if _, err := Unseal(bytes.NewReader(sealed.Bytes()), "a long passphrase", 50); !errors.Is(err, ErrTooLarge) {
		t.Errorf("past the most: %v", err)
	}
	if _, err := Unzip(zr, 50); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a zip past the most: %v", err)
	}
}

// A copy is taken whole or not at all.
func TestAChangedBundleIsRefused(t *testing.T) {
	for name, change := range map[string]func(map[string][]byte){
		"a changed record":       func(f map[string][]byte) { f["items/episode.jsonl"] = []byte(`{"id":"ep_9"}` + "\n") },
		"a missing file":         func(f map[string][]byte) { delete(f, "items/episode.jsonl") },
		"a file not vouched for": func(f map[string][]byte) { f["items/fact.jsonl"] = []byte("{}\n") },
		"changed checksums":      func(f map[string][]byte) { f["CHECKSUMS"] = []byte("none\n") },
	} {
		_, files := sample(t)
		change(files)
		if _, err := Read(files); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, files := sample(t)
	var m map[string]any
	json.Unmarshal(files["manifest.json"], &m)
	m["format"] = "2.0.0"
	files["manifest.json"], _ = json.Marshal(m)
	if _, err := Read(files); !errors.Is(err, ErrNotBundle) {
		t.Errorf("a later version: %v", err)
	}
}

func TestAnArchiveCannotLeadElsewhere(t *testing.T) {
	for _, name := range []string{"../manifest.json", "/manifest.json", "a/../../manifest.json", `a\manifest.json`} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: name})
		w.Write([]byte("{}"))
		zw.Close()
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil && zr == nil {
			continue // Go's own reader refuses it first
		}
		if _, err := Unzip(zr, roomy); !errors.Is(err, ErrNotBundle) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Another sealed file of Keystone's, a person's backup, is not a memory.
	var buf bytes.Buffer
	w, err := backup.Create(&buf, "a long passphrase", backup.MinRounds)
	if err != nil {
		t.Fatal(err)
	}
	w.File("tenant.db", 2, time.Now(), strings.NewReader("hi"))
	w.Close()
	if _, err := Unseal(&buf, "a long passphrase", roomy); !errors.Is(err, ErrNotBundle) {
		t.Errorf("a backup: %v", err)
	}
}
