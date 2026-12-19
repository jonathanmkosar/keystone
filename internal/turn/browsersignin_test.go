package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"keystone/internal/audit"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/browser"
	"keystone/internal/tools/browser/guard"
	"keystone/internal/tools/leave"
	"keystone/settings"
)

// A click on a signed-in site in a turn (P10-09), with the fake provider and
// the fake browser: it asks under the person's policy always, in a chat that
// has read nothing, with the card naming the site; declined, nothing is
// sent. Every name, address and password is invented.

const signedInScripts = `{"test_data":true,"scripts":[
	{"name":"the click","when":{"user_text":"Add a berth."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_add","name":"browser_click","input":{"element":1,"label":"Add"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"The step says what happened."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

const signedInPassword = "lantern-test-only-7319"

func signedInFake() *browser.Fake {
	return &browser.Fake{Pages: map[string]browser.FakePage{
		"https://harbour.example/": {Title: "Sign in", SignIn: &browser.FakeSignIn{Password: signedInPassword, Cookie: "harbour_session", Next: "https://harbour.example/berths"}},
		"https://harbour.example/berths": {Title: "Your berths", Text: "Berth 7.", NeedsCookie: "harbour_session", OutTitle: "Signed out", Elements: []browser.FakeElement{
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Add"}, Sends: "https://harbour.example/roster"},
		}},
		"https://harbour.example/roster": {Title: "Added"},
	}}
}

// signedInChat is a person signed in to harbour.example in the sign-in
// view, with browser_click set to always, and a chat that has opened the
// page behind the sign-in outside any turn, so it has read nothing.
func signedInChat(t *testing.T, fake *browser.Fake, scripts string) (g *rig, sv *served, id string) {
	t.Helper()
	g = newRig(t)
	reg := tools.New()
	o, err := browser.ReadOptions(func(key string) (string, bool) {
		all, _ := settings.Registry()
		s, ok := settings.Lookup(all, key)
		return s.Default, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	o.Driver = fake
	o.HostAllowed = func(context.Context, string) error { return nil }
	pool, err := browser.Add(reg, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sv = g.serveTools(scripted(t, scripts), reg, nil)
	g.switchBrowser("true")
	sv.setPolicyFor(g.test.ID, browser.ClickName, "always")

	// The person signs in to the site in the sign-in view.
	id = sv.newChat(g.test.ID)
	g.with(g.test.ID, func(s *tenant.Store) {
		ctx := audit.WithRequestID(context.Background(), audit.NewRequestID())
		x, err := browser.AddSite(ctx, s, "harbour.example")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.OpenSignIn(ctx, s, x.ID); err != nil {
			t.Fatal(err)
		}
		var events []browser.InputEvent
		for _, r := range signedInPassword + "\n" {
			k := string(r)
			if r == '\n' {
				k = "Enter"
			}
			events = append(events, browser.InputEvent{Type: "key", Key: k})
		}
		pool.SignInFrame(ctx, s, events)
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if f, _ := pool.SignInFrame(ctx, s, nil); f.URL == "https://harbour.example/berths" {
				break
			}
		}
		if got, err := pool.CloseSignIn(ctx, s, true); err != nil || len(got.Kept["harbour.example"]) != 1 {
			t.Fatalf("Done kept %+v, %v", got, err)
		}
		// The page is opened in this chat outside any turn, so the chat has
		// read nothing.
		open, _ := reg.Get(browser.OpenName)
		if out, err := open.Run(context.Background(), tools.Input{Store: s, Args: json.RawMessage(`{"url":"https://harbour.example/berths"}`), ChatID: id, CallID: "before"}); err != nil || !strings.Contains(out, "Signed in to harbour.example as you.") {
			t.Fatalf("the page behind the sign-in gave %q, %v", out, err)
		}
	})

	return g, sv, id
}

func TestAClickOnASignedInSiteAsksUnderAlwaysInAChatThatHasReadNothing(t *testing.T) {
	fake := signedInFake()
	g, sv, id := signedInChat(t, fake, signedInScripts)
	var asked []Approval
	events, _, _ := sv.sendAnswering(g.test.ID, id, `{"text":"Add a berth."}`, "decline", func(a Approval) {
		asked = append(asked, a)
		if sent := fake.Sent(); len(sent) != 1 {
			t.Errorf("while the click waited the browser had sent %v", sent)
		}
	})
	if len(asked) != 1 || asked[0].Tool != browser.ClickName || asked[0].Reason != "signed_in" {
		t.Fatalf("the click asked %+v", asked)
	}
	// P10-11: the card says in plain words why a browser call asks.
	if asked[0].Summary != "Click “Add” (element 1) on harbour.example, signed in as you." || asked[0].Why != "This changes your account on harbour.example, where the agent is signed in as you." {
		t.Errorf("the card says %q, %q", asked[0].Summary, asked[0].Why)
	}
	if r := results(t, events)["call_add"]; !r.IsError || said(r) != textDeclined {
		t.Errorf("the declined click gave %q", said(r))
	}
	// One send: the person's own sign-in. The click sent nothing.
	if sent := fake.Sent(); len(sent) != 1 || sent[0] != "https://harbour.example/" {
		t.Errorf("the browser sent %v", sent)
	}

	// Approved, the click is made once.
	sv.sendAnswering(g.test.ID, id, `{"text":"Add a berth."}`, "approve", nil)
	if sent := fake.Sent(); len(sent) != 2 || sent[1] != "https://harbour.example/roster" {
		t.Errorf("after the approval the browser sent %v", sent)
	}
}

// P10-29, decision 1048: the person's "Yes, and for this task" on a card
// for a plain click on a signed-in site runs the click and covers the next
// plain clicks there. A click that deletes carries no such answer and asks.

const taskScripts = `{"test_data":true,"scripts":[
	{"name":"the click","when":{"user_text":"Add a berth."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_add","name":"browser_click","input":{"element":1,"label":"Add"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"The step says what happened."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"the grave click","when":{"user_text":"Remove the berth."},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_delete","name":"browser_click","input":{"element":2,"label":"Delete berth"}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"The step says what happened."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

func TestOneAnswerOnASignedInSitesCardCoversTheSiteForTheTask(t *testing.T) {
	const berths = "https://harbour.example/berths"
	buttons := func(next string) []browser.FakeElement {
		return []browser.FakeElement{
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Add"}, Sends: next},
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Delete berth"}, Sends: "https://harbour.example/gone"},
		}
	}
	fake := &browser.Fake{Pages: map[string]browser.FakePage{
		"https://harbour.example/":     {Title: "Sign in", SignIn: &browser.FakeSignIn{Password: signedInPassword, Cookie: "harbour_session", Next: berths}},
		berths:                         {Title: "Your berths", Text: "Berth 7.", NeedsCookie: "harbour_session", OutTitle: "Signed out", Elements: buttons(berths + "?n=2")},
		berths + "?n=2":                {Title: "Your berths", Text: "Berths 7 and 8.", NeedsCookie: "harbour_session", OutTitle: "Signed out", Elements: buttons(berths + "?n=3")},
		berths + "?n=3":                {Title: "Your berths", Text: "Berths 7, 8 and 9.", NeedsCookie: "harbour_session", OutTitle: "Signed out", Elements: buttons(berths + "?n=3")},
		"https://harbour.example/gone": {Title: "Removed"},
	}}
	g, sv, id := signedInChat(t, fake, taskScripts)

	// The first plain click asks, and its card may be answered for the task.
	var asked []Approval
	events, turnID, _ := sv.sendAnswering(g.test.ID, id, `{"text":"Add a berth."}`, "approve-task", func(a Approval) { asked = append(asked, a) })
	if len(asked) != 1 || asked[0].Tool != browser.ClickName || asked[0].LeaveSite != "harbour.example" {
		t.Fatalf("the click asked %+v", asked)
	}
	if r := results(t, events)["call_add"]; r.IsError {
		t.Errorf("the approved click gave %q", said(r))
	}
	if sent := fake.Sent(); len(sent) != 2 || sent[1] != berths+"?n=2" {
		t.Fatalf("the browser sent %v", sent)
	}
	// The answer is on the record as a leave the person gave, for that site.
	var list ApprovalsReply
	sv.call(g.test.ID, "GET", "chats/"+id+"/turns/"+turnID+"/approvals", "", http.StatusOK, &list)
	gave := 0
	for _, a := range list.Approvals {
		if a.Tool == leave.Name {
			gave++
			if a.Status != ApprovalApproved || !strings.Contains(a.Summary, "harbour.example") || !strings.Contains(a.Summary, leave.StillAsks) {
				t.Errorf("the leave on the record is %+v", a)
			}
		}
	}
	if gave != 1 {
		t.Errorf("the turn's approvals hold %d leaves: %+v", gave, list.Approvals)
	}

	// The next plain click on the site runs with no card.
	asked = nil
	sv.sendAnswering(g.test.ID, id, `{"text":"Add a berth."}`, "decline", func(a Approval) { asked = append(asked, a) })
	if len(asked) != 0 {
		t.Fatalf("under the leave the click asked %+v", asked)
	}
	if sent := fake.Sent(); len(sent) != 3 || sent[2] != berths+"?n=3" {
		t.Fatalf("the browser sent %v", sent)
	}

	// A click that deletes still asks, its card carries no such answer, and
	// the route refuses to give one.
	asked = nil
	events, _, _ = sv.sendAnswering(g.test.ID, id, `{"text":"Remove the berth."}`, "decline", func(a Approval) {
		asked = append(asked, a)
		turn := a.TurnID
		sv.call(g.test.ID, "POST", "chats/"+id+"/turns/"+turn+"/approvals/"+a.ID+"/approve-task", "", http.StatusConflict, nil)
	})
	if len(asked) != 1 || asked[0].LeaveSite != "" {
		t.Fatalf("the click that deletes asked %+v", asked)
	}
	if r := results(t, events)["call_delete"]; !r.IsError {
		t.Errorf("the declined click gave %q", said(r))
	}
	if sent := fake.Sent(); len(sent) != 3 {
		t.Errorf("the declined click sent %v", sent)
	}
}
