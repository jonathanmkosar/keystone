package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/knowledge/recall"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/approval"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// Signed-in sites and the sign-in view (P10-09), with the fake driver: a
// stand-in site whose sign-in form is at login.harbour.example (on the
// install's block list, taken off for the person who lists the site), a
// session cookie for harbour.example, a page behind it, and a second site
// that sets a cookie of its own during the sign-in. Every name, address,
// password and value is invented. chromium_test.go drives the real browser
// against a stand-in site served on this machine.

const (
	standInSite     = "harbour.example"
	standInFront    = "https://login.harbour.example/"
	standInBehind   = "https://harbour.example/berths"
	standInConfirm  = "https://harbour.example/confirm"
	standInPassword = "lantern-test-only-7319"
	standInSession  = "harbour_session"
	otherSiteValue  = "hop-value-from-another-site"
)

// signInPages are the stand-in site's pages.
func signInPages() map[string]FakePage {
	return map[string]FakePage{
		standInFront: {Title: "Sign in to the harbour office", Text: "Your password, please.", SignIn: &FakeSignIn{
			Password: standInPassword, Cookie: standInSession, Domain: "." + standInSite, Next: standInBehind,
			Others: []Cookie{{Name: "hop", Value: otherSiteValue, Domain: "ferry.example", Path: "/"}},
		}},
		standInBehind: {
			Title: "Your berths", Text: "Signed in as Ada Lantern. Berth 7 is yours.", NeedsCookie: standInSession,
			OutTitle: "Signed out", OutText: "Sign in to see your berths.",
			Elements: []FakeElement{
				{Element: guard.Element{Tag: "button", Type: "submit", Label: "Add"}, Sends: "https://harbour.example/roster"},
				{Element: guard.Element{Tag: "a", Label: "Confirm", Href: standInConfirm}, Goes: standInConfirm},
				{Element: guard.Element{Tag: "a", Label: "Ferries", Href: "https://ferry.example/"}, Goes: "https://ferry.example/"},
			},
		},
		standInConfirm: {Title: "Confirm it is you", NeedsCookie: standInSession, OutTitle: "Signed out", Elements: []FakeElement{
			{Element: guard.Element{Tag: "input", Type: "password", Name: "password", Label: "Password", Editable: true, InPasswordForm: true}},
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Confirm", InPasswordForm: true}, Sends: standInConfirm},
		}},
		"https://harbour.example/roster": {Title: "Added", Text: "Berth 8 is added."},
		"https://ferry.example/":         {Title: "Ferry times", Text: "On time."},
		"https://harbour.example/odd":    {Title: "Odd", NeedsCookie: standInSession, Plants: []guard.Cookie{{Name: "SID", Domain: ".mail.example"}}},
	}
}

// signInRig is the rig with the stand-in site, the sign-in form's host on
// the install's block list, and a request id on the context.
func signInRig(t *testing.T, tune func(*Options)) *rig {
	t.Helper()
	g := newRig(t, func(o *Options) {
		o.Blocked = append(o.Blocked, "login.harbour.example")
		o.SiteAddress = func(domain string) string {
			if domain == standInSite {
				return standInFront
			}
			return "https://" + domain + "/"
		}
		if tune != nil {
			tune(o)
		}
	})
	g.fake.Pages = signInPages()
	return g
}

func reqCtx() context.Context { return audit.WithRequestID(context.Background(), audit.NewRequestID()) }

// keys are the sign-in view's key events for a text, and Enter.
func keys(text string) []InputEvent {
	var out []InputEvent
	for _, r := range text {
		out = append(out, InputEvent{Type: "key", Key: string(r)})
	}
	return append(out, InputEvent{Type: "key", Key: "Enter"})
}

// signInAs lists the stand-in site and signs in through the view with
// password, then Done or Cancel. It returns the site and the session
// cookie's value, read from the browser before the view closed.
func (g *rig) signInAs(password string, keep bool) (Site, string) {
	g.t.Helper()
	x, err := AddSite(context.Background(), g.store, standInSite)
	if err != nil {
		g.t.Fatal(err)
	}
	if _, err := g.pool.OpenSignIn(reqCtx(), g.store, x.ID); err != nil {
		g.t.Fatalf("the sign-in view did not open: %v", err)
	}
	f, err := g.pool.SignInFrame(reqCtx(), g.store, keys(password))
	if err != nil || !f.Open || f.Shot < 1 {
		g.t.Fatalf("the first poll gave %+v, %v", f, err)
	}
	if shot, ok := g.pool.SignInShot(g.store.TenantID(), f.Shot); !ok || len(shot) < 2 || shot[0] != 0xff {
		g.t.Fatalf("the first poll's screenshot is not served: %v", ok)
	}
	if _, ok := g.pool.SignInShot("0123456789abcdef", f.Shot); ok {
		g.t.Fatal("another person was served the view's screenshot")
	}
	value := ""
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		f, _ = g.pool.SignInFrame(reqCtx(), g.store, nil)
		if f.URL == standInBehind {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if sess := g.pool.existing(g.store.TenantID()); sess != nil && sess.b != nil {
		all, _ := sess.b.AllCookies(context.Background())
		for _, c := range all {
			if c.Name == standInSession {
				value = c.Value
			}
		}
	}
	if _, err := g.pool.CloseSignIn(reqCtx(), g.store, keep); err != nil {
		g.t.Fatalf("closing the view gave %v", err)
	}
	return x, value
}

// folderHolds says whether any file in the person's folder holds b.
func folderHolds(t *testing.T, s *tenant.Store, b []byte) []string {
	t.Helper()
	dir, err := tenantFolder(s)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err == nil && bytes.Contains(raw, b) {
			found = append(found, p)
		}
		return nil
	})
	return found
}

func TestTheSignInViewSendsThePersonsKeysAndKeepsOnlyTheListedSitesCookiesSealed(t *testing.T) {
	g := signInRig(t, nil)
	x, value := g.signInAs(standInPassword, true)
	if !strings.HasPrefix(value, "fakesession") {
		t.Fatalf("the person's keys did not sign in: the session cookie is %q", value)
	}
	// The form was sent once, by the person's own Enter, from the login host
	// the install blocks and the person's site takes off the block list.
	if sent := g.fake.Sent(); len(sent) != 1 || sent[0] != standInFront {
		t.Errorf("the sign-in view sent %v", sent)
	}

	// The sealed file: the site's cookies alone, no value in plain text.
	kept, err := keptCookies(g.store, x)
	if err != nil || len(kept) != 1 || kept[0].Name != standInSession || kept[0].Value != value {
		t.Fatalf("the kept cookies are %+v, %v", kept, err)
	}
	raw, err := g.store.FilesFolder().ReadFile(keptName(x.ID))
	if err != nil || !bytes.HasPrefix(raw, []byte("KSFILE01")) {
		t.Fatalf("the site's file is not sealed: %v", err)
	}
	for _, secret := range []string{value, standInPassword, otherSiteValue} {
		if found := folderHolds(t, g.store, []byte(secret)); len(found) > 0 {
			t.Errorf("%q is in plain text in %v", secret[:6], found)
		}
	}
	// The password and the typing are in no audit entry, and the close names
	// the kept cookie and never its value.
	entries, err := audit.List(context.Background(), g.store, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var opened, closed int
	for _, e := range entries {
		all := e.Action + e.Sent + e.Received
		if strings.Contains(all, standInPassword) || strings.Contains(all, value) || strings.Contains(all, otherSiteValue) {
			t.Errorf("an audit entry holds the password or a value: %+v", e)
		}
		switch e.Action {
		case ActionSignInOpened:
			opened++
		case ActionSignInClosed:
			closed++
			if !strings.Contains(e.Received, `"harbour.example":["harbour_session"]`) || !strings.Contains(e.Received, `"how":"done"`) {
				t.Errorf("the close says %s", e.Received)
			}
		}
	}
	if opened != 1 || closed != 1 {
		t.Errorf("the view's audit entries are %d opened, %d closed", opened, closed)
	}
	sites, _ := Sites(context.Background(), g.store)
	if len(sites) != 1 || sites[0].SignedIn == "" {
		t.Errorf("the site reads %+v", sites)
	}

	// A new browser for a turn opens the page behind the sign-in signed in,
	// and its first line says so.
	if g.pool.Running() != 0 {
		t.Fatal("the view's browser is still running after Done")
	}
	out, err := g.direct(OpenName, `{"url":"`+standInBehind+`"}`)
	if err != nil || !strings.Contains(out, "“Your berths”") {
		t.Fatalf("the page behind the sign-in gave %q, %v", out, err)
	}
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.HasPrefix(first, tools.OutsideMark+" Signed in to harbour.example as you. Opened the page") {
		t.Errorf("the first line is %q", first)
	}
	read, err := g.direct(ReadName, `{}`)
	if err != nil || !strings.Contains(read, "Signed in as Ada Lantern") || !strings.Contains(strings.SplitN(read, "\n", 2)[0], "Signed in to harbour.example as you.") {
		t.Errorf("reading it gave %q, %v", read, err)
	}
	if sites, _ := Sites(context.Background(), g.store); len(sites) != 1 || sites[0].Used == "" {
		t.Errorf("the site's last use is not kept: %+v", sites)
	}

	// Forget: the file and the row go, the browser closes, and the page is signed out.
	got, err := ForgetSite(context.Background(), g.store, x.ID)
	if err != nil || got.Domain != standInSite {
		t.Fatal(err)
	}
	g.pool.closePerson(g.store.TenantID(), func() error { return nil })
	if _, err := g.store.FilesFolder().ReadFile(keptName(x.ID)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the sealed file is still there: %v", err)
	}
	out, err = g.direct(OpenName, `{"url":"`+standInBehind+`"}`)
	if err != nil || !strings.Contains(out, "“Signed out”") || strings.Contains(out, "Signed in to") {
		t.Errorf("after Forget the page gave %q, %v", out, err)
	}
}

func TestCancelAndTheIdleTimeKeepNothing(t *testing.T) {
	g := signInRig(t, func(o *Options) { o.SignInIdle = 150 * time.Millisecond })
	x, value := g.signInAs(standInPassword, false)
	if value == "" {
		t.Fatal("the view did not sign in")
	}
	if kept, err := keptCookies(g.store, x); err != nil || len(kept) != 0 {
		t.Errorf("Cancel kept %v, %v", kept, err)
	}
	// Opened and left: closed by itself as Cancel, the entry written at the
	// person's next call, with no install at hand.
	if _, err := g.pool.OpenSignIn(reqCtx(), g.store, x.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, open := g.pool.ViewOpen(g.store.TenantID()); !open {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	f, err := g.pool.SignInFrame(reqCtx(), g.store, nil)
	if err != nil || f.Open || f.Closed != ClosedIdle {
		t.Fatalf("after the idle time a poll gave %+v, %v", f, err)
	}
	entries, _ := audit.List(context.Background(), g.store, audit.Filter{})
	idle := 0
	for _, e := range entries {
		if e.Action == ActionSignInClosed && strings.Contains(e.Received, `"how":"idle"`) && e.Actor == "keystone" {
			idle++
		}
	}
	if idle != 1 {
		t.Errorf("the idle close is in the audit log %d times", idle)
	}
	if g.pool.Running() != 0 || g.fake.Open() != 0 {
		t.Error("the browser is still running after the idle close")
	}
}

func TestTheToolsWaitWhileThePersonSignsIn(t *testing.T) {
	g := signInRig(t, nil)
	x, err := AddSite(context.Background(), g.store, standInSite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.OpenSignIn(reqCtx(), g.store, x.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.direct(OpenName, `{"url":"https://ferry.example/"}`); err == nil || !strings.Contains(err.Error(), "in use by the person") {
		t.Errorf("a tool call while the view is open gave %v", err)
	}
	// An event of another shape, or past the window, is refused, and the
	// refusal quotes nothing typed.
	for _, ev := range []InputEvent{{Type: "drag"}, {Type: "click", X: 5000, Y: 1}, {Type: "key", Key: "NotAKeyName"}} {
		if _, err := g.pool.SignInFrame(reqCtx(), g.store, []InputEvent{ev}); err == nil || strings.Contains(err.Error(), "NotAKeyName") {
			t.Errorf("the event %+v gave %v", ev, err)
		}
	}
	g.pool.CloseSignIn(reqCtx(), g.store, false)
	// With browser use off, no view opens and no site is listed.
	g.on = false
	if _, err := g.pool.OpenSignIn(reqCtx(), g.store, x.ID); err == nil || err.Error() != Off {
		t.Errorf("with browser use off the view gave %v", err)
	}
}

func TestOnASignedInSiteAClickAsksAndPasswordsAreStillRefused(t *testing.T) {
	g := signInRig(t, nil)
	g.signInAs(standInPassword, true)
	if _, err := g.direct(OpenName, `{"url":"`+standInBehind+`"}`); err != nil {
		t.Fatal(err)
	}
	g.direct(ReadName, `{}`)

	// The turn asks which site a click acts on: it is the signed-in one, so
	// the decision asks under always, in a chat that has read nothing.
	click := `{"element":1,"label":"Add"}`
	site := SiteForCall(context.Background(), g.reg, g.store, g.chat, "call_"+ClickName, ClickName)
	if site != standInSite {
		t.Fatalf("SiteForCall gave %q", site)
	}
	d := approval.Decide(approval.Call{Tool: ClickName, Input: []byte(click), Policy: approval.Always, SignedIn: site != ""})
	if d.Verdict != approval.VerdictAsk || d.Reason != approval.ReasonSignedIn {
		t.Errorf("the decision is %+v", d)
	}
	if got := SignedInSummary(ClickName, []byte(click), site); got != "Click “Add” (element 1) on harbour.example, signed in as you." {
		t.Errorf("the card says %q", got)
	}
	// Declined, the registry is given no approval: nothing is sent.
	if res := g.through(ClickName, click); res.Status != tools.StatusRefused || res.Ran {
		t.Errorf("a click with no approval gave %s", res.Status)
	}
	sentBefore := len(g.fake.Sent())
	// A click run with no decision for the site, as if the page moved after
	// the turn asked, is not made.
	g.pool.takeDecided(g.store.TenantID(), g.chat, "call_"+ClickName)
	if _, err := g.direct(ClickName, click); err == nil || !strings.Contains(err.Error(), "not asked about as one there") {
		t.Errorf("an undecided click on the signed-in site gave %v", err)
	}
	if len(g.fake.Sent()) != sentBefore {
		t.Fatal("an undecided click sent something")
	}
	// Decided and approved, it is made once.
	SiteForCall(context.Background(), g.reg, g.store, g.chat, "call_"+ClickName, ClickName)
	out, err := g.direct(ClickName, click)
	if err != nil || !strings.Contains(out, "Signed in to harbour.example as you.") {
		t.Fatalf("the approved click gave %q, %v", out, err)
	}
	if sent := g.fake.Sent(); len(sent) != sentBefore+1 || sent[len(sent)-1] != "https://harbour.example/roster" {
		t.Errorf("the approved click sent %v", sent)
	}

	// The site's password field is still refused, and the model is told to
	// ask the person to sign in again.
	if _, err := g.direct(OpenName, `{"url":"`+standInConfirm+`"}`); err != nil {
		t.Fatal(err)
	}
	read, _ := g.direct(ReadName, `{}`)
	if !strings.Contains(read, "asks for a sign-in on harbour.example") {
		t.Errorf("the sign-in page reads %q", read)
	}
	SiteForCall(context.Background(), g.reg, g.store, g.chat, "call_"+TypeName, TypeName)
	if _, err := g.direct(TypeName, `{"element":1,"label":"Password","text":"harbour-lamp"}`); err == nil || !strings.Contains(err.Error(), "password field") || !strings.Contains(err.Error(), "sign in to harbour.example again") {
		t.Errorf("typing a password on the signed-in site gave %v", err)
	}
	SiteForCall(context.Background(), g.reg, g.store, g.chat, "call_"+ClickName, ClickName)
	if _, err := g.direct(ClickName, `{"element":2,"label":"Confirm"}`); err == nil || !strings.Contains(err.Error(), "never signs in") {
		t.Errorf("pressing the sign-in button gave %v", err)
	}
	if typed := g.fake.Typed(); len(typed) != 0 {
		t.Errorf("the browser typed %v", typed)
	}

	// A cookie for a site that is not listed still closes the browser.
	if _, err := g.direct(OpenName, `{"url":"https://harbour.example/odd"}`); err == nil || !strings.Contains(err.Error(), "mail.example") {
		t.Errorf("a cookie for an unlisted site gave %v", err)
	}
	if g.pool.Running() != 0 {
		t.Error("the browser that held a cookie for an unlisted site is still open")
	}
	// The guard's close kept nothing of that browser: the sign-in is the one Done kept.
	sites, _ := Sites(context.Background(), g.store)
	if kept, err := keptCookies(g.store, sites[0]); err != nil || len(kept) != 1 {
		t.Errorf("after the guard closed the browser the kept cookies are %v, %v", kept, err)
	}
}

func TestOnePersonsSignedInSiteIsNeverAnothers(t *testing.T) {
	g := signInRig(t, nil)
	x, _ := g.signInAs(standInPassword, true)
	other, err := g.in.Create("Bo Harbour")
	if err != nil {
		t.Fatal(err)
	}
	bo, err := g.in.Store(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer bo.Close()
	// Bo lists the same site and has Ada's sealed file put in his folder.
	theirs, err := AddSite(context.Background(), bo, standInSite)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := g.store.FilesFolder().ReadFile(keptName(x.ID))
	if err != nil {
		t.Fatal(err)
	}
	if err := bo.FilesFolder().MkdirAll(keptFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := bo.FilesFolder().WriteFile(keptName(theirs.ID), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := keptCookies(bo, theirs); err == nil {
		t.Error("Ada's sealed file opened with Bo's keys")
	}
	ch, err := chat.Create(bo)
	if err != nil {
		t.Fatal(err)
	}
	tool, _ := g.reg.Get(OpenName)
	out, err := tool.Run(context.Background(), tools.Input{Store: bo, Args: json.RawMessage(`{"url":"` + standInBehind + `"}`), ChatID: ch.ID, CallID: "bo"})
	if err != nil || !strings.Contains(out, "“Signed out”") || strings.Contains(out, "Signed in to") {
		t.Errorf("Bo's browser opened Ada's page as %q, %v", out, err)
	}
}

func TestAScheduledRunReadsASignedInSiteOnlyWhileTheSwitchIsOn(t *testing.T) {
	unattended := true
	g := signInRig(t, func(o *Options) {
		o.SitesUnattended = func(context.Context, *tenant.Store) bool { return unattended }
	})
	g.signInAs(standInPassword, true)
	// The rig's chat becomes a background task's work chat, as a scheduled
	// run's is.
	from, err := chat.Create(g.store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.store.DB().Exec(`INSERT INTO jobs (id, chat_id, work_chat_id, title, task, started_by, status, request_id, started_request, actor, budget_micros, max_rounds, created_at)
		VALUES ('job-1', ?, ?, 'Morning berths', 'Read my berths.', 'person', 'running', 'req-job-1', 'req-start', 'schedule', 1000000, 3, '2026-11-28T08:00:00Z')`, from.ID, g.chat); err != nil {
		t.Fatal(err)
	}
	out, err := g.direct(OpenName, `{"url":"`+standInBehind+`"}`)
	if err != nil || !strings.Contains(out, "“Your berths”") || !strings.Contains(out, "Signed in to harbour.example as you.") {
		t.Fatalf("the scheduled run's open gave %q, %v", out, err)
	}
	g.direct(ReadName, `{}`)
	// Its click asks, as any click on a signed-in site does.
	site := SiteForCall(context.Background(), g.reg, g.store, g.chat, "c-run", ClickName)
	if d := approval.Decide(approval.Call{Tool: ClickName, Input: []byte(`{"element":1,"label":"Add"}`), Policy: approval.Always, SignedIn: site != ""}); d.Verdict != approval.VerdictAsk {
		t.Errorf("the scheduled run's click decided %+v", d)
	}
	// Off: the browser holds none of the person's sign-ins for it.
	unattended = false
	out, err = g.direct(OpenName, `{"url":"`+standInBehind+`"}`)
	if err != nil || !strings.Contains(out, "“Signed out”") || strings.Contains(out, "Signed in to") {
		t.Errorf("with the switch off the scheduled run's open gave %q, %v", out, err)
	}
	// And the person's own chat is signed in again.
	mine, _ := chat.Create(g.store)
	tool, _ := g.reg.Get(OpenName)
	if out, err := tool.Run(context.Background(), tools.Input{Store: g.store, Args: json.RawMessage(`{"url":"` + standInBehind + `"}`), ChatID: mine.ID, CallID: "mine"}); err != nil || !strings.Contains(out, "“Your berths”") {
		t.Errorf("the person's own chat gave %q, %v", out, err)
	}
}

func TestASensitiveSiteHoldsTheChat(t *testing.T) {
	g := signInRig(t, nil)
	x, _ := g.signInAs(standInPassword, true)
	if _, err := SetSensitive(context.Background(), g.store, x.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := g.store.DB().Exec("INSERT INTO turns (id, chat_id, status, request_id, actor, input, created_at) VALUES ('turn-run', ?, 'running', 'req', 'person', '{}', '2026-11-28T10:00:00Z')", g.chat); err != nil {
		t.Fatal(err)
	}
	if _, err := g.direct(OpenName, `{"url":"https://ferry.example/"}`); err != nil {
		t.Fatal(err)
	}
	if h, _ := recall.Held(context.Background(), g.store, g.chat); h {
		t.Fatal("a page off the sensitive site held the chat")
	}
	if _, err := g.direct(OpenName, `{"url":"`+standInBehind+`"}`); err != nil {
		t.Fatal(err)
	}
	// Held, as recalled sensitive content holds a chat: its later calls go
	// only to local or trusted models (fixed rule 3).
	if h, err := recall.Held(context.Background(), g.store, g.chat); err != nil || !h {
		t.Fatalf("the sensitive site did not hold the chat: %v", err)
	}
	// The browser goes on, on that site only.
	if _, err := g.direct(ReadName, `{}`); err != nil {
		t.Errorf("reading the sensitive site in its held chat gave %v", err)
	}
	if _, err := g.direct(OpenName, `{"url":"https://ferry.example/"}`); err == nil || !strings.Contains(err.Error(), "opens only that site's pages") {
		t.Errorf("another site in the held chat gave %v", err)
	}
	// A chat held by anything else still has no browser.
	if _, err := g.store.DB().Exec("INSERT INTO turns (id, chat_id, status, request_id, actor, input, created_at) VALUES ('turn-space', ?, 'done', 'req2', 'person', '{}', '2026-11-28T09:00:00Z')", g.chat); err != nil {
		t.Fatal(err)
	}
	if err := recall.Hold(context.Background(), g.store, "turn-space", g.chat); err != nil {
		t.Fatal(err)
	}
	if _, err := g.direct(ReadName, `{}`); err == nil || !strings.Contains(err.Error(), "off in this chat") {
		t.Errorf("a chat held by a sensitive space gave %v", err)
	}
}

func TestTheSignInRoutesArePersonsOwn(t *testing.T) {
	g := signInRig(t, nil)
	call := func(s *tenant.Store, method, path, body string, handle func(http.ResponseWriter, *http.Request, api.Call), site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if site != "" {
			r.SetPathValue("site", site)
		}
		w := httptest.NewRecorder()
		handle(w, r, api.Call{Store: s})
		return w
	}
	w := call(g.store, "POST", api.Prefix+"browser/sites", `{"domain":"https://www.harbour.example/"}`, addSite, "")
	var x Site
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &x) != nil || x.Domain != standInSite {
		t.Fatalf("adding a site gave %d %s", w.Code, w.Body)
	}
	other, _ := g.in.Create("Bo Harbour")
	bo, _ := g.in.Store(other.ID)
	defer bo.Close()
	for _, c := range []struct {
		method string
		handle func(http.ResponseWriter, *http.Request, api.Call)
		body   string
	}{{"PATCH", patchSite, `{"sensitive":true}`}, {"DELETE", forgetSite, ""}} {
		if w := call(bo, c.method, api.Prefix+"browser/sites/"+x.ID, c.body, c.handle, x.ID); w.Code != http.StatusNotFound {
			t.Errorf("%s of Ada's site as Bo gave %d", c.method, w.Code)
		}
	}
	if w := call(bo, "GET", api.Prefix+"browser/sites", "", listSites, ""); !strings.Contains(w.Body.String(), `"sites":[]`) {
		t.Errorf("Bo's list is %s", w.Body)
	}
	if w := call(bo, "POST", api.Prefix+"browser/signin", `{"site":"`+x.ID+`"}`, openSignIn, ""); w.Code != http.StatusNotFound {
		t.Errorf("Bo opening Ada's site gave %d %s", w.Code, w.Body)
	}
	if w := call(g.store, "PATCH", api.Prefix+"browser/sites/"+x.ID, `{"sensitive":true}`, patchSite, x.ID); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"sensitive":true`) {
		t.Errorf("marking it sensitive gave %d %s", w.Code, w.Body)
	}
	g.on = false
	if w := call(g.store, "POST", api.Prefix+"browser/sites", `{"domain":"ferry.example"}`, addSite, ""); w.Code != http.StatusConflict {
		t.Errorf("listing a site with browser use off gave %d", w.Code)
	}
}
