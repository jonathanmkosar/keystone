package brief

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/google"
	"keystone/internal/notify"
	"keystone/internal/problems"
	"keystone/internal/secrets"
	"keystone/internal/signin"
	"keystone/internal/state"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

var ctx = context.Background()

type rig struct {
	t         *testing.T
	in        *tenant.Install
	s         *tenant.Store
	k         *Keeper
	h         http.Handler
	token     string
	now       time.Time
	events    []google.Entry
	connected bool
	broken    error
	rang      []notify.Event
	off       bool
}

// newRig has one person in Winnipeg, on a Wednesday at five to seven.
func newRig(t *testing.T) *rig {
	zone, err := time.LoadLocation("America/Winnipeg")
	if err != nil {
		t.Fatal(err)
	}
	g := &rig{t: t, connected: true, now: time.Date(2026, 12, 2, 6, 55, 0, 0, zone)}
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, zone) }
	g.events = []google.Entry{
		{ID: "e0holiday", Title: "Harbour holiday", Start: at(2, 0, 0), End: at(3, 0, 0), AllDay: true},
		{ID: "e1dentist_20261202T150000Z", Title: "Dentist", Where: "Harbour Street clinic", Start: at(2, 9, 0), End: at(2, 10, 0)},
		{ID: "e2committee", Title: "Harbour committee", Start: at(3, 18, 0), End: at(3, 19, 0)},
	}
	if g.in, err = tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper()); err != nil {
		t.Fatal(err)
	}
	p, err := g.in.Create("Brief Person One")
	if err != nil {
		t.Fatal(err)
	}
	if g.s, err = g.in.Store(p.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.s.Close() })
	g.set("agents.time_zone", "America/Winnipeg")
	g.k = New(Options{Install: g.in, Now: func() time.Time { return g.now }, Logf: t.Logf,
		Agenda: func(_ context.Context, s *tenant.Store, from, to time.Time) ([]google.Entry, bool, error) {
			if want := time.Date(g.now.Year(), g.now.Month(), g.now.Day(), 0, 0, 0, 0, zone); !from.Equal(want) || !to.Equal(want.AddDate(0, 0, 2)) {
				t.Errorf("the calendar was read from %s to %s", from, to)
			}
			return g.events, g.connected, g.broken
		},
		Notify: func(_ *tenant.Store, e notify.Event) { g.rang = append(g.rang, e) },
		Off:    func(context.Context, *tenant.Store, string) (bool, error) { return g.off, nil }})
	reg, _ := settings.Registry()
	so, err := signin.ReadOptions(func(key string) (string, bool) { s, ok := settings.Lookup(reg, key); return s.Default, ok })
	if err != nil {
		t.Fatal(err)
	}
	const password = "an invented long password"
	if err := signin.SetPassword(g.s, password, so); err != nil {
		t.Fatal(err)
	}
	if g.token, _, err = signin.SignIn(g.s, password, so); err != nil {
		t.Fatal(err)
	}
	if g.h, err = api.Handler(api.Options{Install: g.in, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, g.k.Routes()); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *rig) set(key, value string) {
	g.t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		g.t.Fatal(err)
	}
	if err := tenantsettings.Set(ctx, g.s, reg, tenantsettings.Person, key, value); err != nil {
		g.t.Fatal(err)
	}
}

func (g *rig) call(method, path, body string, want int, out any) string {
	g.t.Helper()
	r := httptest.NewRequest(method, "http://keystone.test/api/v1/"+path, strings.NewReader(body))
	if body != "" {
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

func (g *rig) promise(words, due string, confirmed bool) state.Item {
	g.t.Helper()
	it, _, err := state.Add(ctx, g.s, state.New{Kind: state.KindPromise, Words: words, Owes: state.OwesMe, Due: due, Source: state.FromChat, SourceID: "chat1/turn1", Confirmed: confirmed}, g.now)
	if err != nil {
		g.t.Fatal(err)
	}
	return it
}

// today is today's brief as "kind line tap", and fails when there is none.
func (g *rig) today() []string {
	g.t.Helper()
	b, ok, err := Read(ctx, g.s, g.now.Format(day))
	if err != nil || !ok {
		g.t.Fatalf("there is no brief for today (%v)", err)
	}
	out := []string{}
	for _, it := range b.Items {
		l := strings.TrimSpace(it.Kind + " " + it.At + " " + it.Line + " " + it.Tap)
		if it.LeftOut {
			l = "(" + l + ")"
		}
		out = append(out, l)
	}
	return out
}

func same(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the brief is\n%s\nand should be\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheBriefIsWrittenOnceAtItsTimeAndRings(t *testing.T) {
	g := newRig(t)
	g.promise("return the ladder", "2026-11-28", true)
	g.promise("send the lease", "2026-12-04", true)
	g.promise("mend the net", "2026-12-20", true)
	g.promise("book the slip", "", false)
	g.k.Sweep(ctx)
	if has, _ := written(ctx, g.s, "2026-12-02"); has || len(g.rang) != 0 {
		t.Fatal("it was written before its time")
	}
	g.now = g.now.Add(6 * time.Minute)
	g.k.Sweep(ctx)
	g.k.Sweep(ctx)
	same(t, g.today(), "today  Harbour holiday", "today 09:00 Dentist", "overdue 2026-11-28 Return the ladder", "due 2026-12-04 Send the lease", "ask  Book the slip", "tomorrow 18:00 Harbour committee")
	if len(g.rang) != 1 || g.rang[0].Kind != notify.KindBrief || !g.rang[0].Asked || g.rang[0].ChatID != "" {
		t.Errorf("the notices are %+v", g.rang)
	}
	list, err := audit.List(ctx, g.s, audit.Filter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	for _, e := range list {
		if e.Kind == audit.KindModel {
			t.Error("a model was asked")
		}
		if e.Actor == "brief" {
			reads++
		}
	}
	if reads != 1 {
		t.Errorf("the calendar's read is in the audit log %d times", reads)
	}
}

func TestALateBriefIsWrittenTheSameDayWithoutWhatIsOver(t *testing.T) {
	g := newRig(t)
	g.now = g.now.Add(5 * time.Hour)
	g.k.Sweep(ctx)
	same(t, g.today(), "today  Harbour holiday", "tomorrow 18:00 Harbour committee")
	if len(g.rang) != 1 || g.rang[0].Asked {
		t.Errorf("the notices are %+v", g.rang)
	}
}

func TestNoBriefWhenItIsOffPausedOrTheViewIsNotTheirs(t *testing.T) {
	for name, stop := range map[string]func(g *rig){
		"off":    func(g *rig) { g.set(KeyOn, "false") },
		"paused": func(g *rig) { g.set("agents.paused", "true") },
		"view":   func(g *rig) { g.off = true },
	} {
		g := newRig(t)
		g.now = g.now.Add(time.Hour)
		stop(g)
		g.k.Sweep(ctx)
		if has, err := written(ctx, g.s, "2026-12-02"); has || err != nil {
			t.Errorf("%s: a brief was written (%v)", name, err)
		}
	}
}

func TestAnEmptyBriefRingsNoPhone(t *testing.T) {
	g := newRig(t)
	g.events, g.now = nil, g.now.Add(time.Hour)
	g.k.Sweep(ctx)
	if got := g.today(); len(got) != 0 || len(g.rang) != 0 {
		t.Errorf("the brief is %v, and %d notices were sent", got, len(g.rang))
	}
}

func TestACalendarThatFailsIsAProblemAndTheBriefStillComes(t *testing.T) {
	g := newRig(t)
	g.promise("send the lease", "2026-12-02", true)
	g.now, g.broken = g.now.Add(10*time.Minute), errors.New("Google did not answer.")
	g.k.Sweep(ctx)
	same(t, g.today(), "due 2026-12-02 Send the lease", "problem  Your calendar could not be read for the brief: Google did not answer.")
	g.broken = nil
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today(), "today  Harbour holiday", "today 09:00 Dentist", "due 2026-12-02 Send the lease", "tomorrow 18:00 Harbour committee")
	if list, _ := problems.List(ctx, g.s); len(list) != 0 {
		t.Errorf("the problem did not end: %+v", list)
	}
	// Nobody connected is no problem.
	g.connected, g.events = false, nil
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today(), "due 2026-12-02 Send the lease")
}

func TestWhatIsPressedChangesTheListAndLaterBriefs(t *testing.T) {
	g := newRig(t)
	lease, slip, net := g.promise("send the lease", "2026-12-02", true), g.promise("book the slip", "", false), g.promise("mend the net", "", false)
	g.call("POST", "brief", "", 200, nil)
	tap := func(kind, ref, tap string) Reply {
		t.Helper()
		body, _ := json.Marshal(TapBody{Day: "2026-12-02", Kind: kind, Ref: ref, Tap: tap})
		var out Reply
		g.call("POST", "brief/tap", string(body), 200, &out)
		return out
	}
	is := func(id, status string, confirmed bool) {
		t.Helper()
		if it, err := state.Get(ctx, g.s, id); err != nil || it.Status != status || it.Confirmed != confirmed {
			t.Errorf("%q is %s, confirmed %v (%v)", it.Words, it.Status, it.Confirmed, err)
		}
	}
	tap(KindDue, lease.ID, TapDone)
	is(lease.ID, state.Done, true)
	tap(KindDue, lease.ID, TapUndo)
	is(lease.ID, state.Open, true)
	tap(KindAsk, slip.ID, TapDone)
	is(slip.ID, state.Open, true)
	tap(KindAsk, slip.ID, TapUndo)
	is(slip.ID, state.Open, false)
	tap(KindAsk, net.ID, TapDismissed)
	is(net.ID, state.Dropped, false)
	tap(KindToday, "e1dentist_20261202T150000Z", TapStopped)
	tap(KindTomorrow, "e2committee", TapDismissed)
	g.call("POST", "brief/tap", `{"day":"2026-12-02","kind":"due","ref":"nothing","tap":"done"}`, 404, nil)
	g.call("POST", "brief/tap", `{"day":"2026-12-02","kind":"due","ref":"`+lease.ID+`","tap":"burn"}`, 400, nil)

	// Writing it again keeps what was pressed.
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today(), "today  Harbour holiday", "today 09:00 Dentist stopped", "due 2026-12-02 Send the lease", "ask  Book the slip", "ask  Mend the net dismissed", "tomorrow 18:00 Harbour committee dismissed")

	// Next week's visit of the same series stays out; the committee does not.
	g.now = g.now.AddDate(0, 0, 7)
	for i := range g.events {
		g.events[i].Start, g.events[i].End = g.events[i].Start.AddDate(0, 0, 7), g.events[i].End.AddDate(0, 0, 7)
	}
	g.events[1].ID = "e1dentist_20261209T150000Z"
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today(), "today  Harbour holiday", "overdue 2026-12-02 Send the lease", "ask  Book the slip", "tomorrow 18:00 Harbour committee")
	var stopped StoppedReply
	g.call("GET", "brief/stopped", "", 200, &stopped)
	if len(stopped.Stopped) != 1 || stopped.Stopped[0].Ref != "e1dentist" || stopped.Stopped[0].Line != "Dentist" {
		t.Fatalf("stopped: %+v", stopped)
	}
	g.call("DELETE", "brief/stopped/event/e1dentist", "", 204, nil)
	g.call("DELETE", "brief/stopped/event/e1dentist", "", 404, nil)
	g.call("POST", "brief", "", 200, nil)
	if got := g.today(); len(got) != 5 {
		t.Errorf("after it was let back in the brief is %v", got)
	}
	var r Reply
	g.call("GET", "brief?day=2026-12-02", "", 200, &r)
	if r.Brief == nil || r.Brief.Day != "2026-12-02" || r.Today != "2026-12-09" || len(r.Days) != 2 || r.Time != "07:00" || !r.On {
		t.Errorf("an earlier one is read as %+v", r)
	}
	g.call("GET", "brief?day=soon", "", 400, nil)
}

func TestTheListIsKeptByHand(t *testing.T) {
	g := newRig(t)
	var it state.Item
	g.call("POST", "state", `{"kind":"promise","words":"bring the key","who":"Sam","owes":"them","due":"2026-12-05"}`, 201, &it)
	if !it.Confirmed || it.Source != state.FromHand || Say(it) != "Sam owes you: bring the key" {
		t.Errorf("it was kept as %+v, said as %q", it, Say(it))
	}
	g.call("POST", "state", `{"kind":"promise","words":"bring the key"}`, 400, nil)
	g.call("PATCH", "state/"+it.ID, `{"status":"done"}`, 200, &it)
	g.call("PATCH", "state/nothing", `{"status":"done"}`, 404, nil)
	var list StateReply
	g.call("GET", "state", "", 200, &list)
	if len(list.Open) != 0 || len(list.Closed) != 1 || list.Today != "2026-12-02" {
		t.Errorf("the list is %+v", list)
	}
}

func TestMostPromisesHolds(t *testing.T) {
	g := newRig(t)
	g.events = nil
	g.set(KeyMaxItems, "2")
	g.promise("mend the net", "2026-11-20", true)
	g.promise("return the ladder", "2026-11-28", true)
	g.promise("book the slip", "2026-12-03", true)
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today(), "overdue 2026-11-28 Return the ladder", "overdue 2026-11-20 Mend the net", "(due 2026-12-03 Book the slip)")
}
