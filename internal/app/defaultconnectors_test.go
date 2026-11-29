package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/adminapi"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/mcp/mcptest"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// The admin's connectors on the real handler (P7-10): an admin adds one for
// the test tenant and one for everyone, the person sees both by name and
// state and the change in their own log, a general one switched off for
// them goes, a command is refused, and no reply or file holds a token.
// Invented tokens; the test server is on this machine.

const adminConnectorToken = "an invented token the admin wrote for a connector"

func TestTheAdminsConnectorsReachThePerson(t *testing.T) {
	g := newAdminRig(t)
	notes := mcptest.Notes()
	notes.Token = adminConnectorToken
	srv := httptest.NewServer(notes)
	t.Cleanup(srv.Close)
	var said []string
	call := func(method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		rec := g.call(method, path, body, cookie)
		said = append(said, rec.Body.String())
		return rec
	}
	const admin = api.AdminPrefix + "default-connectors"

	rec := call("POST", admin, adminapi.AddConnectorBody{Name: "house", Label: "House notes", URL: srv.URL + "/mcp", Local: true, For: g.person,
		Limits: sharedservice.Limits{PerDay: 100}, Token: adminConnectorToken}, g.adminCookie)
	var added adminapi.ConnectorReply
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &added) != nil {
		t.Fatalf("adding the admin's connector answered %d: %s", rec.Code, rec.Body)
	}
	if c := added.Connector; !c.HasToken || len(c.Tools) != 5 || c.ForName == "" || c.State != sharedservice.StateReady || c.Caps.PerDay != 80 {
		t.Errorf("the added connector is %+v", c)
	}
	if rec := call("POST", admin, adminapi.AddConnectorBody{Name: "town", URL: "https://mcp.example/mcp", Check: new(bool)}, g.adminCookie); rec.Code != http.StatusCreated {
		t.Fatalf("adding a general connector answered %d: %s", rec.Code, rec.Body)
	}
	// A command is the command line's.
	if rec := call("POST", admin, adminapi.AddConnectorBody{Name: "files", Transport: "stdio", Command: "calc"}, g.adminCookie); rec.Code != http.StatusForbidden || errorCodeOf(rec) != "command_line_only" {
		t.Errorf("a command through the admin's route answered %d %s", rec.Code, errorCodeOf(rec))
	}
	// A person's token is refused on the admin's route.
	if rec := call("GET", admin, nil, g.personCookie); rec.Code != http.StatusForbidden {
		t.Errorf("a person's token on the admin's route answered %d", rec.Code)
	}

	// The person sees both, by name and state.
	var list connectors.ListReply
	rec = call("GET", api.Prefix+"connectors", nil, g.personCookie)
	if json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Shared) != 2 || list.Shared[0].Name != "house" || list.Shared[0].For != connectors.ForYou || list.Shared[1].Name != "town" {
		t.Fatalf("the person's list: %s", rec.Body)
	}
	// And the admin's change for them is in their own log.
	rec = call("GET", api.Prefix+"audit/admin", nil, g.personCookie)
	if !strings.Contains(rec.Body.String(), "connector house") || strings.Contains(rec.Body.String(), "connector town") {
		t.Errorf("the person's admin entries: %s", rec.Body)
	}

	// The general one switched off for them, on their settings route.
	if rec, _ := g.change(api.AdminPrefix+"people/"+g.person+"/settings", adminapi.ChangeBody{Key: connectors.GeneralOffKey, Value: "town"}); rec.Code != http.StatusOK {
		t.Fatalf("switching town off for the person answered %d: %s", rec.Code, rec.Body)
	}
	rec = call("GET", api.Prefix+"connectors", nil, g.personCookie)
	list = connectors.ListReply{}
	if json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Shared) != 1 || list.Shared[0].Name != "house" {
		t.Errorf("after switching town off: %s", rec.Body)
	}

	// The admin changes, checks and removes; each change for the person is
	// in their log.
	off := false
	if rec := call("PUT", admin+"/house", map[string]any{"enabled": off, "token": "a second invented token"}, g.adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("changing it answered %d: %s", rec.Code, rec.Body)
	}
	if rec := call("POST", admin+"/house/check", nil, g.adminCookie); rec.Code != http.StatusOK {
		t.Errorf("the check answered %d: %s", rec.Code, rec.Body)
	}
	if rec := call("DELETE", admin+"/house", nil, g.adminCookie); rec.Code != http.StatusOK {
		t.Errorf("removing it answered %d: %s", rec.Code, rec.Body)
	}
	rec = call("GET", api.Prefix+"audit/admin", nil, g.personCookie)
	for _, want := range []string{"changed: enabled false, token", "removed"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("the person's admin entries do not say %q: %s", want, rec.Body)
		}
	}
	var all adminapi.ConnectorsReply
	rec = call("GET", admin, nil, g.adminCookie)
	if json.Unmarshal(rec.Body.Bytes(), &all) != nil || len(all.Connectors) != 1 || all.Connectors[0].Name != "town" {
		t.Errorf("the admin's list at the end: %s", rec.Body)
	}
	// No token in any reply, nor in any file but the sealed vault.
	for _, s := range said {
		if strings.Contains(s, adminConnectorToken) || strings.Contains(s, "a second invented token") {
			t.Fatalf("a reply holds a token: %s", s)
		}
	}
	filepath.Walk(g.in.Dir(), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			if raw, _ := os.ReadFile(path); strings.Contains(string(raw), adminConnectorToken) {
				t.Errorf("%s holds the admin's token", path)
			}
		}
		return nil
	})
}
