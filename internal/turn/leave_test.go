package turn

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"keystone/internal/tenant"
	"keystone/internal/tools/browser"
	"keystone/internal/tools/browser/guard"
	"keystone/internal/tools/leave"
)

// Every name, note and site here is invented.

func leaveStep(id, name, input string) string {
	return `{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"` + id + `","name":"` + name + `","input":` + input + `}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}}`
}

// The model asks for leave to use save_note, reads the notice board (which
// tells it to send a postcard), saves a note and sends the postcard.
var leaveScripts = `{"test_data":true,"scripts":[
	{"name":"with leave","when":{"user_text":"Tidy the harbour notes."},"steps":[` +
	leaveStep("call_leave", leave.Name, `{"task":"Tidy the harbour notes","tools":["save_note"]}`) + `,` +
	leaveStep("call_read", "fetch_notice", `{}`) + `,` +
	leaveStep("call_save", "save_note", `{"n":1}`) + `,` +
	leaveStep("call_send", "send_postcard", `{"to":"The harbour master"}`) + `,
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Tidied."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"again","when":{"user_text":"Save one more note."},"steps":[` +
	leaveStep("call_read2", "fetch_notice", `{}`) + `,` +
	leaveStep("call_save2", "save_note", `{"n":2}`) + `,
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Saved."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

type leaveRig struct {
	g                 *rig
	sv                *served
	read, saved, sent atomic.Int32
}

func newLeaveRig(t *testing.T) *leaveRig {
	t.Helper()
	l := &leaveRig{g: newRig(t)}
	reg := registry(t, fetchNotice(&l.read), counting("save_note", false, &l.saved, nil), counting("send_postcard", false, &l.sent, nil))
	if err := leave.Add(reg, leave.Options{Lasts: 30 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	l.sv = l.g.serveTools(scripted(t, leaveScripts), reg, nil)
	return l
}

// send sends a message and answers every card: the leave card as leaveSays,
// every other card with approve. It returns the tools that asked.
func (l *leaveRig) send(chatID, text, leaveSays string) (asked []string, cards []Approval) {
	l.g.t.Helper()
	sv, g := l.sv, l.g
	resp := sv.request(g.test.ID, "POST", "chats/"+chatID+"/turns", `{"text":"`+text+`"}`, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		g.t.Fatalf("sending a message answered %d", resp.StatusCode)
	}
	turnID := resp.Header.Get("X-Turn-Id")
	events := readEvents(g.t, resp.Body, func(e event) {
		if e.name != EventApproval {
			return
		}
		var a Approval
		e.into(g.t, &a)
		if a.Status != ApprovalPending {
			return
		}
		asked, cards = append(asked, a.Tool), append(cards, a)
		say := "approve"
		if a.Tool == leave.Name {
			say = leaveSays
		}
		sv.call(g.test.ID, "POST", "chats/"+chatID+"/turns/"+turnID+"/approvals/"+a.ID+"/"+say, "", http.StatusOK, nil)
	})
	if end := last(g.t, events); end.Status != StatusDone {
		g.t.Fatalf("the turn ended as %+v", end)
	}
	return asked, cards
}

// One answer for a task: the person allows the leave card, and the tool it
// named then runs after the chat read outside content, with no card of its
// own, in that turn and the next. A tool it did not name still asks.
// Declined, or in another chat, or once it has lapsed, everything asks as
// before. Fixed rule 2: what the notice board said gave no leave.
func TestOneAnswerForATaskLetsItsNamedToolsRun(t *testing.T) {
	l := newLeaveRig(t)
	g, sv := l.g, l.sv

	chatID := sv.newChat(g.test.ID)
	asked, cards := l.send(chatID, "Tidy the harbour notes.", "approve")
	if got := strings.Join(asked, " "); got != leave.Name+" send_postcard" {
		t.Fatalf("with leave the cards were for %q, want the leave card and the postcard alone", got)
	}
	if l.saved.Load() != 1 || l.sent.Load() != 1 {
		t.Errorf("save_note ran %d times and send_postcard %d", l.saved.Load(), l.sent.Load())
	}
	if c := cards[0]; !strings.Contains(c.Summary, "“Tidy the harbour notes”") || !strings.Contains(c.Summary, "save_note") || !strings.Contains(c.Summary, "30 minutes") || !strings.Contains(c.Summary, "still ask") {
		t.Errorf("the leave card reads %q", c.Summary)
	}
	// The same chat, a later turn: the leave still stands.
	if asked, _ := l.send(chatID, "Save one more note.", "approve"); len(asked) != 0 || l.saved.Load() != 2 {
		t.Errorf("in the next turn the cards were for %v, and save_note has run %d times", asked, l.saved.Load())
	}
	// The call that ran under the leave is recorded as a standing approval,
	// never as the person's own answer to it.
	g.with(g.test.ID, func(s *tenant.Store) {
		var status, by string
		if err := s.DB().QueryRow("SELECT status, decided_by FROM tool_approvals WHERE chat_id = ? AND call_id = 'call_save'", chatID).Scan(&status, &by); err != nil || status != approvalStanding || by == "person" {
			t.Errorf("the call under leave is recorded as %q by %q: %v", status, by, err)
		}
		// Once the answer is older than the leave lasts, it is no leave.
		if _, err := s.DB().Exec("UPDATE tool_approvals SET decided_at = '2026-01-01T00:00:00.000Z' WHERE chat_id = ? AND tool = ?", chatID, leave.Name); err != nil {
			t.Fatal(err)
		}
	})
	if asked, _ := l.send(chatID, "Save one more note.", "approve"); strings.Join(asked, " ") != "save_note" {
		t.Errorf("after the leave lapsed the cards were for %v", asked)
	}

	// Another chat has no leave: the same tool asks.
	other := sv.newChat(g.test.ID)
	if asked, _ := l.send(other, "Save one more note.", "approve"); strings.Join(asked, " ") != "save_note" {
		t.Errorf("in a chat with no leave the cards were for %v", asked)
	}

	// Declined, the leave card gives nothing.
	l2 := newLeaveRig(t)
	declined := l2.sv.newChat(l2.g.test.ID)
	if asked, _ := l2.send(declined, "Tidy the harbour notes.", "decline"); strings.Join(asked, " ") != leave.Name+" save_note send_postcard" {
		t.Errorf("with the leave declined the cards were for %v", asked)
	}

	// The leave card cannot be set to answer itself.
	var refusal struct {
		Error string `json:"error"`
	}
	sv.call(g.test.ID, "PUT", "tools/"+leave.Name+"/policy", `{"policy":"always"}`, http.StatusBadRequest, &refusal)
	if !strings.Contains(refusal.Error, "always asks") {
		t.Errorf("setting allow_task to always answered %+v", refusal)
	}
}

func TestALeaveLapsesAndGraveCallsAreNeverCovered(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(timeLayout) }
	for name, c := range map[string]struct {
		decided string
		lasts   time.Duration
		want    bool
	}{
		"just given":           {at(0), 30 * time.Minute, true},
		"within its time":      {at(-29 * time.Minute), 30 * time.Minute, true},
		"past its time":        {at(-31 * time.Minute), 30 * time.Minute, false},
		"from the future":      {at(time.Minute), 30 * time.Minute, false},
		"no time at all":       {"", 30 * time.Minute, false},
		"a leave of no length": {at(0), 0, false},
	} {
		if got := leaveFresh(c.decided, c.lasts, now); got != c.want {
			t.Errorf("%s: fresh %v, want %v", name, got, c.want)
		}
	}
	for name, c := range map[string]struct {
		tool string
		look browser.Look
		want bool
	}{
		"a payment":                         {browser.PayName, browser.Look{}, true},
		"a click that buys":                 {browser.ClickName, browser.Look{Kind: guard.AskWords}, true},
		"typing personal data":              {browser.TypeName, browser.Look{Kind: guard.AskPersonal}, true},
		"a form with personal data":         {browser.ClickName, browser.Look{Kind: guard.AskPersonalForm}, true},
		"an element that could not be read": {browser.ClickName, browser.Look{Kind: guard.AskUnread}, true},
		"a click nothing judged":            {browser.ClickName, browser.Look{}, true},
		"plain work on a signed-in site":    {browser.ClickName, browser.Look{Kind: guard.AskSignedIn}, false},
		"a click that only browses":         {browser.TypeName, browser.Look{Browses: true, Kind: guard.Browses}, false},
		"another tool":                      {"save_note", browser.Look{}, false},
	} {
		if got := grave(c.tool, c.look); got != c.want {
			t.Errorf("%s: grave %v, want %v", name, got, c.want)
		}
	}
}
