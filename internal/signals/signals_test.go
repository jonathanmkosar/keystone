package signals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keystone/internal/audit"
	"keystone/internal/google"
	"keystone/internal/google/googletest"
	"keystone/internal/problems"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

var ctx = context.Background()

type rig struct {
	t     *testing.T
	in    *tenant.Install
	s     *tenant.Store
	k     *Keeper
	stand *googletest.Server
	now   time.Time
	gone  bool
	off   bool
}

// newRig has one person whose mail and calendar are the stand-in Google's.
func newRig(t *testing.T) *rig {
	g := &rig{t: t, stand: googletest.New(), now: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(g.stand)
	t.Cleanup(srv.Close)
	const refresh = "invented-refresh"
	g.stand.AddRefresh(refresh, google.ScopesFor(google.Services()))
	token := g.access(srv, refresh)
	var err error
	if g.in, err = tenant.OpenWithKeeper(filepath.Join(t.TempDir(), "data"), secrets.NewMemoryKeeper()); err != nil {
		t.Fatal(err)
	}
	p, err := g.in.Create("Signal Person One")
	if err != nil {
		t.Fatal(err)
	}
	if g.s, err = g.in.Store(p.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.s.Close() })
	g.set("agents.time_zone", "UTC")
	g.k = NewKeeper(Options{Install: g.in, Config: Config{Poll: 2 * time.Minute, AskTimeout: time.Minute}, Now: func() time.Time { return g.now }, Logf: t.Logf,
		Google: func(context.Context, *tenant.Store, google.Service) (google.API, func(error) error, bool, error) {
			return google.API{HTTP: srv.Client(), Endpoints: g.stand.Endpoints(srv.URL), Access: func(context.Context) (string, error) { return token, nil }},
				func(err error) error { return err }, !g.gone, nil
		},
		Off: func(context.Context, *tenant.Store) (bool, error) { return g.off, nil }})
	return g
}

func (g *rig) access(srv *httptest.Server, refresh string) string {
	g.t.Helper()
	resp, err := srv.Client().PostForm(srv.URL+"/token", map[string][]string{"client_id": {googletest.ClientID}, "client_secret": {googletest.ClientSecret},
		"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	if err != nil {
		g.t.Fatal(err)
	}
	defer resp.Body.Close()
	var got struct {
		Access string `json:"access_token"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&got) != nil || got.Access == "" {
		g.t.Fatalf("the stand-in gave no access token: %d", resp.StatusCode)
	}
	return got.Access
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

// later asks again after some time, as the server does.
func (g *rig) later(d time.Duration) {
	g.t.Helper()
	g.now = g.now.Add(d)
	g.k.Sweep(ctx)
}

// inbox is every signal as "kind who: subject", the oldest first.
func (g *rig) inbox() string {
	g.t.Helper()
	list, err := List(ctx, g.s, 1000, New)
	if err != nil {
		g.t.Fatal(err)
	}
	var out []string
	for _, s := range list {
		line := s.Kind + " " + s.Subject
		if s.Source == Calendar {
			line += " | " + s.Snippet
		}
		out = append([]string{line}, out...)
	}
	return strings.Join(out, "\n")
}

func (g *rig) want(what string, lines ...string) {
	g.t.Helper()
	if got := g.inbox(); got != strings.Join(lines, "\n") {
		g.t.Errorf("%s, the inbox is\n%s\nand should be\n%s", what, got, strings.Join(lines, "\n"))
	}
}

func (g *rig) mail(id, subject string, labels ...string) {
	g.stand.AddMail(googletest.Mail{ID: id, Thread: "t-" + id, From: "Harbour Office <office@harbour.example>", Subject: subject, Text: "The body of " + id + ".", Labels: labels, Sent: g.now})
}

var firstMail = []string{"mail_in Lunch on Friday?", "mail_in Timetable change", "mail_in Tide tables for December"}

func TestEachMessageIsWrittenDownOnce(t *testing.T) {
	g := newRig(t)
	g.later(0)
	// The first time the last days are read back, and a calendar's events
	// are what is there and not news.
	g.want("at first", firstMail...)
	g.mail("n1", "Mooring fees")
	g.mail("n2", "Re: Mooring fees", "SENT")
	g.mail("n3", "Not finished", "DRAFT")
	g.mail("n4", "You have won", "SPAM")
	g.later(2 * time.Minute)
	all := append(append([]string{}, firstMail...), "mail_in Mooring fees", "mail_out Re: Mooring fees")
	g.want("after new mail", all...)
	g.later(2 * time.Minute)
	g.want("asked again", all...)

	list, err := List(ctx, g.s, 1, New)
	if err != nil || len(list) != 1 || list[0].Ref != "n2" || !list[0].At.Equal(g.now.Add(-4*time.Minute)) {
		t.Errorf("the newest is %+v (%v)", list, err)
	}
	for _, c := range g.stand.Calls() {
		if c.Method == "GET" && c.Query.Get("format") == "full" {
			t.Errorf("a message's own words were read: %s", c.Path)
		}
	}
}

func TestAMarkerTooOldReadsTheLastDaysAgain(t *testing.T) {
	g := newRig(t)
	g.stand.Page = 2 // every list comes in pages
	g.later(0)
	g.stand.Forget()
	for i := range 5 {
		g.mail(fmt.Sprintf("p%d", i), fmt.Sprintf("Notice %d", i))
	}
	g.stand.Forget()
	g.later(24 * time.Hour)
	want := append([]string{}, firstMail...)
	for i := range 5 {
		want = append(want, fmt.Sprintf("mail_in Notice %d", i))
	}
	g.want("after a day away", want...)
	g.mail("q1", "One more")
	g.mail("q2", "And another")
	g.mail("q3", "The last")
	g.later(2 * time.Minute)
	g.want("on the new marker", append(want, "mail_in One more", "mail_in And another", "mail_in The last")...)
}

func TestTheFirstReadIsHeldToItsSettings(t *testing.T) {
	g := newRig(t)
	g.set(KeyFirstMost, "1")
	g.set(KeyFirstDays, "3")
	g.later(0)
	g.want("at first", "mail_in Tide tables for December")
	for _, c := range g.stand.Calls() {
		if q := c.Query.Get("q"); q != "" && !strings.HasPrefix(q, "newer_than:3d ") {
			t.Errorf("the first read asked for %q", q)
		}
	}
}

func TestGoogleDownIsOneProblemAndNothingIsLost(t *testing.T) {
	g := newRig(t)
	g.later(0)
	g.stand.Down(true)
	g.mail("n1", "Mooring fees")
	g.later(2 * time.Minute)
	list, err := problems.List(ctx, g.s)
	if err != nil || len(list) != 2 || !strings.Contains(list[0].What+list[1].What, "Your mail could not be read") {
		t.Fatalf("the problems are %+v (%v)", list, err)
	}
	// It is not asked every two minutes while it is down.
	before := len(g.stand.Calls())
	g.later(2 * time.Minute)
	if n := len(g.stand.Calls()); n != before {
		t.Errorf("it was asked %d more times at once", n-before)
	}
	g.stand.Down(false)
	g.later(4 * time.Minute)
	g.want("after it came back", append(append([]string{}, firstMail...), "mail_in Mooring fees")...)
	if list, _ := problems.List(ctx, g.s); len(list) != 0 {
		t.Errorf("the problems are still %+v", list)
	}
}

func TestAStopHalfwayLosesAndRepeatsNothing(t *testing.T) {
	g := newRig(t)
	g.later(0)
	g.mail("n1", "Mooring fees")
	g.mail("n2", "Berth twelve")
	db, err := g.s.Watch()
	if err != nil {
		t.Fatal(err)
	}
	// The server stopped after the first of the two was written down and
	// before the marker was.
	if _, err := put(ctx, db, Signal{Source: Gmail, Ref: "n1", Kind: MailIn, Subject: "Mooring fees", At: g.now}, g.now); err != nil {
		t.Fatal(err)
	}
	g.later(2 * time.Minute)
	g.want("after the start", append(append([]string{}, firstMail...), "mail_in Mooring fees", "mail_in Berth twelve")...)

	// One that is stopped while it asks says so and keeps no marker.
	g.mail("n3", "The gate")
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err := g.k.Ask(stopped, g.s); !errors.Is(err, context.Canceled) {
		t.Errorf("a stop gave %v", err)
	}
	g.later(2 * time.Minute)
	if !strings.Contains(g.inbox(), "The gate") {
		t.Error("what came during the stop is lost")
	}
}

func TestTheCalendarsChangesAreToldAndItsOldEventsAreNot(t *testing.T) {
	g := newRig(t)
	g.set(KeyFirstMost, "0")
	day := func(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, time.UTC) }
	g.stand.PutEvent(googletest.Event{ID: "far", Title: "Far away", Start: day(24, 9).AddDate(0, 0, 40), End: day(24, 10).AddDate(0, 0, 40), Changed: day(1, 0)})
	g.set(KeyCalendarAhead, "30")
	g.later(0)
	g.want("at first")

	g.later(2 * time.Minute)
	g.stand.PutEvent(googletest.Event{ID: "e9boat", Title: "Boat survey", Where: "Slip four", By: "surveyor@harbour.example", Start: day(26, 9), End: day(26, 10), Changed: g.now})
	for _, d := range []int{25, 26, 27} {
		g.stand.PutEvent(googletest.Event{ID: fmt.Sprintf("e8watch_202611%dT080000Z", d), Title: "Harbour watch", Start: day(d, 8), End: day(d, 9), Changed: g.now})
	}
	g.stand.PutEvent(googletest.Event{ID: "e1dentist", Title: "Dentist", Where: "Harbour Street clinic", Start: day(28, 15), End: day(28, 16), Changed: g.now})
	g.stand.CancelEvent("e2committee")
	g.later(2 * time.Minute)
	got := strings.Split(g.inbox(), "\n")
	want := map[string]bool{
		"event_new Boat survey | New: Thursday, November 26 at 09:00, Slip four":                                                  true,
		"event_new Harbour watch | New: Wednesday, November 25 at 08:00":                                                          true,
		"event_changed Dentist | Now Saturday, November 28 at 15:00, Harbour Street clinic. It was Friday, November 27 at 16:00.": true,
		"event_cancelled Harbour committee | Cancelled. It was Tuesday, December 1 at 00:00.":                                     true,
	}
	if len(got) != len(want) {
		t.Errorf("the inbox is %q", got)
	}
	for _, line := range got {
		if !want[line] {
			t.Errorf("not expected: %s", line)
		}
	}
	list, _ := List(ctx, g.s, 10, New)
	for _, s := range list {
		if s.Subject == "Boat survey" && (s.Who != "surveyor@harbour.example" || !s.Starts.Equal(day(26, 9))) {
			t.Errorf("the survey is %+v", s)
		}
	}
	// Moved past what is read, it is moved and not cancelled; and an old
	// event that came near enough to be read is no news.
	g.stand.PutEvent(googletest.Event{ID: "e1dentist", Title: "Dentist", Where: "Harbour Street clinic", Start: day(28, 15).AddDate(0, 0, 60), End: day(28, 16).AddDate(0, 0, 60), Changed: g.now})
	g.later(2 * time.Minute)
	g.later(12 * 24 * time.Hour)
	text := g.inbox()
	if !strings.Contains(text, "event_changed Dentist | Now Wednesday, January 27 at 15:00") || strings.Contains(text, "event_cancelled Dentist") || strings.Contains(text, "Far away") {
		t.Errorf("the inbox is\n%s", text)
	}
	n := len(strings.Split(text, "\n"))
	g.later(2 * time.Minute)
	if again := len(strings.Split(g.inbox(), "\n")); again != n {
		t.Errorf("asked again with nothing changed, the inbox went from %d to %d", n, again)
	}
}

func TestQuietAsksAreOneLineAnHour(t *testing.T) {
	g := newRig(t)
	g.later(0)
	count := func() (n int) {
		list, err := audit.List(ctx, g.s, audit.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range list {
			if e.Actor == "signals" && e.Action == "gmail_whats_new" {
				n++
			}
		}
		return n
	}
	if n := count(); n != 1 {
		t.Fatalf("the first ask is %d lines", n)
	}
	for range 60 { // two hours
		g.later(2 * time.Minute)
	}
	if n := count(); n < 2 || n > 3 {
		t.Errorf("two quiet hours are %d more lines", n-1)
	}
}

func TestNothingIsAskedWhenItIsOffPausedOrNotConnected(t *testing.T) {
	g := newRig(t)
	before := len(g.stand.Calls())
	g.set(KeyOn, "false")
	g.later(0)
	g.set(KeyOn, "true")
	g.off = true
	g.later(0)
	g.off, g.gone = false, true
	g.later(0)
	g.gone = false
	g.set("agents.paused", "true")
	g.later(0)
	if n := len(g.stand.Calls()); n != before {
		t.Errorf("Google was asked %d times", n-before)
	}
	g.set("agents.paused", "false")
	g.later(0)
	g.want("after going on", firstMail...)
}

func TestOldSignalsGoAndWaitingOnesStay(t *testing.T) {
	g := newRig(t)
	g.later(0)
	db, _ := g.s.Watch()
	if _, err := db.Exec("UPDATE signals SET state = 'waiting' WHERE ref = 'm4c5d6'"); err != nil {
		t.Fatal(err)
	}
	g.now = g.now.AddDate(0, 0, 100)
	for range 40 {
		g.later(2 * time.Minute)
	}
	if got := g.inbox(); got != "" {
		t.Errorf("kept past their time: %s", got)
	}
	if list, _ := List(ctx, g.s, 10, Waiting); len(list) != 1 {
		t.Errorf("the one that waits is gone: %+v", list)
	}
}
