package turn

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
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
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// Signing in from the chat in a turn (P10-10), with the fake provider and
// the fake browser: the agent calls browser_sign_in, the sign-in card is a
// signin_request event, the stand-in page answers it at the route, and
// Keystone signs in through a user name page and a password page. Every
// name, address, password and code is invented.

// cardPassword is made fresh on each run, so no password literal sits in
// the public source for a secret scanner to flag.
var cardPassword = func() string {
	b := make([]byte, 8)
	rand.Read(b)
	return "invented-" + hex.EncodeToString(b)
}()

const (
	cardUser     = "ada@harbour.example"
	cardCode     = "731904"
	signInAsk    = "Sign in to the harbour office and read my berths."
	signInDock   = "Sign in to the dock and read my slip."
)

const signInChatScripts = `{"test_data":true,"scripts":[
	{"name":"the harbour","when":{"user_text":"Sign in to the harbour office and read my berths."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_open","name":"browser_open","input":{"url":"https://login.harbour.example/"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_signin","name":"browser_sign_in","input":{"site":"harbour.example"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_read","name":"browser_read","input":{}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Berth 7 is yours."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"the dock","when":{"user_text":"Sign in to the dock and read my slip."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_open","name":"browser_open","input":{"url":"https://login.dock.example/"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_signin","name":"browser_sign_in","input":{"site":"dock.example"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Slip 4."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

func cardFake() *browser.Fake {
	user := browser.FakeElement{Element: guard.Element{Tag: "input", Type: "text", Name: "username", Autocomplete: "username", Label: "Email", Editable: true}}
	pass := browser.FakeElement{Element: guard.Element{Tag: "input", Type: "password", Name: "password", Label: "Password", Editable: true, InPasswordForm: true}}
	go_ := browser.FakeElement{Element: guard.Element{Tag: "button", Type: "submit", Label: "Next"}}
	inForm := user
	inForm.InPasswordForm = true
	return &browser.Fake{Pages: map[string]browser.FakePage{
		"https://login.harbour.example/": {Title: "Sign in to the harbour office", Elements: []browser.FakeElement{user, go_},
			Form: &browser.FakeForm{Username: cardUser, Next: "https://login.harbour.example/password"}},
		"https://login.harbour.example/password": {Title: "Enter your password", Elements: []browser.FakeElement{pass, go_},
			Form: &browser.FakeForm{Password: cardPassword, Cookie: "harbour_session", Domain: ".harbour.example", Next: "https://harbour.example/berths"}},
		"https://harbour.example/berths": {Title: "Your berths", Text: "Berth 7 is yours.", NeedsCookie: "harbour_session", OutTitle: "Signed out"},
		"https://login.dock.example/": {Title: "Dock account", Elements: []browser.FakeElement{inForm, pass, go_},
			Form: &browser.FakeForm{Username: cardUser, Password: cardPassword, Next: "https://login.dock.example/code"}},
		"https://login.dock.example/code": {Title: "Check your phone", Text: "We sent a code to your phone.", Elements: []browser.FakeElement{
			{Element: guard.Element{Tag: "input", Type: "text", Name: "otp", Autocomplete: "one-time-code", Label: "Code", Editable: true}}, go_},
			Form: &browser.FakeForm{Code: cardCode, Cookie: "dock_session", Domain: ".dock.example", Next: "https://dock.example/home"}},
		"https://dock.example/home": {Title: "Your dock", Text: "Slip 4.", NeedsCookie: "dock_session", OutTitle: "Signed out"},
	}}
}

// serveSignIn starts a server whose test tenant's model signs in with the
// browser, with the sign-in card's routes beside the chat and approval
// routes.
func (g *rig) serveSignIn(fake *browser.Fake) *served {
	g.t.Helper()
	sv := g.serveTools(scripted(g.t, signInChatScripts), browserRegistry(g.t, fake), nil)
	routes := append(append(Routes(sv.runner), ApprovalRoutes(sv.runner)...), SignInRoutes(sv.runner)...)
	h, err := api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, routes)
	if err != nil {
		g.t.Fatal(err)
	}
	sv.server.Close()
	sv.server = httptest.NewServer(h)
	g.switchBrowser("true")
	return sv
}

// sendSigningIn sends a message and reads its stream as the person's page
// does: each pending card is answered by answer (nil leaves it), and each
// approval with decision.
func (sv *served) sendSigningIn(tenantID, chatID, text, decision string, answer func(SignInRequest) *SignInAnswer) (events []event, turnID string, cards []SignInRequest) {
	sv.g.t.Helper()
	body, _ := json.Marshal(SendBody{Text: text})
	resp := sv.request(tenantID, "POST", "chats/"+chatID+"/turns", string(body), nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		sv.g.t.Fatalf("sending a message answered %d: %s", resp.StatusCode, raw)
	}
	turnID = resp.Header.Get("X-Turn-Id")
	events = readEvents(sv.g.t, resp.Body, func(e event) {
		switch e.name {
		case EventApproval:
			var a Approval
			e.into(sv.g.t, &a)
			if a.Status == ApprovalPending && decision != "" {
				sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/approvals/"+a.ID+"/"+decision, "", http.StatusOK, nil)
			}
		case EventSignInRequest:
			var r SignInRequest
			e.into(sv.g.t, &r)
			cards = append(cards, r)
			if r.Status != SignInPending || answer == nil {
				return
			}
			if a := answer(r); a != nil {
				a.Request = r.ID
				raw, _ := json.Marshal(a)
				sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/signin", string(raw), http.StatusOK, nil)
			}
		}
	})
	return events, turnID, cards
}

func rightAnswer(r SignInRequest) *SignInAnswer {
	switch r.Card {
	case "sign_in":
		return &SignInAnswer{Username: cardUser, Password: cardPassword, Remember: true}
	case "code":
		return &SignInAnswer{Code: cardCode}
	}
	return &SignInAnswer{NotNow: true}
}

// holdsNothing fails when a secret is in a stream event, a chat message, an
// audit entry (every model call is one) or a plain file of the person's
// folder.
func (g *rig) holdsNothing(chatID string, events []event, secrets ...string) {
	g.t.Helper()
	for _, secret := range secrets {
		for _, e := range events {
			if strings.Contains(e.data, secret) {
				g.t.Errorf("the %s event holds a secret", e.name)
			}
		}
		g.with(g.test.ID, func(s *tenant.Store) {
			msgs, err := chat.Path(s, chatID)
			if err != nil {
				g.t.Fatal(err)
			}
			for _, m := range msgs {
				raw, _ := json.Marshal(m)
				if strings.Contains(string(raw), secret) {
					g.t.Errorf("a %s message of the chat holds a secret", m.Role)
				}
			}
			entries, err := audit.List(context.Background(), s, audit.Filter{})
			if err != nil {
				g.t.Fatal(err)
			}
			for _, e := range entries {
				if strings.Contains(e.Action+e.Sent+e.Received, secret) {
					g.t.Errorf("an audit entry of the kind %s holds a secret: %s", e.Kind, e.Action)
				}
			}
			dir := filepath.Dir(s.Files().Name())
			filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				if b, err := os.ReadFile(p); err == nil && strings.Contains(string(b), secret) {
					g.t.Errorf("%s holds a secret in plain text", filepath.Base(p))
				}
				return nil
			})
		})
	}
}

func TestTheSignInCardInTheChatSavesThePasswordAndSignsIn(t *testing.T) {
	g := newRig(t)
	fake := cardFake()
	sv := g.serveSignIn(fake)

	// The first chat: the card, answered with Remember on.
	id := sv.newChat(g.test.ID)
	events, turnID, cards := sv.sendSigningIn(g.test.ID, id, signInAsk, "", rightAnswer)
	if len(cards) != 2 || cards[0].Card != "sign_in" || cards[0].Site != "harbour.example" || cards[0].SiteID == "" || cards[0].Status != SignInPending || cards[1].Status != SignInAnswered {
		t.Fatalf("the cards were %+v", cards)
	}
	got := results(t, events)
	if r := got["call_signin"]; r.IsError || !strings.Contains(said(r), "Signed in to harbour.example as a…@….") {
		t.Errorf("the sign-in gave %q", said(r))
	}
	if r := got["call_read"]; r.IsError || !strings.Contains(said(r), "Berth 7 is yours.") {
		t.Errorf("the page behind the sign-in reads %q", said(r))
	}
	g.holdsNothing(id, events, cardPassword)
	// The card's route wrote one entry, with the site alone; the user name is
	// in no event either.
	for _, e := range events {
		if strings.Contains(e.data, cardUser) {
			t.Errorf("the %s event holds the user name", e.name)
		}
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		entries, _ := audit.List(context.Background(), s, audit.Filter{})
		n := 0
		for _, e := range entries {
			if e.Action == browser.ActionPasswordSaved {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%d entries say a password was saved", n)
		}
		sites, _ := browser.Sites(context.Background(), s)
		if len(sites) != 1 || !sites[0].Password || sites[0].SignedIn == "" {
			t.Errorf("the sites are %+v", sites)
		}
	})
	// The card no longer waits: a late answer is refused, and another person
	// cannot answer this person's card (fixed rule 1).
	late := `{"request":"` + cards[0].ID + `","username":"x","password":"y"}`
	sv.call(g.test.ID, "POST", "chats/"+id+"/turns/"+turnID+"/signin", late, http.StatusConflict, nil)
	sv.call(g.ordinary.ID, "POST", "chats/"+id+"/turns/"+turnID+"/signin", late, http.StatusNotFound, nil)

	// A second chat signs in by itself, with no card.
	id2 := sv.newChat(g.test.ID)
	events, _, cards = sv.sendSigningIn(g.test.ID, id2, signInAsk, "", rightAnswer)
	if len(cards) != 0 {
		t.Errorf("the second chat showed cards %+v", cards)
	}
	if r := results(t, events)["call_read"]; !strings.Contains(said(r), "Berth 7 is yours.") {
		t.Errorf("the second chat read %q", said(r))
	}

	// Ask first: the call asks, as any tool under ask, and declined it does not run.
	g.with(g.test.ID, func(s *tenant.Store) {
		sites, _ := browser.Sites(context.Background(), s)
		if _, err := browser.SetSignIn(context.Background(), s, sites[0].ID, browser.SignInAsk); err != nil {
			t.Fatal(err)
		}
	})
	id3 := sv.newChat(g.test.ID)
	events, _, cards = sv.sendSigningIn(g.test.ID, id3, signInAsk, "decline", rightAnswer)
	asked := approvalEvents(t, events)
	if len(asked) == 0 || asked[0].Tool != browser.SignInName || asked[0].Reason != "policy" || !strings.Contains(asked[0].Why, "you set harbour.example to ask first") ||
		asked[0].Summary != "Sign in to harbour.example in the agent's browser, with the user name and password you saved for it." {
		t.Errorf("Ask first asked %+v", asked)
	}
	if r := results(t, events)["call_signin"]; !r.IsError || said(r) != textDeclined || len(cards) != 0 {
		t.Errorf("the declined sign-in gave %q, with cards %+v", said(r), cards)
	}
}

func TestTheCodeCardAndNotNowInTheChat(t *testing.T) {
	g := newRig(t)
	fake := cardFake()
	sv := g.serveSignIn(fake)

	// Not now: nothing saved, nothing typed.
	id := sv.newChat(g.test.ID)
	events, _, cards := sv.sendSigningIn(g.test.ID, id, signInDock, "", func(SignInRequest) *SignInAnswer { return &SignInAnswer{NotNow: true} })
	if len(cards) != 2 || cards[1].Status != SignInNotNow {
		t.Errorf("the cards were %+v", cards)
	}
	if r := results(t, events)["call_signin"]; !r.IsError || said(r) != "The person chose not to sign in." {
		t.Errorf("Not now gave %q", said(r))
	}
	if len(fake.Filled()) != 0 {
		t.Errorf("Not now typed %v", fake.Filled())
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		if names, _ := s.Secrets().Names(); len(names) != 0 {
			t.Errorf("Not now saved %v", names)
		}
	})

	// The code card: the code is typed and kept nowhere.
	id2 := sv.newChat(g.test.ID)
	events, _, cards = sv.sendSigningIn(g.test.ID, id2, signInDock, "", rightAnswer)
	var kinds []string
	for _, c := range cards {
		if c.Status == SignInPending {
			kinds = append(kinds, c.Card)
		}
	}
	if strings.Join(kinds, ",") != "sign_in,code" {
		t.Errorf("the cards were %v", kinds)
	}
	if r := results(t, events)["call_signin"]; r.IsError || !strings.Contains(said(r), "“Your dock”") {
		t.Errorf("the sign-in with a code gave %q", said(r))
	}
	g.holdsNothing(id2, events, cardCode, cardPassword)
}
