package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every person, place and fact in this test is invented.

// An export is checked, brought in, written out again, and the written
// file reads back as the same pages.
func TestPagesAreBroughtInAndWrittenOut(t *testing.T) {
	in, id := testInstall(t)
	dir := t.TempDir()
	first := filepath.Join(dir, "first.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, text := range map[string]string{
		"memory-2026-03-10/profile.md":            "---\nname: profile\ndescription: Who Robin is\n---\n\n- Runs a joinery workshop\n",
		"memory-2026-03-10/topics/bee-keeping.md": "---\nname: bee-keeping\ndescription: Robin's two hives\n---\n\n- Keeps two hives\n",
		"memory-2026-03-10/people/dana.md":        "---\nname: dana\ndescription: Neighbour on the school run\n---\n\n- Has a daughter, Wren\n",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(text))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	run := func(args ...string) error {
		out.Reset()
		return runPages(in, args, &out)
	}
	// With no store there is nowhere to read pages from or put them.
	second := filepath.Join(dir, "second.zip")
	if err := run("export", id, second); err == nil || !strings.Contains(err.Error(), "no knowledge store") {
		t.Fatalf("an export with no store: %v", err)
	}
	if err := runSetting(in, []string{"set", id, "knowledge.adapter", "built-in"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := run("export", id, second); err == nil || !strings.Contains(err.Error(), "no pages") {
		t.Fatalf("an export of an empty store: %v", err)
	}
	if _, err := os.Stat(second); !os.IsNotExist(err) {
		t.Errorf("an export that wrote nothing left a file: %v", err)
	}
	if err := run("import", id, first); err != nil || !strings.Contains(out.String(), "3 pages added") {
		t.Fatalf("the import: %v, %s", err, out.String())
	}
	if err := run("export", id, second); err != nil {
		t.Fatal(err)
	}
	said := out.String()
	if !strings.Contains(said, "Wrote 3 pages") || !strings.Contains(said, "not encrypted") || strings.Contains(said, "Robin") || strings.Contains(said, "Wren") {
		t.Errorf("the export said: %s", said)
	}
	if info, err := os.Stat(second); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the written file: %v, %v", info, err)
	}
	// A file that is there is never written over.
	if err := run("export", id, second); err == nil || !strings.Contains(err.Error(), "already there") {
		t.Errorf("an export over a file that is there: %v", err)
	}
	// What was written reads back as the same three pages, changing nothing.
	if err := run("check", second); err != nil || !strings.Contains(out.String(), "3 pages would be brought in, and 0 files skipped") {
		t.Fatalf("checking the written file: %v, %s", err, out.String())
	}
	if err := run("import", id, second); err != nil || !strings.Contains(out.String(), "0 pages added, 0 changed, 3 there already") {
		t.Fatalf("bringing the written file back in: %v, %s", err, out.String())
	}
	if err := run("export", id); err != errPagesUsage {
		t.Errorf("an export with no file: %v", err)
	}
}
