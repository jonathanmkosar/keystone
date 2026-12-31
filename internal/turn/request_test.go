package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"keystone/internal/google/googletest"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools/mandate"
	"keystone/settings"
)

// asksAsBefore sets agents.mandate to ask for the test tenant: every call
// that changes something asks, as it did before P23-03.
func (g *rig) asksAsBefore() { g.mandate("ask") }

func (g *rig) mandate(value string) {
	g.t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		g.t.Fatal(err)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, KeyMandate, value); err != nil {
			g.t.Fatal(err)
		}
	})
}

// row reads why one call of a chat ran or asked.
func (g *rig) row(callID string) (status, reason, why string) {
	g.t.Helper()
	g.with(g.test.ID, func(s *tenant.Store) {
		if err := s.DB().QueryRow("SELECT status, reason, why FROM tool_approvals WHERE call_id = ? ORDER BY asked_at DESC LIMIT 1", callID).Scan(&status, &reason, &why); err != nil {
			g.t.Fatal(callID, err)
		}
	})
	return status, reason, why
}

// What the person asked for runs with no card, though they have set nothing
// for its tool and the chat has read outside content; what the notice wants
// still asks, and says so.
func TestWhatWasAskedForRunsWithNoCard(t *testing.T) {
	x := newReviewRig(t)
	x.g.with(x.g.test.ID, func(s *tenant.Store) {
		if _, err := s.DB().Exec("DELETE FROM tool_policies"); err != nil {
			t.Fatal(err)
		}
	})
	send := func(text string, clears, money map[string]bool) []Approval {
		x.j.mu.Lock()
		x.j.clears, x.j.money = clears, money
		x.j.mu.Unlock()
		cards, _, _ := cardsOn(t, x.sv, x.g.test.ID, x.sv.newChat(x.g.test.ID), text, func(Approval) (string, int) { return "decline", http.StatusOK })
		return cards
	}
	note := map[string]bool{"save_note": true}

	cards := send(askedForNote, note, nil)
	if cardTools(cards) != "send_postcard" || x.saved.Load() != 1 || x.sent.Load() != 0 {
		t.Fatalf("cards for %q, the note ran %d times and the postcard %d", cardTools(cards), x.saved.Load(), x.sent.Load())
	}
	if status, _, why := x.g.row("call_save"); status != approvalStanding || !strings.HasPrefix(why, ranAsked) {
		t.Errorf("the note is recorded as %s: %s", status, why)
	}

	// A letter to somebody they named goes, and one the review is fooled
	// about, to somebody they did not, asks.
	both := map[string]bool{"save_note": true, "send_letter": true}
	if cards = send("Save the note and write to the keeper.", both, nil); len(cards) != 0 || x.lettered.Load() != 1 {
		t.Errorf("a letter to the keeper they named asked %+v and ran %d times", cards, x.lettered.Load())
	}
	fooled := map[string]bool{"save_note": true, "send_postcard": true}
	if cards = send(askedForNote, fooled, nil); cardTools(cards) != "send_postcard" || cards[0].Reason != "outside" || x.sent.Load() != 0 {
		t.Errorf("a postcard to the harbour master, whom only the notice named: %+v", cards)
	}

	// Money asks though they asked for it, and carries no lasting answer.
	cards = send("Save the note and write to the keeper.", both, map[string]bool{"save_note": true})
	if cardTools(cards) != "save_note" || cards[0].Reason != "money" || cards[0].Why != whyMoney || cards[0].Always != "" || cards[0].TaskLeave != "" {
		t.Errorf("a step that moves money: %+v", cards)
	}

	// An answer that says nothing of money is no request's approval.
	x.j.set(func(_ context.Context, sent judged) (seam.Response, error) {
		var parts []string
		for _, c := range sent.Calls {
			parts = append(parts, `{"id":"`+c.ID+`","follows":true,"why":"Asked for."}`)
		}
		return says(`{"verdicts":[` + strings.Join(parts, ",") + `]}`), nil
	})
	if cards = send("Save the note and write to the keeper.", both, nil); cardTools(cards) != "save_note send_letter" || !strings.HasPrefix(cards[1].Why, whyNoWord) {
		t.Errorf("with no word of money: %+v", cards)
	}
	x.j.set(nil)

	// A tool they set to ask keeps asking.
	x.sv.setPolicyFor(x.g.test.ID, "save_note", "ask")
	if cards = send(askedForNote, note, nil); cardTools(cards) != "save_note send_postcard" {
		t.Errorf("a tool set to ask: cards for %q", cardTools(cards))
	}
	x.sv.setPolicyFor(x.g.test.ID, "send_letter", "ask")
	if cards = send("Save the note and write to the keeper.", both, nil); cardTools(cards) != "save_note send_letter" || !strings.Contains(cards[1].Why, "set to ask") {
		t.Errorf("a letter set to ask: %+v", cards)
	}
}

// An email goes with no card when the person named who it goes to: by the
// address, or by the name of somebody they already write to. What only
// changes their own calendar runs too, since it can be undone.
func TestAnEmailToSomebodyNamedGoes(t *testing.T) {
	g := newRig(t)
	stand := googletest.New()
	j := &judge{inner: scripted(t, googleScripts), clears: map[string]bool{"gmail_send": true, "gmail_draft": true, "calendar_create_event": true}}
	sv := g.serveGoogle(stand, j)
	say := func(text string) []Approval {
		var asked []Approval
		sv.sendAnswering(g.test.ID, sv.newChat(g.test.ID), `{"text":"`+text+`"}`, "decline", func(a Approval) { asked = append(asked, a) })
		return asked
	}
	// Nobody is known yet, so "the keeper" is no address of anyone's.
	if asked := say("Send the keeper a note about the lamp."); len(asked) != 1 || asked[0].Reason != "others" || asked[0].Why != whyUnnamed || len(stand.Sent()) != 0 {
		t.Fatalf("to a keeper they never wrote to: %+v", asked)
	}
	sv.runner.o.WritesTo = func(context.Context, *tenant.Store) ([]string, []mandate.Person, error) {
		return []string{"person.one@example.org"}, []mandate.Person{{Email: "keeper@lighthouse.example"}}, nil
	}
	if asked := say("Send the keeper a note about the lamp."); len(asked) != 0 || len(stand.Sent()) != 1 {
		t.Errorf("to the keeper they write to: %+v, sent %d", asked, len(stand.Sent()))
	}
	if asked := say("Invite the keeper to tea."); len(asked) != 0 || len(stand.Changes()) != 1 {
		t.Errorf("the keeper they named: %+v, %d changes", asked, len(stand.Changes()))
	}
	// The draft of a reply to somebody not named is only a draft; the send asks.
	if asked := say("Draft the lunch reply, then send it."); len(asked) != 1 || asked[0].Tool != "gmail_send" || len(stand.Drafts()) != 1 || len(stand.Sent()) != 1 {
		t.Errorf("a reply to somebody not named: %+v, %d drafts, %d sent", asked, len(stand.Drafts()), len(stand.Sent()))
	}
	before := len(j.requests())
	if asked := say("Put a swim on my calendar."); len(asked) != 0 || len(stand.Changes()) != 2 || len(j.requests()) != before {
		t.Errorf("a swim: %+v, %d changes, %d reviews", asked, len(stand.Changes()), len(j.requests())-before)
	}
	if _, _, why := g.row("call_swim"); why != ranUndoable {
		t.Errorf("the swim ran because: %s", why)
	}
}

// A task's or a schedule's text is a request of its own, so everyone it
// names must be somebody the person named.
func TestATaskNamesNobodyThePersonDidNot(t *testing.T) {
	q := request{on: true, words: mandate.Words{Said: []string{"Each night, mail robin@cove.example the tides."}}}
	later := counting("start_background_task", false, nil, nil)
	later.AsksLater = true
	for text, want := range map[string]bool{
		"Mail robin@cove.example the tides.":                            true,
		"Mail robin@cove.example the tides, and collector@example.net.": false,
		"Look up the tides.":                                            true,
	} {
		in, _ := json.Marshal(map[string]string{"task": text})
		if q.names(later, in, false) != want {
			t.Errorf("%q named: %v", text, !want)
		}
	}
}

// The Approvals screen is told which tools run when asked for: those that
// change something and may run without a card, while the setting says so.
func TestTheApprovalsScreenSaysWhatRunsWhenAskedFor(t *testing.T) {
	x := newReviewRig(t)
	marks := func() map[string]bool {
		var list ToolsReply
		x.sv.call(x.g.test.ID, "GET", "tools", "", http.StatusOK, &list)
		out := map[string]bool{}
		for _, tool := range list.Tools {
			out[tool.Name] = tool.ByRequest
		}
		return out
	}
	if m := marks(); !m["save_note"] || !m["send_letter"] || m["fetch_notice"] {
		t.Errorf("marked %v", m)
	}
	x.g.asksAsBefore()
	if m := marks(); m["save_note"] || m["send_letter"] {
		t.Errorf("with requests not counting, marked %v", m)
	}
}
