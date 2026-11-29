package turn

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/adapters/fake"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/mcp/mcptest"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/settings"
)

// The admin's connectors in a turn (P7-10): a general connector the admin
// added, with its token in the install vault, offered to the test tenant,
// loaded, called and recorded in the test tenant's own audit log, and
// counted for the install and for them. The test server is on this
// machine.

const sharedToken = "an invented token of the admin's connector for a turn test"

func TestAnAdminConnectorsCallsAreInTheCallersAuditLog(t *testing.T) {
	g := newRig(t)
	notes := mcptest.Notes()
	notes.Token = sharedToken
	srv := httptest.NewServer(notes)
	t.Cleanup(srv.Close)

	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.StreamPoll = 50 * time.Millisecond
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	o, err := connectors.ReadOptions(func(key string) (string, bool) {
		s, ok := settings.Lookup(reg, key)
		return s.Default, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	o.Install = g.install
	if _, err := o.AdminSet().Add(context.Background(), sharedconnectors.Entry{Name: "notes", Label: "Notes", Transport: sharedconnectors.TransportHTTP,
		URL: srv.URL + "/mcp", Local: true, Enabled: true, Outside: true}, sharedToken, sharedconnectors.ByAdmin); err != nil {
		t.Fatal(err)
	}
	set, err := adapters.Fake(g.fx.Scripts, fake.Options{DeltaSize: 12})
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(Options{Install: g.install, Config: cfg, PageLimit: 50, TestProvider: scripted(t, connectorScripts), Adapters: set, Tools: tools.New(), Connectors: connectors.NewPool(o, t.Logf)})
	runner.Recover()
	h, err := api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, append(Routes(runner), ApprovalRoutes(runner)...))
	if err != nil {
		t.Fatal(err)
	}
	sv := &served{g: g, runner: runner, server: httptest.NewServer(h), tokens: map[string]string{}}
	t.Cleanup(sv.stop)
	g.with(g.test.ID, func(s *tenant.Store) {
		token, _, err := signin.SignIn(s, g.fx.Password, g.signIn)
		if err != nil {
			t.Fatal(err)
		}
		sv.tokens[g.test.ID] = token
	})

	id := sv.newChat(g.test.ID)
	var asked []Approval
	events, _, requestID := sv.sendAnswering(g.test.ID, id, `{"text":"Use the notes."}`, "approve", func(a Approval) { asked = append(asked, a) })
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	if r := results(t, events)["call_search"]; r.IsError || !strings.Contains(said(r), "Two notes match") {
		t.Errorf("the admin's connector's search gave %+v", r)
	}
	// Its tool that changes something asks, as a person's own does.
	if len(asked) != 1 || asked[0].Tool != "notes_add" {
		t.Errorf("the calls that asked were %+v", asked)
	}
	var outcomes []string
	for _, e := range g.toolEntries(requestID) {
		outcomes = append(outcomes, e.Action+":"+string(e.Outcome))
		if strings.Contains(e.Sent+e.Received, sharedToken) {
			t.Error("the admin's token is in the person's audit log")
		}
	}
	if got, want := strings.Join(outcomes, " "), "load_tools:started load_tools:ok notes_search:started notes_search:ok notes_add:started notes_add:ok"; got != want {
		t.Errorf("the calls are in the person's audit log as\n\t%s\nwant\n\t%s", got, want)
	}
	// The admin's count gains one for each call, for this person.
	k, err := o.AdminSet().Get(context.Background(), "notes")
	if err != nil {
		t.Fatal(err)
	}
	st, err := o.Standing(context.Background(), k)
	if err != nil || st.Day != 2 || len(st.Use) != 1 || st.Use[0].Person != g.test.ID || st.Use[0].Calls != 2 {
		t.Errorf("the admin's counts are %+v, %v", st, err)
	}
	if notes.Count("search") != 1 || notes.Count("add") != 1 {
		t.Errorf("the server took %d searches and %d adds", notes.Count("search"), notes.Count("add"))
	}
}
