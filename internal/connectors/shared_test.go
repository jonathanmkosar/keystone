package connectors

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/mcp/mcptest"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/settings"
)

// The admin's connectors (P7-10): invented tokens, servers on this machine
// only.
const (
	houseToken = "an invented token of the admin's house connector, not a real one"
	newToken   = "a second invented token of the admin's house connector"
)

// moody serves a test server, and answers a tool's call with a status of
// its own while one is set.
type moody struct {
	inner http.Handler
	mu    sync.Mutex
	code  int
	wait  string
}

func (m *moody) set(code int, wait string) {
	m.mu.Lock()
	m.code, m.wait = code, wait
	m.mu.Unlock()
}

func (m *moody) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	m.mu.Lock()
	code, wait := m.code, m.wait
	m.mu.Unlock()
	if code != 0 && bytes.Contains(raw, []byte(`"tools/call"`)) {
		if wait != "" {
			w.Header().Set("Retry-After", wait)
		}
		http.Error(w, "the server repeats "+r.Header.Get("Authorization"), code)
		return
	}
	m.inner.ServeHTTP(w, r)
}

// sharedRig is an install with two people, the connectors' routes and a
// pool that know the install, and a clock of the test's own.
type sharedRig struct {
	*routeRig
	o    Options
	set  *sharedconnectors.Set
	p    *Pool
	now  time.Time
	mu   sync.Mutex
	reg  []settings.Setting
	ones *tenant.Store
	twos *tenant.Store
}

func newSharedRig(t *testing.T) *sharedRig {
	t.Helper()
	g := &sharedRig{routeRig: newRouteRig(t), now: time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)}
	g.o = options(t)
	g.o.Install = g.install
	g.o.Shared.Rules = sharedservice.Rules{ReservePercent: 20, CoolingFor: time.Minute, CoolingMax: 10 * time.Minute, FailAfter: 3,
		FailCooldown: 15 * time.Minute, TestFirst: 30 * time.Minute, TestMax: 2 * time.Hour}
	g.o.Shared.Clock = func() time.Time { g.mu.Lock(); defer g.mu.Unlock(); return g.now }
	var err error
	if g.h, err = api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, Routes(g.o)); err != nil {
		t.Fatal(err)
	}
	g.set = g.o.AdminSet()
	g.p = NewPool(g.o, t.Logf)
	t.Cleanup(g.p.Close)
	if g.reg, err = settings.Registry(); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		id   string
		into **tenant.Store
	}{{g.one, &g.ones}, {g.two, &g.twos}} {
		s, err := g.install.Store(x.id)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		*x.into = s
	}
	return g
}

func (g *sharedRig) at(d time.Duration) {
	g.mu.Lock()
	g.now = g.now.Add(d)
	g.mu.Unlock()
}

// serve serves a test server on this machine asking for token, and adds it
// as the admin's connector name for whom.
func (g *sharedRig) serve(name, forWhom, token string, limits sharedservice.Limits) (*mcptest.Server, *moody) {
	g.t.Helper()
	server := mcptest.Notes()
	server.Token = token
	m := &moody{inner: server}
	srv := httptest.NewServer(m)
	g.t.Cleanup(srv.Close)
	if _, err := g.set.Add(bg(), sharedconnectors.Entry{Name: name, Label: "The " + name + " connector", Transport: sharedconnectors.TransportHTTP,
		URL: srv.URL + "/mcp", Local: true, For: forWhom, Limits: limits, Enabled: true, Outside: true}, token, sharedconnectors.ByAdmin); err != nil {
		g.t.Fatalf("adding the admin's %s: %v", name, err)
	}
	return server, m
}

func names(run map[string]tools.Tool, prefix string) int {
	n := 0
	for name := range run {
		if strings.HasPrefix(name, prefix) {
			n++
		}
	}
	return n
}

// The item's proof, first line: a person is offered their own connectors,
// then the admin's for them, then the general ones not switched off for
// them. A connector for one person is never offered to another. A person
// cannot change an admin connector or see its token.
func TestThreeGroupsAreOfferedInOrder(t *testing.T) {
	g := newSharedRig(t)
	notesHTTP(t, g.ones, mcptest.Notes()) // person one's own
	house, _ := g.serve("house", sharedconnectors.ForEveryone, houseToken, sharedservice.Limits{})
	g.serve("extra", sharedconnectors.ForEveryone, "", sharedservice.Limits{})
	g.serve("mine", g.one, "", sharedservice.Limits{})
	g.serve("theirs", g.two, "", sharedservice.Limits{})
	// Person one does not get the general extra.
	if err := tenantsettings.Set(bg(), g.ones, g.reg, tenantsettings.Admin, GeneralOffKey, "extra"); err != nil {
		t.Fatal(err)
	}
	if err := tenantsettings.Set(bg(), g.ones, g.reg, tenantsettings.Person, GeneralOffKey, "house"); !errors.Is(err, tenantsettings.ErrNotAllowed) {
		t.Fatalf("a person switched a general connector off for themselves: %v", err)
	}

	c1, _ := chat.Create(g.ones)
	_, run := g.p.ForCall(bg(), g.ones, c1.ID, nil, nil)
	for prefix, want := range map[string]int{"notes_": 5, "mine_": 5, "house_": 5, "extra_": 0, "theirs_": 0} {
		if got := names(run, prefix); got != want {
			t.Errorf("person one was offered %d %s tools, want %d", got, prefix, want)
		}
	}
	c2, _ := chat.Create(g.twos)
	_, run2 := g.p.ForCall(bg(), g.twos, c2.ID, nil, nil)
	for prefix, want := range map[string]int{"notes_": 0, "mine_": 0, "house_": 5, "extra_": 5, "theirs_": 5} {
		if got := names(run2, prefix); got != want {
			t.Errorf("person two was offered %d %s tools, want %d", got, prefix, want)
		}
	}

	// The tools menu, in the order of the groups: own, the admin's for
	// them, the general ones.
	var menu ChatReply
	g.call(g.one, "GET", "chats/"+c1.ID+"/connectors", nil, &menu)
	var order []string
	for _, r := range menu.Connectors {
		order = append(order, r.Name+map[bool]string{true: "*", false: ""}[r.Shared])
	}
	if strings.Join(order, " ") != "notes mine* house*" {
		t.Errorf("person one's menu is %v, want their own, the admin's for them, then the general ones", order)
	}
	// Each is switched per chat: house off in this chat offers none of its tools.
	g.want(g.call(g.one, "PUT", "chats/"+c1.ID+"/connectors/house", SwitchBody{On: false}, nil), 200, "")
	if _, run := g.p.ForCall(bg(), g.ones, c1.ID, nil, nil); names(run, "house_") != 0 || names(run, "mine_") != 5 {
		t.Error("the admin's connector switched off in a chat was offered")
	}
	g.want(g.call(g.one, "PUT", "chats/"+c1.ID+"/connectors/theirs", SwitchBody{On: false}, nil), 404, "not_found")

	// The person's list: their own, then the admin's they get, by name and
	// state, with no token, address or other person's use.
	var list ListReply
	g.call(g.one, "GET", "connectors", nil, &list)
	var shared []string
	for _, r := range list.Shared {
		shared = append(shared, r.Name+":"+r.For+":"+string(r.State))
	}
	if len(list.Connectors) != 1 || strings.Join(shared, " ") != "mine:you:ready house:everyone:ready" {
		t.Errorf("person one's list: own %d, the admin's %v", len(list.Connectors), shared)
	}
	// A person cannot change or remove an admin connector, nor take its name.
	g.want(g.call(g.one, "PUT", "connectors/house", Body{Label: "Mine now"}, nil), 404, "not_found")
	g.want(g.call(g.one, "DELETE", "connectors/house", nil, nil), 404, "not_found")
	g.want(g.call(g.one, "POST", "connectors", Body{Name: "house", URL: "https://mcp.example/mcp", Check: new(bool)}, nil), 409, "reserved")
	g.want(g.call(g.one, "POST", "connectors", Body{Name: "mine", URL: "https://mcp.example/mcp", Check: new(bool)}, nil), 409, "reserved")
	// Another person's connector for one person is not reserved for them.
	g.want(g.call(g.two, "POST", "connectors", Body{Name: "mine", URL: "https://mcp.example/mcp", Check: new(bool)}, nil), 201, "")
	// And the admin cannot take a name a person's own connector has.
	if _, err := g.set.Add(bg(), sharedconnectors.Entry{Name: "notes", Transport: sharedconnectors.TransportHTTP, URL: "https://mcp.example/mcp", Enabled: true}, "", sharedconnectors.ByAdmin); !errors.Is(err, sharedconnectors.ErrExists) {
		t.Errorf("the admin took a person's own connector's name: %v", err)
	}

	// A call runs for the person who made it, with the install's token,
	// and is counted for the install and for them.
	res, err := run["house_whoami"].Run(bg(), tools.Input{Store: g.ones, Args: json.RawMessage(`{}`)})
	if err != nil || strings.Contains(res, houseToken) || !tools.IsOutside(resultBlock(res)) {
		t.Fatalf("person one's call of the admin's connector gave %q, %v", res, err)
	}
	if _, err := run["house_search"].Run(bg(), tools.Input{Store: g.twos, Args: json.RawMessage(`{"query":"x"}`)}); err == nil {
		t.Error("person two ran person one's offered tool")
	}
	if _, err := run2["house_search"].Run(bg(), tools.Input{Store: g.twos, Args: json.RawMessage(`{"query":"harbour"}`)}); err != nil {
		t.Fatal(err)
	}
	// A session for each person and connector.
	if house.Sessions() != 2 {
		t.Errorf("the admin's house server had %d sessions, want one for each person", house.Sessions())
	}
	k, _ := g.set.Get(bg(), "house")
	st, err := g.o.Standing(bg(), k)
	if err != nil || st.Day != 2 || len(st.Use) != 2 {
		t.Errorf("the admin's counts: %+v, %v", st, err)
	}
	g.call(g.one, "GET", "connectors", nil, &list)
	for _, r := range list.Shared {
		if r.Name == "house" && r.Calls != 1 {
			t.Errorf("person one sees %d calls of house this month, want their own one", r.Calls)
		}
	}
	// Policies can be set for the admin's tools.
	if got := offeredInfo(g.p.Known(bg(), g.ones)); !strings.Contains(got, "house_add") || !strings.Contains(got, "mine_add") || strings.Contains(got, "theirs_") {
		t.Errorf("the tools known for person one's policies are %q", got)
	}
	// The token is in no reply, no file of either person, and in
	// data/admin/ only inside the sealed vault.
	for _, said := range g.said {
		if strings.Contains(said, houseToken) {
			t.Fatalf("a reply holds the admin's token: %s", said)
		}
	}
	filepath.Walk(g.install.Dir(), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			if raw, _ := os.ReadFile(path); bytes.Contains(raw, []byte(houseToken)) {
				t.Errorf("%s holds the admin's token", path)
			}
		}
		return nil
	})
}

// The item's proof, second line: an admin connector's limits move it
// through the states, with soft tests, and the reserve holds.
func TestLimitsMoveAnAdminConnectorThroughTheStates(t *testing.T) {
	g := newSharedRig(t)
	server, m := g.serve("house", sharedconnectors.ForEveryone, houseToken, sharedservice.Limits{PerMinute: 5})
	c1, _ := chat.Create(g.ones)
	_, run := g.p.ForCall(bg(), g.ones, c1.ID, nil, nil)
	search := func(s *tenant.Store) error {
		_, err := run["house_search"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{"query":"x"}`)})
		return err
	}
	two := func() error {
		c2, _ := chat.Create(g.twos)
		_, run2 := g.p.ForCall(bg(), g.twos, c2.ID, nil, nil)
		_, err := run2["house_search"].Run(bg(), tools.Input{Store: g.twos, Args: json.RawMessage(`{"query":"x"}`)})
		return err
	}
	// Five a minute, less 20%: four, whoever makes them.
	for i := 0; i < 3; i++ {
		if err := search(g.ones); err != nil {
			t.Fatal(err)
		}
	}
	if err := two(); err != nil {
		t.Fatal(err)
	}
	err := search(g.ones)
	if err == nil || !strings.Contains(err.Error(), "expected back at 10:01 UTC") || !strings.Contains(err.Error(), "reserve") {
		t.Fatalf("the fifth call: %v", err)
	}
	if server.Count("search") != 4 {
		t.Errorf("the server had %d searches, want 4", server.Count("search"))
	}
	g.at(time.Minute)
	if err := search(g.ones); err != nil {
		t.Fatalf("back at the next minute: %v", err)
	}

	// A rate limit cools it for the wait the server gave.
	m.set(http.StatusTooManyRequests, "30")
	if err := search(g.ones); err == nil {
		t.Fatal("a rate limited call answered")
	}
	m.set(0, "")
	if err := search(g.ones); err == nil || !strings.Contains(err.Error(), "cooling") {
		t.Fatalf("while cooling: %v", err)
	}
	g.at(30 * time.Second)
	if err := search(g.ones); err != nil {
		t.Fatalf("after the wait: %v", err)
	}

	// Three failures make it failing; a soft test at the cooldown lets one
	// call through alone; a failed test doubles the wait.
	g.at(time.Minute)
	m.set(http.StatusBadGateway, "")
	for i := 0; i < 3; i++ {
		search(g.ones)
	}
	m.set(0, "")
	if err := search(g.ones); err == nil || !strings.Contains(err.Error(), "failing") {
		t.Fatalf("after three failures: %v", err)
	}
	g.at(15 * time.Minute)
	m.set(http.StatusBadGateway, "")
	search(g.ones) // the test, which fails
	m.set(0, "")
	g.at(29 * time.Minute)
	if err := search(g.ones); err == nil {
		t.Fatal("a call before the doubled wait answered")
	}
	g.at(time.Minute)
	if err := search(g.ones); err != nil {
		t.Fatalf("the second test: %v", err)
	}

	// A refused token waits for a new one.
	server.Token = newToken
	if err := search(g.ones); err == nil {
		t.Fatal("a refused token answered")
	}
	g.at(48 * time.Hour)
	if err := search(g.ones); err == nil || !strings.Contains(err.Error(), "token was refused") {
		t.Fatalf("refused two days later: %v", err)
	}
	if _, err := g.set.SetToken(bg(), "house", newToken); err != nil {
		t.Fatal(err)
	}
	if err := search(g.ones); err != nil {
		t.Fatalf("with the new token: %v", err)
	}
	k, _ := g.set.Get(bg(), "house")
	if st, _ := g.o.Standing(bg(), k); st.State.Name() != sharedservice.StateReady || st.Caps.PerMinute != 4 {
		t.Errorf("standing at the end: %+v", st)
	}
}

// The admin's check reaches the server, keeps its tools, and is a test
// that costs no call. A connector disabled, moved to another person or
// removed is not called.
func TestCheckDisableMoveAndRemove(t *testing.T) {
	g := newSharedRig(t)
	server, _ := g.serve("house", g.one, houseToken, sharedservice.Limits{PerDay: 100})
	k, err := g.o.ListShared(bg(), "house")
	if err != nil || len(k.Tools) != 5 || k.Problem != "" {
		t.Fatalf("the check gave %+v, %v", k, err)
	}
	if st, _ := g.o.Standing(bg(), k); st.Day != 0 {
		t.Errorf("a check counted %d calls", st.Day)
	}
	c1, _ := chat.Create(g.ones)
	_, run := g.p.ForCall(bg(), g.ones, c1.ID, nil, nil)
	search := run["house_search"]
	k.Entry.For = g.two
	if _, err := g.set.Update(bg(), k.Entry); err != nil {
		t.Fatal(err)
	}
	if _, err := search.Run(bg(), tools.Input{Store: g.ones, Args: json.RawMessage(`{"query":"x"}`)}); err == nil || !strings.Contains(err.Error(), "no longer one you get") {
		t.Errorf("a connector moved to another person ran for the first: %v", err)
	}
	k.Entry.For, k.Entry.Enabled = g.one, false
	g.set.Update(bg(), k.Entry)
	if _, run := g.p.ForCall(bg(), g.ones, c1.ID, nil, nil); names(run, "house_") != 0 {
		t.Error("a disabled admin connector was offered")
	}
	if _, err := search.Run(bg(), tools.Input{Store: g.ones, Args: json.RawMessage(`{"query":"x"}`)}); err == nil {
		t.Error("a disabled admin connector ran")
	}
	if err := g.set.Remove(bg(), "house"); err != nil {
		t.Fatal(err)
	}
	if server.Count("search") != 0 {
		t.Errorf("the server had %d searches", server.Count("search"))
	}
	if _, ok, _ := g.install.InstallVault().Get("connector.house"); ok {
		t.Error("removing the admin's connector left its token")
	}
}

// The entry rules are a person's: a command is accepted from the command
// line, an address on the home network must be marked local.
func TestAdminEntriesAreCheckedAsAPersons(t *testing.T) {
	g := newSharedRig(t)
	for what, e := range map[string]sharedconnectors.Entry{
		"a home address, not marked local": {Name: "nas", Transport: "http", URL: "https://192.168.1.20/mcp"},
		"a bad name":                       {Name: "Nas", Transport: "http", URL: "https://mcp.example/mcp"},
		"no such person":                   {Name: "nas", Transport: "http", URL: "https://mcp.example/mcp", For: "0123456789abcdef"},
		"not a person's id":                {Name: "nas", Transport: "http", URL: "https://mcp.example/mcp", For: "someone"},
		"a negative limit":                 {Name: "nas", Transport: "http", URL: "https://mcp.example/mcp", Limits: sharedservice.Limits{PerDay: -1}},
	} {
		if _, err := g.set.Add(bg(), e, "", sharedconnectors.ByAdmin); !errors.Is(err, sharedconnectors.ErrBad) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := g.set.Add(bg(), sharedconnectors.Entry{Name: "files", Transport: "stdio", Command: os.Args[0], Env: map[string]string{mcptest.StdioEnv: "notes"},
		TokenEnv: mcptest.TokenEnv, Enabled: true, Outside: true}, houseToken, sharedconnectors.ByCommandLine); err != nil {
		t.Fatalf("a command connector from the command line: %v", err)
	}
	k, err := g.o.ListShared(bg(), "files")
	if err != nil || len(k.Tools) != 5 {
		t.Fatalf("the admin's stdio connector: %+v, %v", k, err)
	}
	c1, _ := chat.Create(g.ones)
	_, run := g.p.ForCall(bg(), g.ones, c1.ID, nil, nil)
	res, err := run["files_whoami"].Run(bg(), tools.Input{Store: g.ones, Args: json.RawMessage(`{}`)})
	if err != nil || strings.Contains(res, houseToken) {
		t.Errorf("the admin's stdio connector gave %q, %v", res, err)
	}
	_ = strconv.Itoa
}
