package browser

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// Signing in from the chat (P10-10) with the fake driver: stand-in sites
// with a two-page sign-in, a one-page sign-in, a code page, a bot check, a
// look-alike sign-in page on another host and one over plain http. The
// cards are answered by a stand-in for the turn's Asker. Every name,
// address, password and code is invented. chromium_signinchat_test.go
// drives the real browser.

// chatPassword is made fresh on each run, so no password literal sits in
// the public source for a secret scanner to flag.
var chatPassword = inventedPassword()

func inventedPassword() string {
	b := make([]byte, 8)
	rand.Read(b)
	return "invented-" + hex.EncodeToString(b)
}

const (
	chatUser     = "ada@harbour.example"
	chatCode     = "731904"
	harbourLogin = "https://login.harbour.example/"
	harbourPass  = "https://login.harbour.example/password"
	harbourWrong = "https://login.harbour.example/password?wrong=1"
	harbourHome  = "https://harbour.example/berths"
)

func userField() FakeElement {
	return FakeElement{Element: guard.Element{Tag: "input", Type: "text", Name: "username", Autocomplete: "username", Label: "Email", Editable: true}}
}

func passField() FakeElement {
	return FakeElement{Element: guard.Element{Tag: "input", Type: "password", Name: "password", Label: "Password", Editable: true, InPasswordForm: true}}
}

func button(label string, inPassword bool) FakeElement {
	return FakeElement{Element: guard.Element{Tag: "button", Type: "submit", Label: label, InPasswordForm: inPassword}}
}

// chatPages are the stand-in sites.
func chatPages() map[string]FakePage {
	passForm := &FakeForm{Password: chatPassword, Cookie: "harbour_session", Domain: ".harbour.example", Next: harbourHome, Wrong: harbourWrong}
	inForm := func(e FakeElement) FakeElement { e.InPasswordForm = true; return e }
	return map[string]FakePage{
		harbourLogin: {Title: "Sign in to the harbour office", Text: "Your email, please.", Elements: []FakeElement{userField(), button("Next", false)},
			Form: &FakeForm{Username: chatUser, Next: harbourPass, Wrong: harbourLogin + "?unknown=1"}},
		harbourLogin + "?unknown=1": {Title: "Sign in to the harbour office", Text: "We do not know that email.", Elements: []FakeElement{userField(), button("Next", false)},
			Form: &FakeForm{Username: chatUser, Next: harbourPass}},
		harbourPass:  {Title: "Enter your password", Text: "Signing in as " + chatUser, Elements: []FakeElement{passField(), button("Sign in", true)}, Form: passForm},
		harbourWrong: {Title: "Enter your password", Text: "That password is not right.", Elements: []FakeElement{passField(), button("Sign in", true)}, Form: passForm},
		harbourHome: {Title: "Your berths", Text: "Berth 7 is yours.", NeedsCookie: "harbour_session", OutTitle: "Signed out", OutText: "Sign in to see your berths.",
			Elements: []FakeElement{{Element: guard.Element{Tag: "button", Type: "submit", Label: "Add"}, Sends: "https://harbour.example/roster"}}},
		"https://www.harbour.example/": {Title: "The harbour office", Text: "Welcome.", Elements: []FakeElement{
			{Element: guard.Element{Tag: "a", Label: "Sign in", Href: harbourLogin}, Goes: harbourLogin}}},

		"https://login.ferry.example/": {Title: "Ferry account", Elements: []FakeElement{inForm(userField()), passField(), button("Sign in", true)},
			Form: &FakeForm{Username: chatUser, Password: chatPassword, Cookie: "ferry_session", Domain: ".ferry.example", Next: "https://ferry.example/times"}},
		"https://ferry.example/times": {Title: "Your ferry times", Text: "Nine o'clock.", NeedsCookie: "ferry_session", OutTitle: "Signed out"},

		"https://login.dock.example/": {Title: "Dock account", Elements: []FakeElement{inForm(userField()), passField(), button("Sign in", true)},
			Form: &FakeForm{Username: chatUser, Password: chatPassword, Next: "https://login.dock.example/code"}},
		"https://login.dock.example/code": {Title: "Check your phone", Text: "We sent a code to your phone.", Elements: []FakeElement{
			{Element: guard.Element{Tag: "input", Type: "text", Name: "otp", Autocomplete: "one-time-code", InputMode: "numeric", Label: "Code", Editable: true}}, button("Verify", false)},
			Form: &FakeForm{Code: chatCode, Cookie: "dock_session", Domain: ".dock.example", Next: "https://dock.example/home", Wrong: "https://login.dock.example/code?wrong=1"}},
		"https://dock.example/home": {Title: "Your dock", Text: "Slip 4.", NeedsCookie: "dock_session", OutTitle: "Signed out"},

		"https://login.quay.example/": {Title: "Quick check", Text: "Before you go on, confirm you are not a robot."},

		"https://harbour-login.example/": {Title: "Sign in to the harbour office", Text: "Your email and password, please.", Elements: []FakeElement{inForm(userField()), passField(), button("Sign in", true)},
			Form: &FakeForm{Username: chatUser, Password: chatPassword, Next: "https://harbour-login.example/thanks"}},
		"http://login.pier.example/": {Title: "Pier account", Elements: []FakeElement{inForm(userField()), passField(), button("Sign in", true)},
			Form: &FakeForm{Username: chatUser, Password: chatPassword, Next: "http://pier.example/"}},
	}
}

// cards stands in for the turn's Asker: it answers each card with answer,
// and saves the password as the card's route does when Remember is on.
type cards struct {
	t      *testing.T
	s      *tenant.Store
	can    bool
	mu     sync.Mutex
	asked  []Ask
	answer func(Ask) Answer
}

func (c *cards) CanAsk() bool { return c.can }

func (c *cards) Ask(ctx context.Context, a Ask, wait time.Duration) (Answer, error) {
	c.mu.Lock()
	c.asked = append(c.asked, a)
	c.mu.Unlock()
	if c.answer == nil {
		return Answer{TimedOut: true}, nil
	}
	ans := c.answer(a)
	if a.Card == CardSignIn && ans.Remember {
		if _, err := SavePassword(reqCtx(), c.s, a.Site, ans.Username, ans.Password); err != nil {
			c.t.Errorf("the card's password could not be saved: %v", err)
		}
	}
	return ans, nil
}

func (c *cards) cards() []Ask {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Ask(nil), c.asked...)
}

// signInWith runs browser_sign_in in the rig's chat with an Asker.
func (g *rig) signInWith(a Asker, site string) (string, error) {
	g.t.Helper()
	tool, ok := g.reg.Get(SignInName)
	if !ok {
		g.t.Fatal("no browser_sign_in")
	}
	ctx := reqCtx()
	if a != nil {
		ctx = WithAsker(ctx, a)
	}
	return tool.Run(ctx, tools.Input{Store: g.store, Args: json.RawMessage(`{"site":"` + site + `"}`), ChatID: g.chat, CallID: "call_signin"})
}

func chatRig(t *testing.T) *rig {
	t.Helper()
	g := newRig(t, nil)
	g.fake.Pages = chatPages()
	return g
}

func rightCard(remember bool) func(Ask) Answer {
	return func(a Ask) Answer {
		switch a.Card {
		case CardSignIn:
			return Answer{Username: chatUser, Password: chatPassword, Remember: remember}
		case CardCode:
			return Answer{Code: chatCode}
		}
		return Answer{NotNow: true}
	}
}

// heldNowhere fails when a secret is in a result, the audit log, or any
// plain file of the person's folder.
func heldNowhere(t *testing.T, g *rig, secret string, texts ...string) {
	t.Helper()
	for _, s := range texts {
		if strings.Contains(s, secret) {
			t.Errorf("a result or an error holds a secret: %q", s)
		}
	}
	entries, err := audit.List(context.Background(), g.store, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Action+e.Sent+e.Received, secret) {
			t.Errorf("the audit entry %q holds a secret", e.Action)
		}
	}
	if found := folderHolds(t, g.store, []byte(secret)); len(found) > 0 {
		t.Errorf("a secret is in plain text in %v", found)
	}
}

func TestTheCardSavesThePasswordAndKeystoneSignsInThroughBothPages(t *testing.T) {
	g := chatRig(t)
	if _, err := g.direct(OpenName, `{"url":"`+harbourLogin+`"}`); err != nil {
		t.Fatal(err)
	}
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(true)}
	out, err := g.signInWith(c, "harbour.example")
	if err != nil {
		t.Fatalf("the sign-in gave %v", err)
	}
	if !strings.HasPrefix(out, tools.OutsideMark+" Signed in to harbour.example as a…@….") || !strings.Contains(out, "“Your berths”") {
		t.Errorf("the result says %q", out)
	}
	if asked := c.cards(); len(asked) != 1 || asked[0].Card != CardSignIn || asked[0].Site != "harbour.example" || asked[0].SiteID == "" || asked[0].Refused {
		t.Errorf("the cards asked are %+v", asked)
	}
	want := []string{"login.harbour.example: sign-in field", "login.harbour.example: password field"}
	if got := g.fake.Filled(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Keystone filled %v", got)
	}
	// The page behind the sign-in is read, signed in.
	read, err := g.direct(ReadName, `{}`)
	if err != nil || !strings.Contains(read, "Berth 7 is yours.") || !strings.Contains(read, "Signed in to harbour.example as you.") {
		t.Errorf("the page behind the sign-in reads %q, %v", read, err)
	}
	// Saved in the vault, the site listed and signed in.
	if u, pw, ok, err := savedPassword(g.store, "harbour.example"); !ok || err != nil || u != chatUser || pw != chatPassword {
		t.Errorf("the vault holds %q, %v, %v", u, ok, err)
	}
	sites, _ := Sites(context.Background(), g.store)
	if len(sites) != 1 || sites[0].Domain != "harbour.example" || !sites[0].Password || sites[0].SignIn != SignInSelf || sites[0].SignedIn == "" {
		t.Errorf("the sites are %+v", sites)
	}
	if kept, err := keptCookies(g.store, sites[0]); err != nil || len(kept) != 1 || kept[0].Name != "harbour_session" {
		t.Errorf("the kept cookies are %v, %v", kept, err)
	}
	heldNowhere(t, g, chatPassword, out, read)
	entries, _ := audit.List(context.Background(), g.store, audit.Filter{})
	saved := 0
	for _, e := range entries {
		if e.Action == ActionPasswordSaved {
			saved++
			if e.Received != `{"site":"harbour.example"}` {
				t.Errorf("the saved entry holds %q", e.Received)
			}
		}
	}
	if saved != 1 {
		t.Errorf("%d audit entries say a password was saved", saved)
	}
	// The agent's own typing still refuses the password field.
	g.direct(OpenName, `{"url":"`+harbourPass+`"}`)
	g.direct(ReadName, `{}`)
	SiteForCall(context.Background(), g.reg, g.store, g.chat, "call_"+TypeName, TypeName)
	if _, err := g.direct(TypeName, `{"element":1,"label":"Password","text":"harbour"}`); err == nil || !strings.Contains(err.Error(), "password field") {
		t.Errorf("browser_type into the password field gave %v", err)
	}
}

func TestASecondSignInUsesTheSavedPasswordWithNoCard(t *testing.T) {
	g := chatRig(t)
	if _, err := SavePassword(reqCtx(), g.store, "harbour.example", chatUser, chatPassword); err != nil {
		t.Fatal(err)
	}
	g.direct(OpenName, `{"url":"`+harbourLogin+`"}`)
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(true)}
	out, err := g.signInWith(c, "harbour.example")
	if err != nil || !strings.Contains(out, "Signed in to harbour.example as a…@…") || !strings.Contains(out, "the person saved") {
		t.Fatalf("the sign-in gave %q, %v", out, err)
	}
	if asked := c.cards(); len(asked) != 0 {
		t.Errorf("a saved password still asked %+v", asked)
	}
	// From a page with a sign-in link and no form, the link is followed.
	g2 := chatRig(t)
	SavePassword(reqCtx(), g2.store, "harbour.example", chatUser, chatPassword)
	g2.direct(OpenName, `{"url":"https://www.harbour.example/"}`)
	if out, err := g2.signInWith(nil, "harbour.example"); err != nil || !strings.Contains(out, "“Your berths”") {
		t.Errorf("from the front page the sign-in gave %q, %v", out, err)
	}
}

func TestAOnePageSignInNotRememberedIsNotSaved(t *testing.T) {
	g := chatRig(t)
	g.direct(OpenName, `{"url":"https://login.ferry.example/"}`)
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(false)}
	out, err := g.signInWith(c, "ferry.example")
	if err != nil || !strings.Contains(out, "“Your ferry times”") || !strings.Contains(out, "(not saved)") {
		t.Fatalf("the one-page sign-in gave %q, %v", out, err)
	}
	if _, _, ok, _ := savedPassword(g.store, "ferry.example"); ok {
		t.Error("a password not remembered was saved")
	}
	if got := g.fake.Filled(); len(got) != 2 {
		t.Errorf("Keystone filled %v", got)
	}
	heldNowhere(t, g, chatPassword, out)
}

func TestTheCodePageShowsTheCodeCardAndTheCodeIsKeptNowhere(t *testing.T) {
	g := chatRig(t)
	g.direct(OpenName, `{"url":"https://login.dock.example/"}`)
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(true)}
	out, err := g.signInWith(c, "dock.example")
	if err != nil || !strings.Contains(out, "“Your dock”") {
		t.Fatalf("the sign-in with a code gave %q, %v", out, err)
	}
	asked := c.cards()
	if len(asked) != 2 || asked[0].Card != CardSignIn || asked[1].Card != CardCode {
		t.Errorf("the cards asked are %+v", asked)
	}
	if got := g.fake.Filled(); len(got) != 3 || got[2] != "login.dock.example: one-time code field" {
		t.Errorf("Keystone filled %v", got)
	}
	heldNowhere(t, g, chatCode, out)
	heldNowhere(t, g, chatPassword, out)
	// With no page to ask, a code ends the sign-in at once.
	g2 := chatRig(t)
	SavePassword(reqCtx(), g2.store, "dock.example", chatUser, chatPassword)
	g2.direct(OpenName, `{"url":"https://login.dock.example/"}`)
	if _, err := g2.signInWith(&cards{t: t, s: g2.store}, "dock.example"); err == nil || err.Error() != "Signing in to dock.example needs you: open a chat and ask again." {
		t.Errorf("a code with no page gave %v", err)
	}
}

func TestABotCheckShowsTheCardThatOpensTheSignInView(t *testing.T) {
	g := chatRig(t)
	SavePassword(reqCtx(), g.store, "quay.example", chatUser, chatPassword)
	g.direct(OpenName, `{"url":"https://login.quay.example/"}`)
	c := &cards{t: t, s: g.store, can: true, answer: func(Ask) Answer { return Answer{NotNow: true} }}
	_, err := g.signInWith(c, "quay.example")
	if err == nil || err.Error() != notNowText {
		t.Errorf("Not now on the check gave %v", err)
	}
	asked := c.cards()
	if len(asked) != 1 || asked[0].Card != CardCheck || asked[0].SiteID == "" {
		t.Fatalf("the cards asked are %+v", asked)
	}
	if got := g.fake.Filled(); len(got) != 0 {
		t.Errorf("Keystone touched the check: %v", got)
	}
	if sent := g.fake.Sent(); len(sent) != 0 {
		t.Errorf("the check page was sent %v", sent)
	}
	// The sign-in view the card opens starts at the check.
	x, _ := siteByID(context.Background(), g.store, asked[0].SiteID)
	if at := g.pool.viewAddress(g.store.TenantID(), x); at != "https://login.quay.example/" {
		t.Errorf("the view would open at %q", at)
	}
	if at := g.pool.viewAddress(g.store.TenantID(), x); at != "https://quay.example/" {
		t.Errorf("a second view would open at %q, not the front page", at)
	}
}

func TestARefusedPasswordBringsTheCardBackWithTheUserName(t *testing.T) {
	g := chatRig(t)
	g.direct(OpenName, `{"url":"`+harbourLogin+`"}`)
	n := 0
	c := &cards{t: t, s: g.store, can: true}
	c.answer = func(a Ask) Answer {
		n++
		if n == 1 {
			return Answer{Username: chatUser, Password: "not-the-password", Remember: true}
		}
		return Answer{Username: chatUser, Password: chatPassword, Remember: true}
	}
	out, err := g.signInWith(c, "harbour.example")
	if err != nil || !strings.Contains(out, "“Your berths”") {
		t.Fatalf("the second try gave %q, %v", out, err)
	}
	asked := c.cards()
	if len(asked) != 2 || !asked[1].Refused || asked[1].Username != chatUser || asked[1].Card != CardSignIn {
		t.Errorf("the cards asked are %+v", asked)
	}
	if _, pw, _, _ := savedPassword(g.store, "harbour.example"); pw != chatPassword {
		t.Error("the right password did not replace the refused one")
	}
}

func TestALookAlikePageOnAnotherHostGetsNothing(t *testing.T) {
	g := chatRig(t)
	SavePassword(reqCtx(), g.store, "harbour.example", chatUser, chatPassword)
	g.direct(OpenName, `{"url":"https://harbour-login.example/"}`)
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(true)}
	_, err := g.signInWith(c, "harbour.example")
	if err == nil || !strings.Contains(err.Error(), "The page is on harbour-login.example, not on harbour.example, so Keystone typed nothing") {
		t.Errorf("the look-alike gave %v", err)
	}
	// Named as its own site, it has no password saved, and the card is not
	// the agent's to fill: the person would be asked, for that site.
	if got := g.fake.Filled(); len(got) != 0 {
		t.Errorf("the look-alike was given %v", got)
	}
	if len(c.cards()) != 0 {
		t.Errorf("the look-alike asked %+v", c.cards())
	}
	if sent := g.fake.Sent(); len(sent) != 0 {
		t.Errorf("the look-alike was sent %v", sent)
	}
	// Plain http gets nothing either.
	g.direct(OpenName, `{"url":"http://login.pier.example/"}`)
	SavePassword(reqCtx(), g.store, "pier.example", chatUser, chatPassword)
	if _, err := g.signInWith(c, "pier.example"); err == nil || !strings.Contains(err.Error(), "not over https") {
		t.Errorf("plain http gave %v", err)
	}
	if got := g.fake.Filled(); len(got) != 0 {
		t.Errorf("plain http was given %v", got)
	}
}

func TestNotNowEndsTheSignInWithNothingSaved(t *testing.T) {
	g := chatRig(t)
	g.direct(OpenName, `{"url":"`+harbourLogin+`"}`)
	c := &cards{t: t, s: g.store, can: true, answer: func(Ask) Answer { return Answer{NotNow: true} }}
	if _, err := g.signInWith(c, "harbour.example"); err == nil || err.Error() != notNowText {
		t.Errorf("Not now gave %v", err)
	}
	if _, _, ok, _ := savedPassword(g.store, "harbour.example"); ok || len(g.fake.Filled()) != 0 {
		t.Error("Not now saved or typed something")
	}
	// Nobody answering ends it too.
	c.answer = nil
	if _, err := g.signInWith(c, "harbour.example"); err == nil || !strings.Contains(err.Error(), "nobody answered the sign-in card") {
		t.Errorf("no answer gave %v", err)
	}
}

func TestAskFirstMakesTheToolAsk(t *testing.T) {
	g := chatRig(t)
	in := json.RawMessage(`{"site":"harbour.example"}`)
	if _, asks := SignInAsks(context.Background(), g.store, SignInName, in); asks {
		t.Error("a site not listed asks first")
	}
	x, _ := SavePassword(reqCtx(), g.store, "harbour.example", chatUser, chatPassword)
	if _, asks := SignInAsks(context.Background(), g.store, SignInName, in); asks {
		t.Error("Sign in by itself asks first")
	}
	if _, err := SetSignIn(context.Background(), g.store, x.ID, SignInAsk); err != nil {
		t.Fatal(err)
	}
	if site, asks := SignInAsks(context.Background(), g.store, SignInName, json.RawMessage(`{"site":"login.harbour.example"}`)); !asks || site != "harbour.example" {
		t.Errorf("Ask first gave %q, %v", site, asks)
	}
	if _, asks := SignInAsks(context.Background(), g.store, ClickName, in); asks {
		t.Error("another tool is made to ask")
	}
	RemovePassword(reqCtx(), g.store, x.ID)
	if _, asks := SignInAsks(context.Background(), g.store, SignInName, in); asks {
		t.Error("with no password saved, the card is the answer, and the tool does not ask first")
	}
	if _, err := SetSignIn(context.Background(), g.store, x.ID, "sometimes"); err == nil {
		t.Error("a policy that is neither was taken")
	}
	tool, _ := g.reg.Get(SignInName)
	if !tool.ReadOnly || tool.Inside {
		t.Errorf("browser_sign_in is read-only %v and inside %v", tool.ReadOnly, tool.Inside)
	}
}

func TestAnUnattendedRunSignsInByItselfOrEndsWithoutWaiting(t *testing.T) {
	g := chatRig(t)
	from, _ := chat.Create(g.store)
	if _, err := g.store.DB().Exec(`INSERT INTO jobs (id, chat_id, work_chat_id, title, task, started_by, status, request_id, started_request, actor, budget_micros, max_rounds, created_at)
		VALUES ('job-1', ?, ?, 'Morning berths', 'Read my berths.', 'person', 'running', 'req-job-1', 'req-start', 'schedule', 1000000, 3, '2026-11-28T08:00:00Z')`, from.ID, g.chat); err != nil {
		t.Fatal(err)
	}
	g.direct(OpenName, `{"url":"`+harbourLogin+`"}`)
	started := time.Now()
	if _, err := g.signInWith(&cards{t: t, s: g.store}, "harbour.example"); err == nil || err.Error() != "Signing in to harbour.example needs you: open a chat and ask again." {
		t.Errorf("with no password and no page the run gave %v", err)
	}
	if time.Since(started) > 3*time.Second {
		t.Errorf("the run waited %s", time.Since(started))
	}
	SavePassword(reqCtx(), g.store, "harbour.example", chatUser, chatPassword)
	if out, err := g.signInWith(nil, "harbour.example"); err != nil || !strings.Contains(out, "“Your berths”") {
		t.Errorf("with a saved password the run gave %q, %v", out, err)
	}
}

func TestForgetRemovesThePasswordAndAnotherPersonNeverGetsIt(t *testing.T) {
	g := chatRig(t)
	g.direct(OpenName, `{"url":"`+harbourLogin+`"}`)
	if _, err := g.signInWith(&cards{t: t, s: g.store, can: true, answer: rightCard(true)}, "harbour.example"); err != nil {
		t.Fatal(err)
	}
	// Another person lists the same site: no password, no cookie of Ada's.
	other, err := g.in.Create("Bo Harbour")
	if err != nil {
		t.Fatal(err)
	}
	bo, err := g.in.Store(other.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer bo.Close()
	theirs, _ := AddSite(context.Background(), bo, "harbour.example")
	if theirs.Password {
		t.Error("Bo's listed site says a password is saved")
	}
	if _, _, ok, _ := savedPassword(bo, "harbour.example"); ok {
		t.Error("Bo's vault holds Ada's password")
	}
	ch, _ := chat.Create(bo)
	tool, _ := g.reg.Get(SignInName)
	open, _ := g.reg.Get(OpenName)
	if out, err := open.Run(context.Background(), tools.Input{Store: bo, Args: json.RawMessage(`{"url":"` + harbourHome + `"}`), ChatID: ch.ID, CallID: "bo-open"}); err != nil || !strings.Contains(out, "“Signed out”") {
		t.Errorf("Bo's page gave %q, %v", out, err)
	}
	open.Run(context.Background(), tools.Input{Store: bo, Args: json.RawMessage(`{"url":"` + harbourLogin + `"}`), ChatID: ch.ID, CallID: "bo-login"})
	if _, err := tool.Run(reqCtx(), tools.Input{Store: bo, Args: json.RawMessage(`{"site":"harbour.example"}`), ChatID: ch.ID, CallID: "bo-signin"}); err == nil || !strings.Contains(err.Error(), "needs you") {
		t.Errorf("Bo's sign-in gave %v", err)
	}
	// Forget: the password and the cookies go.
	sites, _ := Sites(context.Background(), g.store)
	if err := g.pool.closePerson(g.store.TenantID(), func() error { _, err := ForgetSite(reqCtx(), g.store, sites[0].ID); return err }); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := savedPassword(g.store, "harbour.example"); ok {
		t.Error("Forget left the password")
	}
	if names, _ := g.store.Secrets().Names(); len(names) != 0 {
		t.Errorf("the vault still holds %v", names)
	}
	if _, err := g.store.FilesFolder().ReadFile(keptName(sites[0].ID)); err == nil {
		t.Error("Forget left the cookies")
	}
	entries, _ := audit.List(context.Background(), g.store, audit.Filter{})
	removed := false
	for _, e := range entries {
		removed = removed || e.Action == ActionPasswordRemoved
	}
	if !removed {
		t.Error("Forget wrote no entry for the password")
	}
}

func TestASavedSignInIsCheckedAndCut(t *testing.T) {
	g := chatRig(t)
	for _, c := range []struct{ user, password string }{{"", "x"}, {"ada", ""}, {"a\x01da", "x"}, {"ada", "a\x00b"}, {strings.Repeat("a", 321), "x"}, {"ada", strings.Repeat("p", 1025)}} {
		if _, err := SavePassword(reqCtx(), g.store, "harbour.example", c.user, c.password); err == nil {
			t.Errorf("%q was saved", c.user)
		} else if c.password != "" && strings.Contains(err.Error(), c.password) {
			t.Errorf("the refusal quotes the password: %v", err)
		}
	}
	if _, err := SavePassword(reqCtx(), g.store, "co.uk", chatUser, chatPassword); err == nil {
		t.Error("a country's ending was taken as a site")
	}
	for in, want := range map[string]string{"ada@harbour.example": "a…@…", "ada": "a…", "": "…", "Éva": "É…"} {
		if got := cutName(in); got != want {
			t.Errorf("cutName(%q) is %q", in, got)
		}
	}
	if n := passwordName(strings.Repeat("a", 60) + "." + strings.Repeat("b", 60) + ".example"); len(n) > 100 || !strings.HasPrefix(n, "site.") {
		t.Errorf("a long site's entry is %q", n)
	}
	if !errors.Is(func() error {
		_, err := RemovePassword(reqCtx(), g.store, "0123456789abcdef0123456789abcdef")
		return err
	}(), ErrNoSite) {
		t.Error("removing the password of no site did not say so")
	}
}
