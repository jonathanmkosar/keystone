package turn

import (
	"context"
	"strings"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/settings"
)

// systemsOf gives the standing instructions of each model call of a request.
func (g *rig) systemsOf(requestID string) []string {
	g.t.Helper()
	var out []string
	g.with(g.test.ID, func(s *tenant.Store) {
		all, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindModel, RequestID: requestID})
		if err != nil {
			g.t.Fatal(err)
		}
		for _, e := range all {
			if e.Sent == "" {
				continue
			}
			req, err := seam.DecodeRequest([]byte(e.Sent))
			if err != nil || len(req.System) == 0 {
				g.t.Fatalf("a model call's request does not read: %v", err)
			}
			out = append(out, req.System[0].Text)
		}
	})
	if len(out) == 0 {
		g.t.Fatal("the request made no model call")
	}
	return out
}

// The agent is told that it acts for the person, and about its browser as
// it stands: how a sign-in goes while it is on, and which switch turns it
// on while it is off. The owner's agent said it had no browser (P10-22).
func TestTheAgentIsToldItActsAndHowItsBrowserStands(t *testing.T) {
	reg, _ := settings.Registry()
	words := func(key string) string {
		st, ok := settings.Lookup(reg, key)
		if !ok || strings.TrimSpace(st.Default) == "" {
			t.Fatalf("the setting %s has no words", key)
		}
		return st.Default
	}
	act, off, signs := words(KeyActForMe), words(KeyBrowserOffText), words(KeyBrowserSignsText)
	run := func(g *rig) []string {
		// A tool beside the browser's, as every install has, so that a call
		// with the browser off still offers something.
		tr := browserRegistry(t, fareFake())
		if err := tr.Add(tools.Tool{Name: "read_tide", Description: "Reads the tide table. A tool for a test.", InputSchema: anyInput, ReadOnly: true, Inside: true,
			Run: func(context.Context, tools.Input) (string, error) { return "High water at six.", nil }}); err != nil {
			t.Fatal(err)
		}
		sv := g.serveTools(scripted(t, browseScripts), tr, nil)
		_, _, requestID := sv.sendAnswering(g.test.ID, sv.newChat(g.test.ID), `{"text":"Find a ferry fare from Port Mercy."}`, "decline", func(Approval) {})
		return g.systemsOf(requestID)
	}

	// Switched off: the switch is named, and no sign-in is described.
	g := newRig(t)
	g.switchBrowser("false")
	for _, sys := range run(g) {
		if !strings.Contains(sys, act) || !strings.Contains(sys, off) || strings.Contains(sys, signs) {
			t.Fatalf("with the browser off a call was told:\n%s", sys)
		}
		if strings.Index(sys, act) > strings.Index(sys, off) {
			t.Error("the switch is named before the agent is told it acts")
		}
	}

	// On: the sign-in card is described, and nothing says the browser is off.
	g = newRig(t)
	g.switchBrowser("true")
	for _, sys := range run(g) {
		if !strings.Contains(sys, act) || !strings.Contains(sys, signs) || strings.Contains(sys, off) {
			t.Fatalf("with the browser on a call was told:\n%s", sys)
		}
	}

	// Each paragraph is the person's to reword, and an empty one adds nothing.
	g = newRig(t)
	g.switchBrowser("false")
	g.setPerson(KeyActForMe, "")
	g.setPerson(KeyBrowserOffText, "Ask the harbour office.")
	for _, sys := range run(g) {
		if strings.Contains(sys, act) || strings.Contains(sys, off) || !strings.Contains(sys, "Ask the harbour office.") {
			t.Fatalf("with the paragraphs reworded a call was told:\n%s", sys)
		}
	}
}

// With browser use on as shipped, a model with a small window is not
// offered the browser's tools: they would leave it no room for the chat.
func TestASmallModelIsNotOfferedTheBrowser(t *testing.T) {
	reg, _ := settings.Registry()
	st, ok := settings.Lookup(reg, KeyBrowserMinWindow)
	if !ok || st.Default != "16000" {
		t.Fatalf("the setting is %+v", st)
	}
	for _, c := range []struct {
		least  string
		window int
		fits   bool
	}{
		{st.Default, 8192, false}, {st.Default, 16000, true}, {st.Default, 64000, true},
		{"0", 2048, true}, {"", 2048, true}, {"many", 2048, true},
	} {
		if got := browserFits(c.least, models.Model{ContextWindow: c.window}); got != c.fits {
			t.Errorf("a window of %d against %q: fits %v, want %v", c.window, c.least, got, c.fits)
		}
	}
}
