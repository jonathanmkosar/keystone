package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/mcp/mcptest"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// An invented token, used in a throwaway folder only.
const connectorToken = "an invented token for the admin's command test"

// The admin's connectors from the command line (P7-10): a connector added
// from an entry, its token from standard input and never printed, listed,
// checked against a server on this machine, and removed.
func TestTheConnectorCommand(t *testing.T) {
	dir := t.TempDir()
	keeper := secrets.NewMemoryKeeper()
	openConnectorInstall = func(dir string) (*tenant.Install, error) { return tenant.OpenWithKeeper(dir, keeper) }
	t.Cleanup(func() { openConnectorInstall = openInstall })
	notes := mcptest.Notes()
	notes.Token = connectorToken
	srv := httptest.NewServer(notes)
	t.Cleanup(srv.Close)

	entry := filepath.Join(t.TempDir(), "house.json")
	os.WriteFile(entry, []byte(`{"name":"house","label":"House notes","transport":"http","url":"`+srv.URL+`/mcp","local":true,"limits":{"per_day":50}}`), 0o600)
	var out bytes.Buffer
	if err := run(dir, []string{"connector", "add", entry}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "for everyone") {
		t.Errorf("add said %q", out.String())
	}
	// A token in the entry is refused: the entry has no such field.
	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte(`{"name":"other","transport":"http","url":"https://mcp.example/mcp","token":"`+connectorToken+`"}`), 0o600)
	if err := run(dir, []string{"connector", "add", bad}, nil, &out); err == nil || strings.Contains(err.Error(), connectorToken) {
		t.Errorf("an entry with a token: %v", err)
	}
	if err := run(dir, []string{"connector", "token", "house"}, strings.NewReader(connectorToken+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	if err := run(dir, []string{"connector", "check", "house"}, nil, &out); err != nil || !strings.Contains(out.String(), "listed 5 tools") {
		t.Fatalf("check: %v\n%s", err, out.String())
	}
	out.Reset()
	if err := run(dir, []string{"connector", "list"}, nil, &out); err != nil || !strings.Contains(out.String(), "house") || !strings.Contains(out.String(), "stored") || !strings.Contains(out.String(), "0 of 50") {
		t.Fatalf("list: %v\n%s", err, out.String())
	}
	// A command connector, from the command line only.
	cmd := filepath.Join(t.TempDir(), "files.json")
	raw := `{"name":"files","transport":"stdio","command":` + quote(os.Args[0]) + `,"env":{"` + mcptest.StdioEnv + `":"notes"},"token_env":"` + mcptest.TokenEnv + `"}`
	os.WriteFile(cmd, []byte(raw), 0o600)
	if err := run(dir, []string{"connector", "add", cmd}, nil, &out); err != nil {
		t.Fatalf("a command connector: %v", err)
	}
	if err := run(dir, []string{"connector", "remove", "house"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), connectorToken) {
		t.Error("the command printed the token")
	}
	if err := run(dir, []string{"connector", "nope"}, nil, &out); err == nil {
		t.Error("an unknown subcommand ran")
	}
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(s, `\`, `\\`) + `"`
}
