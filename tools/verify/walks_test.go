package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestANewLoopOverPeopleIsRefused(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package x\n\n"+body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, top := range []string{"cmd/a/a.go", "tools/b/b.go", "internal/tenant/each.go"} {
		write(top, "func f(in I) { for range in.Tenants() {} }\n")
	}
	write("internal/new/new_test.go", "func f(in I) { for range in.Tenants() {} }\n")
	write("internal/new/new.go", "func f(in I) { people := in.o.Install.Tenants(); _ = people; in.Tenants() }\n")
	have, err := asksIn(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(have) != 3 || have["internal/new/new.go"] != 2 || have["cmd/a/a.go"] != 1 || have["tools/b/b.go"] != 1 {
		t.Fatalf("counted %v", have)
	}
	err = checkWalks(root)
	if err == nil || !strings.Contains(err.Error(), "internal/new/new.go asks for the install's people 2 times, and 0 are known") {
		t.Fatalf("gave %v", err)
	}
	// Every known line is untrue of this empty tree, and says so.
	if !strings.Contains(err.Error(), "internal/turn/runner.go asks for the install's people 0 times now") {
		t.Errorf("a line that is no longer true was not refused: %v", err)
	}
}

func TestEveryKnownLoopSaysWhy(t *testing.T) {
	for file, a := range asksForPeople {
		if a.n < 1 || len(a.why) < 12 {
			t.Errorf("%s: %+v", file, a)
		}
	}
}
