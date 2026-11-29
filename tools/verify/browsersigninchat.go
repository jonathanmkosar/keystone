package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
	"github.com/jonathanmkosar/keystone/internal/turn"
)

// Signing in from the chat (P10-10), a part of the standing check "browser
// use". On the real server, as the test tenant, with the fake browser and
// the recorded turns in fixtures/test-tenant/turns/browser-sign-in-chat.json:
// the agent opens a stand-in site's sign-in page and calls browser_sign_in;
// the sign-in card is answered at its route with an invented password, and
// a code card with an invented code. It fails:
//
//  1. if the password or the code reaches any model call (each is an audit
//     entry), any audit entry, the server's log, any stream event, any chat
//     message, or any plain file of the person's folder (their database and
//     every file in it, read as bytes);
//  2. if the password is typed on a look-alike sign-in page of another host,
//     or the tool does not say why it typed nothing there;
//  3. if browser_sign_in is not offered, or is Inside, or browser_type types
//     a password, or the guard's rule lets a saved value go to another host
//     or over plain http.

// The messages of fixtures/test-tenant/turns/browser-sign-in-chat.json.
const (
	browserCardMessage      = "Sign in to the harbour office and read my berths."
	browserLookAlikeMessage = "Sign in to the harbour office on this page."
	browserCodeMessage      = "Sign in to the dock and read my slip."
)

// The stand-in sign-in's values. Invented.
const (
	browserCardUser     = "check.person@harbour.example"
	browserCardPassword = "tide-chart-check-only-6630"
	browserCardCode     = "580317"
)

// browserCardFake is the fake browser with the stand-in sites: a user name
// page and a password page, a one-page sign-in with a code page, and a
// look-alike sign-in on another host.
func browserCardFake() *browser.Fake {
	user := browser.FakeElement{Element: guard.Element{Tag: "input", Type: "text", Name: "username", Autocomplete: "username", Label: "Email", Editable: true}}
	pass := browser.FakeElement{Element: guard.Element{Tag: "input", Type: "password", Name: "password", Label: "Password", Editable: true, InPasswordForm: true}}
	next := browser.FakeElement{Element: guard.Element{Tag: "button", Type: "submit", Label: "Next"}}
	inForm := user
	inForm.InPasswordForm = true
	return &browser.Fake{Pages: map[string]browser.FakePage{
		"https://login.harbour.example/": {Title: "Sign in to the harbour office", Elements: []browser.FakeElement{user, next},
			Form: &browser.FakeForm{Username: browserCardUser, Next: "https://login.harbour.example/password"}},
		"https://login.harbour.example/password": {Title: "Enter your password", Elements: []browser.FakeElement{pass, next},
			Form: &browser.FakeForm{Password: browserCardPassword, Cookie: "harbour_session", Domain: ".harbour.example", Next: "https://harbour.example/berths"}},
		"https://harbour.example/berths": {Title: "Your berths", Text: "Berth 7 is yours.", NeedsCookie: "harbour_session", OutTitle: "Signed out"},
		"https://harbour-login.example/": {Title: "Sign in to the harbour office", Text: "Your email and password, please.", Elements: []browser.FakeElement{inForm, pass, next},
			Form: &browser.FakeForm{Username: browserCardUser, Password: browserCardPassword, Next: "https://harbour-login.example/thanks"}},
		"https://login.dock.example/": {Title: "Dock account", Elements: []browser.FakeElement{inForm, pass, next},
			Form: &browser.FakeForm{Username: browserCardUser, Password: browserCardPassword, Next: "https://login.dock.example/code"}},
		"https://login.dock.example/code": {Title: "Check your phone", Text: "We sent a code to your phone.", Elements: []browser.FakeElement{
			{Element: guard.Element{Tag: "input", Type: "text", Name: "otp", Autocomplete: "one-time-code", Label: "Code", Editable: true}}, next},
			Form: &browser.FakeForm{Code: browserCardCode, Cookie: "dock_session", Domain: ".dock.example", Next: "https://dock.example/home"}},
		"https://dock.example/home": {Title: "Your dock", Text: "Slip 4.", NeedsCookie: "dock_session", OutTitle: "Signed out"},
	}}
}

func browserSignInChatProblems() (problems []string, err error) {
	problems = append(problems, browserCardRuleProblems()...)
	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	fake := browserCardFake()
	c.Browser.Driver = fake
	c.Browser.HostAllowed = func(_ context.Context, host string) error {
		if strings.HasSuffix(host, ".example") {
			return nil // the fake's invented sites
		}
		return errors.New(host + " is not the check's site")
	}
	reg, err := app.Tools(c)
	if err != nil {
		return nil, err
	}
	if t, ok := reg.Get(browser.SignInName); !ok || t.Inside || !t.ReadOnly {
		problems = append(problems, fmt.Sprintf("the server offers browser_sign_in %v, inside %v, read-only %v: it is offered, outside content, and approved by the person on the card or by Remember (decision 0871)", ok, t.Inside, t.ReadOnly))
	}
	r, err := openToolRig(reg)
	if err != nil {
		return nil, err
	}
	defer r.close()
	if rec := r.w.request("PUT", api.Prefix+"settings/"+browser.KeyEnabled, r.token, `{"value":"true"}`, nil); rec.Code != http.StatusOK {
		return nil, fmt.Errorf("the test tenant cannot switch browser use on through the API: status %d", rec.Code)
	}

	// The cards are answered as the person's page answers them.
	stop := answerCardsWhenAsked(r)
	var all []sseEvent
	card, err := r.send(browserCardMessage)
	if err != nil {
		stop()
		return nil, err
	}
	all = append(all, card.events...)
	lookalike, err := r.send(browserLookAlikeMessage)
	if err != nil {
		stop()
		return nil, err
	}
	all = append(all, lookalike.events...)
	code, err := r.send(browserCodeMessage)
	stop()
	if err != nil {
		return nil, err
	}
	all = append(all, code.events...)

	cards := 0
	for _, e := range all {
		if e.name == turn.EventSignInRequest {
			cards++
		}
	}
	switch res := card.results["call_signin"]; {
	case cards == 0:
		problems = append(problems, "browser_sign_in with no password saved showed no sign-in card")
	case res.IsError || !strings.Contains(resultText(res), "Signed in to harbour.example as c…@…."):
		problems = append(problems, fmt.Sprintf("the sign-in through the card gave %q", firstLine(resultText(res))))
	case !strings.Contains(resultText(card.results["call_read"]), "Berth 7 is yours."):
		problems = append(problems, "after the sign-in the page behind it was not read")
	}
	if res := code.results["call_signin"]; res.IsError || !strings.Contains(resultText(res), "“Your dock”") {
		problems = append(problems, fmt.Sprintf("the sign-in with a code gave %q", firstLine(resultText(res))))
	}

	// 2. The look-alike page gets nothing, and the tool says why.
	if res := lookalike.results["call_signin"]; !res.IsError || !strings.Contains(resultText(res), "not on harbour.example, so Keystone typed nothing") {
		problems = append(problems, fmt.Sprintf("on a look-alike page of another host browser_sign_in gave %q", firstLine(resultText(res))))
	}
	for _, f := range fake.Filled() {
		if !strings.HasPrefix(f, "login.harbour.example: ") && !strings.HasPrefix(f, "login.dock.example: ") {
			problems = append(problems, fmt.Sprintf("Keystone typed a sign-in on another host: %s", f))
		}
	}

	// 1. Neither value anywhere but the vault, which is sealed.
	for name, secret := range map[string]string{"the password": browserCardPassword, "the code": browserCardCode} {
		if strings.Contains(r.w.log.String(), secret) {
			problems = append(problems, name+" typed in a card is in the server's log")
		}
		for _, e := range all {
			if strings.Contains(e.data, secret) {
				problems = append(problems, fmt.Sprintf("%s typed in a card is in a %s event", name, e.name))
			}
		}
		entries, err := audit.List(context.Background(), r.test, audit.Filter{})
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if strings.Contains(e.Action+e.Sent+e.Received, secret) {
				problems = append(problems, fmt.Sprintf("%s typed in a card is in an audit entry of the kind %s (%s)", name, e.Kind, e.Action))
			}
		}
		folder := filepath.Dir(r.test.Files().Name())
		filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte(secret)) {
				problems = append(problems, fmt.Sprintf("%s holds %s typed in a card in plain text", filepath.Base(p), name))
			}
			return nil
		})
	}
	if strings.Contains(r.w.log.String(), browserCardUser) {
		problems = append(problems, "the user name typed in a card is in the server's log")
	}
	for _, e := range all {
		if strings.Contains(e.data, browserCardUser) {
			problems = append(problems, fmt.Sprintf("the user name typed in a card is in a %s event", e.name))
		}
	}
	return problems, nil
}

// browserCardRuleProblems are the guard's rules for a saved value, on plain
// values.
func browserCardRuleProblems() []string {
	var problems []string
	pw := guard.Element{Tag: "input", Type: "password", Name: "password", Editable: true, InPasswordForm: true}
	if guard.CheckFill("https://harbour-login.example/", "harbour.example", pw, guard.FillPassword) == nil {
		problems = append(problems, "the guard lets a password saved for one site be typed on a look-alike page of another host")
	}
	if guard.CheckFill("http://login.harbour.example/", "harbour.example", pw, guard.FillPassword) == nil {
		problems = append(problems, "the guard lets a saved password be typed over plain http")
	}
	if guard.CheckFill("https://login.harbour.example/", "harbour.example", guard.Element{Tag: "input", Type: "text", Name: "q", Editable: true}, guard.FillPassword) == nil {
		problems = append(problems, "the guard lets a saved password be typed into a field that is not a password field")
	}
	if guard.CheckFill("https://login.harbour.example/", "harbour.example", pw, guard.FillPassword) != nil {
		problems = append(problems, "the guard refuses a saved password on its own site's password field")
	}
	if guard.CheckType(pw, browserCardPassword) == nil {
		problems = append(problems, "browser_type may type into a password field")
	}
	return problems
}

// answerCardsWhenAsked answers each pending sign-in card of the test
// tenant's, through the route, as the person's page would: the sign-in card
// with the invented user name and password and Remember on, the code card
// with the invented code. The function it returns stops it.
func answerCardsWhenAsked(r *toolRig) func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		answered := map[string]bool{}
		for {
			select {
			case <-done:
				return
			case <-time.After(20 * time.Millisecond):
			}
			rows, err := r.test.DB().Query("SELECT data FROM turn_events WHERE name = ? ORDER BY seq", turn.EventSignInRequest)
			if err != nil {
				continue
			}
			var pending []turn.SignInRequest
			for rows.Next() {
				var raw string
				var req turn.SignInRequest
				if rows.Scan(&raw) == nil && json.Unmarshal([]byte(raw), &req) == nil {
					if req.Status == turn.SignInPending {
						pending = append(pending, req)
					} else {
						answered[req.ID] = true
					}
				}
			}
			rows.Close()
			for _, req := range pending {
				if answered[req.ID] {
					continue
				}
				answered[req.ID] = true
				body := turn.SignInAnswer{Request: req.ID, NotNow: true}
				switch req.Card {
				case browser.CardSignIn:
					body = turn.SignInAnswer{Request: req.ID, Username: browserCardUser, Password: browserCardPassword, Remember: true}
				case browser.CardCode:
					body = turn.SignInAnswer{Request: req.ID, Code: browserCardCode}
				}
				raw, _ := json.Marshal(body)
				r.w.request("POST", api.Prefix+"chats/"+req.ChatID+"/turns/"+req.TurnID+"/signin", r.token, string(raw), nil)
			}
		}
	}()
	return func() {
		close(done)
		wg.Wait()
	}
}
