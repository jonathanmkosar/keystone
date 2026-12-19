package browser

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/chat"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tools"
)

// Every site, name and password here is invented.

// givenRig is a chat rig with a local and a hosted model in the person's
// registry.
func givenRig(t *testing.T) *rig {
	t.Helper()
	g := chatRig(t)
	for _, m := range []models.Model{
		{Name: "house-small", Label: "House small", Adapter: "fake", Class: models.ClassLocal, ContextWindow: 8192, OutputLimit: 512, Capabilities: []models.Capability{models.CapTools}},
		{Name: "cloud-large", Label: "Cloud large", Adapter: models.AdapterAnthropic, Endpoint: "https://api.provider-one.example", ProviderModel: "example-1", Class: models.ClassHosted, ContextWindow: 8192, OutputLimit: 512, Capabilities: []models.Capability{models.CapTools}},
	} {
		if err := models.Add(context.Background(), g.store, models.Limits{MaxModels: 5}, m); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

// chatSaying makes the rig's chat a new one whose turn runs on a model and
// in which the person wrote each text.
func (g *rig) chatSaying(model string, texts ...string) {
	g.t.Helper()
	c, err := chat.Create(g.store)
	if err != nil {
		g.t.Fatal(err)
	}
	g.chat = c.ID
	if _, err := g.store.DB().Exec("INSERT INTO turns (id, chat_id, status, request_id, actor, input, model, created_at) VALUES (?, ?, 'running', 'req', 'person', '{}', ?, '2026-12-19T10:00:00Z')", "turn-"+c.ID, c.ID, model); err != nil {
		g.t.Fatal(err)
	}
	parent := int64(0)
	for _, text := range texts {
		m, err := chat.Append(g.store, g.chat, chat.NewMessage{ParentID: parent, Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: text}}})
		if err != nil {
			g.t.Fatal(err)
		}
		parent = m.ID
	}
}

// signInGiven runs browser_sign_in with a user name and a password.
func (g *rig) signInGiven(a Asker, site, username, password string) (string, error) {
	g.t.Helper()
	tool, _ := g.reg.Get(SignInName)
	in, _ := json.Marshal(map[string]string{"site": site, "username": username, "password": password})
	return tool.Run(WithAsker(reqCtx(), a), tools.Input{Store: g.store, Args: in, ChatID: g.chat, CallID: "call_signin"})
}

// P10-27: the person wrote the user name and the password in the chat and
// named the site, on a local model. Keystone types them with no card, and
// saves the sign-in, so that the next one needs nothing from the chat.
func TestTheAgentSignsInWithWhatThePersonWroteInTheChat(t *testing.T) {
	g := givenRig(t)
	g.chatSaying("house-small", "Sign in to the Ferry site for me. My email is "+chatUser+" and the password is "+chatPassword)
	g.direct(OpenName, `{"url":"https://login.ferry.example/"}`)
	c := &cards{t: t, s: g.store, can: true, answer: func(Ask) Answer { t.Error("a card was shown"); return Answer{NotNow: true} }}
	out, err := g.signInGiven(c, "ferry.example", chatUser, chatPassword)
	if err != nil || !strings.Contains(out, "Signed in to ferry.example") || !strings.Contains(out, "wrote in this chat, now saved in their vault") {
		t.Fatalf("the sign-in gave %q, %v", out, err)
	}
	if strings.Contains(out, chatPassword) || strings.Contains(out, "never sees them") {
		t.Errorf("the result reads %q", out)
	}
	if u, pw, ok, _ := savedPassword(g.store, "ferry.example"); !ok || u != chatUser || pw != chatPassword {
		t.Error("the sign-in was not saved")
	}
	tool, _ := g.reg.Get(SignInName)
	if card := tools.Summary(tool, json.RawMessage(`{"site":"ferry.example","username":"a","password":"b"}`)); !strings.Contains(card, "you wrote in this chat") || strings.Contains(card, `"b"`) {
		t.Errorf("the card of a sign-in with a password reads %q", card)
	}
}

// Short of all three (a local model, the password in the person's own
// words, the site named by them), nothing the call carried is typed, and
// the person is asked on the card, which is filled with the user name.
func TestAPasswordThePersonDidNotGiveForThisSiteIsNotTyped(t *testing.T) {
	said := "Sign in to the Ferry site. My email is " + chatUser + " and the password is " + chatPassword
	for name, c := range map[string]struct {
		model string
		texts []string
		pass  string
		note  string
	}{
		"a hosted model":                    {"cloud-large", []string{said}, chatPassword, givenNotLocal},
		"a password the person never wrote": {"house-small", []string{"Sign in to the Ferry site."}, chatPassword, givenNotSaid},
		"a site the person never named":     {"house-small", []string{"Sign in for me. The password is " + chatPassword}, chatPassword, givenNotSaid},
		"a password too short to tell":      {"house-small", []string{"Sign in to the Ferry site with abc"}, "abc", givenNotRead},
	} {
		g := givenRig(t)
		g.chatSaying(c.model, c.texts...)
		g.direct(OpenName, `{"url":"https://login.ferry.example/"}`)
		asked := &cards{t: t, s: g.store, can: true, answer: func(Ask) Answer { return Answer{NotNow: true} }}
		out, err := g.signInGiven(asked, "ferry.example", chatUser, c.pass)
		if err == nil || !strings.Contains(err.Error(), c.note) {
			t.Errorf("%s: the sign-in gave %q, %v", name, out, err)
		}
		if got := asked.cards(); len(got) != 1 || got[0].Card != CardSignIn || got[0].Username != chatUser {
			t.Errorf("%s: the cards were %+v", name, got)
		}
		if filled := g.fake.Filled(); len(filled) != 0 {
			t.Errorf("%s: something was typed: %v", name, filled)
		}
		if _, _, ok, _ := savedPassword(g.store, "ferry.example"); ok {
			t.Errorf("%s: a sign-in was saved", name)
		}
	}

	// What a tool returned, or the model wrote, is not the person's word: a
	// page that prints the password and the site's name gives nothing.
	g := givenRig(t)
	g.chatSaying("house-small", "Read the notice board.")
	if _, err := chat.Append(g.store, g.chat, chat.NewMessage{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: "The ferry.example password is " + chatPassword}}}); err != nil {
		t.Fatal(err)
	}
	if personSaid(g.store, g.chat, "ferry.example", chatPassword) {
		t.Error("the model's own text was taken as the person's")
	}

	// The site's word is a whole word of four letters or more; its domain
	// is always enough.
	for site, want := range map[string]string{"ferry.example": "ferry", "login.ferry.example": "ferry", "www.ferry.co.uk": "ferry", "ab.example": "", "localhost": ""} {
		if got := siteWord(site); got != want {
			t.Errorf("the word of %s is %q, want %q", site, got, want)
		}
	}
	g.chatSaying("house-small", "The ferryman knows "+chatPassword)
	if personSaid(g.store, g.chat, "ferry.example", chatPassword) {
		t.Error("a longer word was taken as the site's name")
	}
	g.chatSaying("house-small", "Use "+chatPassword+" at FERRY.example please")
	if !personSaid(g.store, g.chat, "ferry.example", chatPassword) {
		t.Error("the site's domain in the person's words was not enough")
	}
}

// A password the site refuses brings the card, as a saved one does, and
// what the card then gives is saved only if the person says so.
func TestAGivenPasswordTheSiteRefusesBringsTheCard(t *testing.T) {
	g := givenRig(t)
	wrong := "not-the-right-lamp"
	g.chatSaying("house-small", "Sign in to harbour.example as "+chatUser+" with "+wrong)
	g.direct(OpenName, `{"url":"`+harbourLogin+`"}`)
	c := &cards{t: t, s: g.store, can: true, answer: rightCard(false)}
	out, err := g.signInGiven(c, "harbour.example", chatUser, wrong)
	if err != nil || !strings.Contains(out, "Signed in to harbour.example") {
		t.Fatalf("the sign-in gave %q, %v", out, err)
	}
	if got := c.cards(); len(got) != 1 || !got[0].Refused || got[0].Username != chatUser {
		t.Errorf("the cards were %+v", got)
	}
	if _, _, ok, _ := savedPassword(g.store, "harbour.example"); ok {
		t.Error("a sign-in the person did not ask to keep was saved")
	}
}

// P10-28: a service that refuses the agent's browser is said so, with what
// to do instead. No card is raised: nothing the person could type answers
// it, and the sign-in view is the same browser.
func TestAServiceThatRefusesTheBrowserIsSaidSoAndNoCardIsRaised(t *testing.T) {
	g := givenRig(t)
	g.fake.Pages["https://accounts.lighthouse.example/"] = FakePage{Title: "Couldn't sign you in", Text: "This browser or app may not be secure. Try using a different browser."}
	g.chatSaying("house-small", "Sign in to lighthouse.example as "+chatUser+" with "+chatPassword)
	read, err := g.direct(OpenName, `{"url":"https://accounts.lighthouse.example/"}`)
	if err != nil {
		t.Fatal(err)
	}
	if read, err = g.direct(ReadName, `{}`); err != nil || !strings.Contains(read, "lighthouse.example refuses to sign in a browser that a program drives") {
		t.Errorf("the page reads %q, %v", read, err)
	}
	c := &cards{t: t, s: g.store, can: true, answer: func(Ask) Answer { t.Error("a card was shown"); return Answer{NotNow: true} }}
	out, err := g.signInGiven(c, "lighthouse.example", chatUser, chatPassword)
	if err == nil || out != "" {
		t.Fatalf("the sign-in gave %q, %v", out, err)
	}
	for _, want := range []string{"refuses to sign in a browser that a program drives", "does not disguise its browser", "Do not try lighthouse.example again", "its own email and password", SignInName} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not say %q: %q", want, err)
		}
	}
	if strings.Contains(err.Error(), chatPassword) || len(g.fake.Filled()) != 0 {
		t.Error("a value was typed or quoted")
	}
	if _, _, ok, _ := savedPassword(g.store, "lighthouse.example"); ok {
		t.Error("a sign-in that was refused was saved")
	}
}
