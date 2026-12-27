package moneyapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"keystone/internal/api"
	"keystone/internal/money"
	"keystone/internal/secrets"
	"keystone/internal/signin"
	"keystone/internal/tenant"
	"keystone/settings"
)

type goes struct {
	wg  sync.WaitGroup
	ctx context.Context
}

func (g *goes) Go(f func(ctx context.Context)) bool {
	g.wg.Add(1)
	go func() { defer g.wg.Done(); f(g.ctx) }()
	return true
}

type rig struct {
	t      *testing.T
	in     *tenant.Install
	k      *Keeper
	goes   *goes
	h      http.Handler
	id     string
	token  string
	now    time.Time
	status int // what the bridge answers a read with
	reads  int
	since  string
	bridge *httptest.Server
}

func newRig(t *testing.T) *rig {
	g := &rig{t: t, status: 200, now: time.Date(2026, 3, 20, 15, 0, 0, 0, time.UTC)}
	g.bridge = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/claim/") {
			w.Write([]byte(strings.Replace(g.bridge.URL, "://", "://demo:hidden-word@", 1) + "/simplefin"))
			return
		}
		g.reads++
		g.since = r.URL.Query().Get("start-date")
		if g.status != 200 {
			w.WriteHeader(g.status)
			return
		}
		w.Write([]byte(`{"errors":[],"accounts":[{"id":"A1","name":"Example Card","currency":"USD","balance":"-61.37","balance-date":1773964800,"org":{"name":"Example Card Co"},
			"transactions":[{"id":"T1","posted":1772712000,"amount":"-61.37","payee":"Harbour Market"}]}]}`))
	}))
	t.Cleanup(g.bridge.Close)
	var err error
	if g.in, err = tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper()); err != nil {
		t.Fatal(err)
	}
	p, err := g.in.Create("Money Person One")
	if err != nil {
		t.Fatal(err)
	}
	g.id = p.ID
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	get := func(key string) (string, bool) { s, ok := settings.Lookup(reg, key); return s.Default, ok }
	cfg, err := ReadConfig(get)
	if err != nil {
		t.Fatal(err)
	}
	so, err := signin.ReadOptions(get)
	if err != nil {
		t.Fatal(err)
	}
	g.goes = &goes{ctx: context.Background()}
	g.k = New(Options{Install: g.in, Config: cfg, Now: func() time.Time { return g.now }, Transport: g.bridge.Client().Transport, Logf: t.Logf})
	g.k.goer = g.goes
	g.with(func(s *tenant.Store) {
		const password = "an invented long password"
		if err := signin.SetPassword(s, password, so); err != nil {
			t.Fatal(err)
		}
		if g.token, _, err = signin.SignIn(s, password, so); err != nil {
			t.Fatal(err)
		}
	})
	if g.h, err = api.Handler(api.Options{Install: g.in, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, g.k.Routes()); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *rig) with(f func(s *tenant.Store)) {
	g.t.Helper()
	s, err := g.in.Store(g.id)
	if err != nil {
		g.t.Fatal(err)
	}
	defer s.Close()
	f(s)
}

func (g *rig) call(method, path, body string, want int, out any) string {
	g.t.Helper()
	r := httptest.NewRequest(method, "http://keystone.test/api/v1/"+path, strings.NewReader(body))
	if strings.HasPrefix(body, "{") {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Origin", "http://keystone.test")
	r.AddCookie(&http.Cookie{Name: api.CookieName, Value: g.token})
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	if w.Code != want {
		g.t.Fatalf("%s %s answered %d, want %d: %s", method, path, w.Code, want, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			g.t.Fatal(err)
		}
	}
	return w.Body.String()
}

func (g *rig) overview() OverviewReply {
	var o OverviewReply
	g.call("GET", "money", "", 200, &o)
	return o
}

func (g *rig) connect() string {
	g.t.Helper()
	var c money.Connection
	g.call("POST", "money/connections", `{"setup_token":"`+base64.StdEncoding.EncodeToString([]byte(g.bridge.URL+"/claim/x"))+`"}`, 201, &c)
	g.goes.wg.Wait()
	return c.ID
}

func TestAFeedIsConnectedReadAndRemoved(t *testing.T) {
	g := newRig(t)
	if s := g.call("POST", "money/connections", `{"setup_token":"nonsense"}`, 400, nil); !strings.Contains(s, "bad_token") {
		t.Error(s)
	}
	id := g.connect()
	o := g.overview()
	if g.reads != 1 || o.Spent != 6137 || len(o.Accounts) != 1 || o.Accounts[0].Stale || o.Connections[0].Problem != "" || o.Reading {
		t.Fatalf("%d reads, %+v", g.reads, o)
	}
	if first, _ := time.Parse(time.RFC3339, "2025-12-20T15:00:00Z"); g.since != itoa(first.Unix()) {
		t.Errorf("the first read asked from %s", g.since)
	}
	// It is not due, then it is, and a read that fails says so and keeps
	// what was there.
	g.k.sweep(context.Background())
	g.now = g.now.Add(6 * time.Hour)
	g.status = 403
	g.k.sweep(context.Background())
	if o = g.overview(); g.reads != 2 || o.Spent != 6137 || !o.Accounts[0].Stale || !strings.Contains(o.Connections[0].Problem, "Connect it again") {
		t.Fatalf("%d reads, %+v", g.reads, o)
	}
	if raw := g.call("GET", "money", "", 200, nil); strings.Contains(raw, "hidden-word") || strings.Contains(raw, "127.0.0.1") {
		t.Fatalf("the address is in the page's data: %s", raw)
	}
	// One that failed is tried again sooner, and Refresh reads at once, up
	// to the day's limit.
	g.now = g.now.Add(time.Hour)
	g.status = 200
	g.k.sweep(context.Background())
	if o = g.overview(); o.Connections[0].Problem != "" {
		t.Fatalf("%+v", o.Connections)
	}
	for range 30 {
		g.call("POST", "money/read", "", 202, nil)
		g.goes.wg.Wait()
	}
	if g.reads != 20 {
		t.Errorf("the feed was read %d times in a day, want 20", g.reads)
	}
	g.call("DELETE", "money/connections/"+id, "", 204, nil)
	g.with(func(s *tenant.Store) {
		if _, there, _ := s.Secrets().Get(secretName(id)); there {
			t.Error("the address of a removed feed is still in the vault")
		}
	})
	if o = g.overview(); len(o.Connections) != 0 || len(o.Accounts) != 1 {
		t.Errorf("%+v", o)
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestAFileIsLookedAtThenKept(t *testing.T) {
	g := newRig(t)
	const csv = "Date,Description,Amount\n2026-03-05,HARBOUR MARKET,61.37\n2026-03-06,REFUND,-10.00\n"
	var f FileReply
	g.call("POST", "money/files?look=true&flip=true", csv, 200, &f)
	if f.Out != 6137 || f.In != 1000 || f.Kept != nil || len(f.First) != 2 || len(g.overview().Accounts) != 0 {
		t.Fatalf("%+v", f)
	}
	if s := g.call("POST", "money/files?flip=true", csv, 400, nil); !strings.Contains(s, "Say which account") {
		t.Error(s)
	}
	g.call("POST", "money/files?flip=true&name=march.csv&new_account=Example+Card&kind=card", csv, 200, &f)
	o := g.overview()
	if f.Kept == nil || f.Kept.Added != 2 || o.Spent != 5137 || o.In != 0 {
		t.Fatalf("%+v %+v", f, o)
	}
	var pg money.Page
	g.call("GET", "money/rows?q=harbour", "", 200, &pg)
	g.call("PATCH", "money/rows/"+pg.Rows[0].ID, `{"category":"Groceries","always":true}`, 204, nil)
	g.call("PUT", "money/budgets", `{"category":"Groceries","month":"2026-03","cents":5000}`, 204, nil)
	g.call("PATCH", "money/accounts/"+f.Kept.AccountID, `{"due_day":25}`, 204, nil)
	g.call("PATCH", "money/accounts/none", `{"due_day":25}`, 404, nil)
	g.with(func(s *tenant.Store) {
		text, err := Tell(context.Background(), s, nil, g.now)
		if err != nil || !strings.Contains(text, "Groceries: $61.37 of a budget of $50.00") || !strings.Contains(text, "payment due 2026-03-25") {
			t.Errorf("%v\n%s", err, text)
		}
		if _, err := Tell(context.Background(), s, json.RawMessage(`{"account":"nowhere"}`), g.now); err == nil || !strings.Contains(err.Error(), "Example Card") {
			t.Errorf("%v", err)
		}
	})
	g.call("DELETE", "money/rules/HARBOUR%20MARKET", "", 204, nil)
	g.call("DELETE", "money/files/"+f.Kept.ID, "", 204, nil)
	if o := g.overview(); len(o.Accounts) != 0 || len(o.Imports) != 0 {
		t.Errorf("%+v", o)
	}
}
