package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestANewNameOfAStoreIsRefused(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("cmd/a/a.go", "package a\n")
	write("tools/b/b_test.go", "package b\n\nvar x = \"waymarks\"\n")
	write("internal/knowledge/waymarks/own.go", "package waymarks\n")
	write("internal/new/new.go", "package x\n\n// Waymarks may be named here.\nvar a = \"waymarks\"\nvar b = openWaymarks() // here too\n")
	write("web/app/src/New.tsx", "/** Waymarks */\nconst a = \"Waymarks\";\n")
	have, err := storeNamesIn(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(have) != 2 || have["internal/new/new.go"] != 2 || have["web/app/src/New.tsx"] != 1 {
		t.Fatalf("counted %v", have)
	}
	err = checkStoreNames(root)
	if err == nil || !strings.Contains(err.Error(), "internal/new/new.go names Waymarks in 2 lines of code, and 0 are known") {
		t.Fatalf("gave %v", err)
	}
	if !strings.Contains(err.Error(), "internal/app/app.go names Waymarks in 0 lines now") {
		t.Errorf("a line that is no longer true was not refused: %v", err)
	}
}

func TestEveryKnownNameSaysWhy(t *testing.T) {
	for file, a := range storeNamed {
		if a.n < 1 || len(a.why) < 11 {
			t.Errorf("%s: %+v", file, a)
		}
	}
}
