package browser

import (
	"strings"
	"testing"

	"keystone/internal/tools/browser/guard"
	"keystone/settings"
)

// Every site here is invented.

// P10-25: on a page that asks for a sign-in, on a site the person never
// listed, the agent is told how a sign-in is made, and is never told that
// the browser does not sign in or to send the person to Settings.
func TestASignInPageSaysHowTheAgentSignsIn(t *testing.T) {
	g := chatRig(t)
	if _, err := g.direct(OpenName, `{"url":"https://login.ferry.example/"}`); err != nil {
		t.Fatal(err)
	}
	how := `call browser_sign_in with {"site":"ferry.example"}`
	read, err := g.direct(ReadName, `{}`)
	if err != nil || !strings.Contains(read, "asks for a sign-in on ferry.example") || !strings.Contains(read, how) || strings.Contains(read, "in Settings") {
		t.Errorf("the sign-in page reads %q, %v", read, err)
	}
	_, err = g.direct(TypeName, `{"element":2,"label":"Password","text":"not-a-real-password"}`)
	if err == nil || !strings.Contains(err.Error(), "password field") || !strings.Contains(err.Error(), how) {
		t.Errorf("typing a password gave %v", err)
	}
	_, err = g.direct(ClickName, `{"element":3,"label":"Sign in"}`)
	if err == nil || !strings.Contains(err.Error(), how) {
		t.Errorf("pressing the sign-in button gave %v", err)
	}
	if typed := g.fake.Typed(); len(typed) != 0 {
		t.Errorf("the browser typed %v", typed)
	}
	// A page with nothing of a sign-in says nothing of one.
	if _, err := g.direct(OpenName, `{"url":"https://www.harbour.example/"}`); err != nil {
		t.Fatal(err)
	}
	if read, _ := g.direct(ReadName, `{}`); strings.Contains(read, "browser_sign_in") {
		t.Errorf("a page with no sign-in reads %q", read)
	}
}

// The sign-in pages of the big sign-in services open as shipped, so that
// Continue with Google can go through. The payment sites stay closed.
func TestTheSignInServicesOpenAsShippedAndThePaymentSitesDoNot(t *testing.T) {
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	o, err := ReadOptions(func(key string) (string, bool) { s, ok := settings.Lookup(reg, key); return s.Default, ok })
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"accounts.google.com", "login.microsoftonline.com", "appleid.apple.com"} {
		if guard.Blocked(host, o.Blocked) {
			t.Errorf("%s is closed as shipped", host)
		}
	}
	for _, host := range []string{"paypal.com", "www.paypal.com", "checkout.stripe.com"} {
		if !guard.Blocked(host, o.Blocked) {
			t.Errorf("%s is open as shipped", host)
		}
	}
}

// A site that signs in through a service sends the browser to the
// service's page. Signing in there ends on the first site's page again:
// that is a sign-in done, not a page Keystone refuses, and the service is
// listed with its sign-in kept. Nothing is typed on the page it led to.
func TestASignInThatLeadsBackToAnotherSiteIsDone(t *testing.T) {
	g := chatRig(t)
	const service = "https://accounts.lighthouse.example/o/auth?client_id=tide"
	g.fake.Pages[service] = FakePage{Title: "Sign in with Lighthouse", Text: "to continue to Tide", Elements: []FakeElement{
		{Element: guard.Element{Tag: "input", Type: "text", Name: "username", Autocomplete: "username", Label: "Email", Editable: true, InPasswordForm: true}}, passField(), button("Next", true)},
		Form: &FakeForm{Username: chatUser, Password: chatPassword, Cookie: "lighthouse_session", Domain: ".lighthouse.example", Next: "https://tide.example/back"}}
	g.fake.Pages["https://tide.example/back"] = FakePage{Title: "Tide", Text: "Welcome back.", Elements: []FakeElement{userField()}}
	// Another site is listed already, so the browser is not started again
	// and the sign-in is made on the page the first site sent it to.
	if _, err := AddSite(reqCtx(), g.store, "harbour.example"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.direct(OpenName, `{"url":"`+service+`"}`); err != nil {
		t.Fatal(err)
	}
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(true)}
	out, err := g.signInWith(c, "lighthouse.example")
	if err != nil || !strings.Contains(out, "Signed in to lighthouse.example") || !strings.Contains(out, "open that site's sign-in page again") {
		t.Fatalf("the sign-in gave %q, %v", out, err)
	}
	if !listed(reqCtx(), g.store, "lighthouse.example") {
		t.Error("the service was not listed")
	}
	for _, f := range g.fake.Filled() {
		if strings.Contains(f, "tide.example") {
			t.Errorf("something was typed on the page the sign-in led to: %s", f)
		}
	}
	// Before anything was sent, a page on another site is still refused.
	g2 := chatRig(t)
	g2.direct(OpenName, `{"url":"https://harbour-login.example/"}`)
	if _, err := g2.signInWith(&cards{t: t, s: g2.store, can: true, answer: rightCard(true)}, "harbour.example"); err == nil || !strings.Contains(err.Error(), "so Keystone typed nothing") {
		t.Errorf("a look-alike before any sign-in gave %v", err)
	}
}
