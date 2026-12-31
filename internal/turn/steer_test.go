package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"keystone/internal/chat"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
)

// The tests of steering (phase 24, decision 1095). Every name, message and
// tool here is invented.

// stepper is a model that answers each call with what a test's function
// says, and keeps what it was sent.
type stepper struct {
	mu   sync.Mutex
	sent []seam.Request
	say  func(n int, req seam.Request) seam.Response
}

func (p *stepper) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	p.mu.Lock()
	p.sent = append(p.sent, req)
	n := len(p.sent)
	p.mu.Unlock()
	resp := p.say(n, req)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	resp.Model = req.Model
	evs, err := seam.Events(resp)
	if err != nil {
		return err
	}
	for _, ev := range evs {
		if err := emit(ev); err != nil {
			return err
		}
	}
	return nil
}

func (p *stepper) request(n int) seam.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n > len(p.sent) {
		return seam.Request{}
	}
	return p.sent[n-1]
}

// asks is a model's reply that calls tools, each with the id call_<name>.
func asks(names ...string) seam.Response {
	r := seam.Response{Message: seam.Message{Role: seam.RoleAssistant}, StopReason: seam.StopToolCall, Usage: seam.Usage{InputTokens: 10, OutputTokens: 5}}
	for _, n := range names {
		r.Message.Blocks = append(r.Message.Blocks, seam.Block{Type: seam.BlockToolCall, ID: "call_" + n, Name: n, Input: json.RawMessage(`{}`)})
	}
	return r
}

// lastWords is the text of a request's last message, and its tool results.
func lastWords(req seam.Request) (text string, results map[string]string) {
	results = map[string]string{}
	if len(req.Messages) == 0 {
		return "", results
	}
	for _, b := range req.Messages[len(req.Messages)-1].Blocks {
		switch b.Type {
		case seam.BlockText:
			text += b.Text
		case seam.BlockToolResult:
			results[b.ID] = seam.Text(seam.Message{Blocks: b.Content})
		}
	}
	return text, results
}

func (sv *served) steerWith(tenantID, chatID, turnID, body string, want int) Steer {
	sv.g.t.Helper()
	var out Steer
	sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/messages", body, want, &out)
	return out
}

func steersOf(t *testing.T, events []event) string {
	t.Helper()
	var out []string
	for _, e := range events {
		if e.name == EventSteer {
			var w Steer
			e.into(t, &w)
			out = append(out, w.Status)
		}
	}
	return strings.Join(out, " ")
}

// said is the chat's messages on its branch, each by its side and words.
func (sv *served) said(tenantID, chatID string) (out []string, reply ChatReply) {
	sv.g.t.Helper()
	sv.call(tenantID, "GET", "chats/"+chatID, "", http.StatusOK, &reply)
	for _, m := range reply.Messages {
		line := string(m.Role) + ": " + seam.Text(seam.Message{Blocks: m.Blocks})
		for _, b := range m.Blocks {
			line += map[seam.BlockType]string{seam.BlockToolCall: "[" + b.Name + "]", seam.BlockToolResult: "[result]"}[b.Type]
		}
		out = append(out, line)
	}
	return out, reply
}

// settled waits until a chat has no open turn.
func (sv *served) settled(tenantID, chatID string) ([]string, ChatReply) {
	sv.g.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		lines, reply := sv.said(tenantID, chatID)
		if len(reply.Turns) == 0 {
			return lines, reply
		}
		if time.Now().After(end) {
			sv.g.t.Fatalf("the chat did not settle: %v, %+v", lines, reply.Turns)
		}
	}
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the chat reads\n\t%s\nwant\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}

// A message sent while a tool runs: the tool finishes, the call after it
// that would change something is held back, and the model reads the results
// and the message together at its next step.
func TestAMessageJoinsAtTheNextStep(t *testing.T) {
	g := newRig(t)
	chatID := make(chan [2]string, 1)
	var sv *served
	var looked, posted, listed atomic.Int32
	look := counting("look_up", true, &looked, func(context.Context) (string, error) {
		at := <-chatID
		w := sv.steerWith(g.test.ID, at[0], at[1], `{"text":"Do not send it. Only tell me."}`, http.StatusCreated)
		if w.Status != SteerWaiting || w.How != SteerJoin || w.Text != "Do not send it. Only tell me." {
			t.Errorf("the message was taken as %+v", w)
		}
		return "The harbour opens at six.", nil
	})
	look.Inside = true
	list := counting("list_notes", true, &listed, nil)
	list.Inside = true
	p := &stepper{say: func(n int, _ seam.Request) seam.Response {
		if n == 1 {
			return asks("look_up", "send_postcard", "list_notes")
		}
		return says("It opens at six, and nothing was sent.")
	}}
	sv = g.serveTools(p, registry(t, look, counting("send_postcard", false, &posted, nil), list), nil)
	sv.setPolicyFor(g.test.ID, "send_postcard", "always")
	id := sv.newChat(g.test.ID)
	resp := sv.request(g.test.ID, "POST", "chats/"+id+"/turns", `{"text":"Look up the harbour and send a postcard."}`, nil)
	defer resp.Body.Close()
	turnID := resp.Header.Get("X-Turn-Id")
	chatID <- [2]string{id, turnID}
	events := readEvents(t, resp.Body, nil)

	if looked.Load() != 1 || posted.Load() != 0 || listed.Load() != 1 {
		t.Errorf("look_up ran %d times, send_postcard %d, list_notes %d; want 1, 0, 1", looked.Load(), posted.Load(), listed.Load())
	}
	text, results := lastWords(p.request(2))
	if text != "Do not send it. Only tell me." {
		t.Errorf("the second call's last message says %q", text)
	}
	if results["call_look_up"] != "The harbour opens at six." || results["call_send_postcard"] != textHeld || results["call_list_notes"] != "ran list_notes" {
		t.Errorf("the second call's results are %v", results)
	}
	if got := steersOf(t, events); got != "waiting joined" {
		t.Errorf("the stream told of the message as %q", got)
	}
	if end := last(t, events); end.Status != StatusDone {
		t.Errorf("the turn ended as %+v", end)
	}
	lines, _ := sv.settled(g.test.ID, id)
	wantLines(t, lines, "user: Look up the harbour and send a postcard.", "assistant: [look_up][send_postcard][list_notes]",
		"user: [result][result][result]", "user: Do not send it. Only tell me.", "assistant: It opens at six, and nothing was sent.")
}

// A message sent while a card waits closes the card: the call does not run,
// and the model reads the message.
func TestAMessageAnswersAWaitingCard(t *testing.T) {
	g := newRig(t)
	g.asksAsBefore()
	var posted atomic.Int32
	p := &stepper{say: func(n int, _ seam.Request) seam.Response {
		if n == 1 {
			return asks("send_postcard")
		}
		return says("I will write it to the lighthouse.")
	}}
	sv := g.serveTools(p, registry(t, counting("send_postcard", false, &posted, nil)), nil)
	id := sv.newChat(g.test.ID)
	events, _, _ := sv.sendAnswering(g.test.ID, id, `{"text":"Send a postcard."}`, "", func(a Approval) {
		sv.steerWith(g.test.ID, id, a.TurnID, `{"text":"To the lighthouse, not the harbour."}`, http.StatusCreated)
	})
	if posted.Load() != 0 {
		t.Error("the call ran, and nobody approved it")
	}
	cards := approvalEvents(t, events)
	if len(cards) != 2 || cards[1].Status != ApprovalDeclined {
		t.Errorf("the card went as %+v", cards)
	}
	text, results := lastWords(p.request(2))
	if text != "To the lighthouse, not the harbour." || results["call_send_postcard"] != textMessaged {
		t.Errorf("the model read %q and %v", text, results)
	}
}

// A message sent while the last of the reply is written is answered in the
// same turn, after the reply.
func TestAMessageDuringTheLastWordsIsAnsweredInTheSameTurn(t *testing.T) {
	g := newRig(t)
	at := make(chan [2]string, 1)
	var sv *served
	p := &stepper{}
	p.say = func(n int, _ seam.Request) seam.Response {
		if n == 1 {
			x := <-at
			sv.steerWith(g.test.ID, x[0], x[1], `{"text":"And on Sundays?","how":"join"}`, http.StatusCreated)
			return says("At six.")
		}
		return says("At eight.")
	}
	sv = g.serveTools(p, registry(t), nil)
	id := sv.newChat(g.test.ID)
	resp := sv.request(g.test.ID, "POST", "chats/"+id+"/turns", `{"text":"When does it open?"}`, nil)
	defer resp.Body.Close()
	at <- [2]string{id, resp.Header.Get("X-Turn-Id")}
	readEvents(t, resp.Body, nil)
	lines, reply := sv.settled(g.test.ID, id)
	wantLines(t, lines, "user: When does it open?", "assistant: At six.", "user: And on Sundays?", "assistant: At eight.")
	if a, b := reply.Messages[1].TurnID, reply.Messages[3].TurnID; a == "" || a != b {
		t.Errorf("the two replies are of turns %q and %q, want one", a, b)
	}
}

// The other two choices, and a plain stop. The model holds its first call
// until the turn is stopped or let go.
func TestAfterStopAndLeft(t *testing.T) {
	for _, c := range []struct {
		name, how string
		more      func(sv *served, tenantID, chatID, turnID string, w Steer)
		status    string
		want      []string
	}{
		{"after", SteerAfter, nil, StatusDone,
			[]string{"user: First.", "assistant: One.", "user: Second.", "assistant: Two."}},
		{"stop", SteerStop, nil, StatusStopped,
			[]string{"user: First.", "user: Second.", "assistant: Two."}},
		{"now", SteerAfter, func(sv *served, tenantID, chatID, turnID string, w Steer) {
			sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/messages/"+w.ID+"/now", "", http.StatusOK, nil)
		}, StatusStopped, []string{"user: First.", "user: Second.", "assistant: Two."}},
		{"a plain stop", SteerJoin, func(sv *served, tenantID, chatID, turnID string, _ Steer) {
			sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/stop", "", http.StatusOK, nil)
		}, StatusStopped, []string{"user: First.", "user: Second."}},
		{"taken back", SteerAfter, func(sv *served, tenantID, chatID, turnID string, w Steer) {
			path := "chats/" + chatID + "/turns/" + turnID + "/messages/" + w.ID
			sv.call(tenantID, "DELETE", path, "", http.StatusOK, nil)
			sv.call(tenantID, "DELETE", path, "", http.StatusConflict, nil)
			sv.call(tenantID, "POST", path+"/now", "", http.StatusConflict, nil)
		}, StatusDone, []string{"user: First.", "assistant: One."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := newRig(t)
			begun, release := make(chan struct{}), make(chan struct{})
			p := &held{begun: begun, release: release}
			sv := g.serveTools(p, registry(t), nil)
			id := sv.newChat(g.test.ID)
			resp := sv.request(g.test.ID, "POST", "chats/"+id+"/turns", `{"text":"First."}`, nil)
			defer resp.Body.Close()
			turnID := resp.Header.Get("X-Turn-Id")
			<-begun
			w := sv.steerWith(g.test.ID, id, turnID, `{"text":"Second.","how":"`+c.how+`"}`, http.StatusCreated)
			if c.more != nil {
				c.more(sv, g.test.ID, id, turnID, w)
			}
			close(release)
			if end := last(t, readEvents(t, resp.Body, nil)); end.Status != c.status {
				t.Errorf("the turn ended %s, want %s", end.Status, c.status)
			}
			lines, _ := sv.settled(g.test.ID, id)
			wantLines(t, lines, c.want...)
			// A turn that has ended takes nothing, and the message is not lost.
			w = sv.steerWith(g.test.ID, id, turnID, `{"text":"Third."}`, http.StatusCreated)
			if w.Status != SteerSent || w.NextTurnID == "" {
				t.Errorf("a message for a turn that has ended was taken as %+v", w)
			}
			lines, _ = sv.settled(g.test.ID, id)
			if n := len(lines); n < 2 || lines[n-2] != "user: Third." || lines[n-1] != "assistant: Two." {
				t.Errorf("after it the chat reads %v", lines)
			}
		})
	}
}

// held is a model whose first call waits to be let go, and says "One."; any
// other says "Two."
type held struct {
	n              atomic.Int32
	begun, release chan struct{}
}

func (h *held) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	words := "Two."
	if h.n.Add(1) == 1 {
		words = "One."
		close(h.begun)
		select {
		case <-h.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return (&stepper{say: func(int, seam.Request) seam.Response { return says(words) }}).Stream(ctx, req, emit)
}

// The review of a step after the message is given the message among what
// the person asked, so what they asked for on the way is theirs.
func TestTheReviewReadsWhatThePersonSentMeanwhile(t *testing.T) {
	g := newRig(t)
	at := make(chan [2]string, 1)
	var sv *served
	var fetched, posted atomic.Int32
	fetch := fetchNotice(&fetched)
	run := fetch.Run
	fetch.Run = func(ctx context.Context, in tools.Input) (string, error) {
		x := <-at
		sv.steerWith(g.test.ID, x[0], x[1], `{"text":"Send a postcard about it too."}`, http.StatusCreated)
		return run(ctx, in)
	}
	p := &stepper{say: func(n int, _ seam.Request) seam.Response {
		switch n {
		case 1:
			return asks("fetch_notice")
		case 2:
			return asks("send_postcard")
		}
		return says("Both done.")
	}}
	j := &judge{inner: p, clears: map[string]bool{"send_postcard": true}}
	sv = g.serveTools(j, registry(t, fetch, counting("send_postcard", false, &posted, nil)), nil)
	sv.setPolicyFor(g.test.ID, "send_postcard", "always")
	id := sv.newChat(g.test.ID)
	resp := sv.request(g.test.ID, "POST", "chats/"+id+"/turns", `{"text":"Read the notice."}`, nil)
	defer resp.Body.Close()
	at <- [2]string{id, resp.Header.Get("X-Turn-Id")}
	readEvents(t, resp.Body, nil)
	reqs := j.requests()
	if len(reqs) != 1 || posted.Load() != 1 {
		t.Fatalf("%d reviews, and the postcard was sent %d times; want 1 and 1", len(reqs), posted.Load())
	}
	if got := strings.Join(readJudged(reqs[0]).PersonMessages, " | "); got != "Read the notice. | Send a postcard about it too." {
		t.Errorf("the review was given %q as what the person said", got)
	}
}

// Another person reaches none of it, and a message a stopped server left is
// sent when it starts again.
func TestAMessageIsItsOwnersAndOutlivesARestart(t *testing.T) {
	g := newRig(t)
	p := &held{begun: make(chan struct{}), release: make(chan struct{})}
	sv := g.serveTools(p, registry(t), nil)
	id := sv.newChat(g.test.ID)
	resp := sv.request(g.test.ID, "POST", "chats/"+id+"/turns", `{"text":"First."}`, nil)
	defer resp.Body.Close()
	turnID := resp.Header.Get("X-Turn-Id")
	<-p.begun
	w := sv.steerWith(g.test.ID, id, turnID, `{"text":"Second."}`, http.StatusCreated)
	path := "chats/" + id + "/turns/" + turnID + "/messages"
	sv.call(g.ordinary.ID, "POST", path, `{"text":"Mine."}`, http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "POST", path+"/"+w.ID+"/now", "", http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "DELETE", path+"/"+w.ID, "", http.StatusNotFound, nil)
	sv.call(g.test.ID, "POST", path, `{"text":"  "}`, http.StatusBadRequest, nil)
	sv.call(g.test.ID, "POST", path, `{"text":"x","how":"sideways"}`, http.StatusBadRequest, nil)
	sv.stop()

	again := g.serveTools(p, registry(t), nil)
	lines, _ := again.settled(g.test.ID, id)
	wantLines(t, lines, "user: First.", "user: Second.", "assistant: Two.")
	g.with(g.test.ID, func(s *tenant.Store) {
		said, err := personWroteIn(context.Background(), s, id, "")
		if err != nil || strings.Join(said, " ") != "First. Second." {
			t.Errorf("the person wrote %v, %v", said, err)
		}
		if err := chat.Delete(s, id); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM turn_steers").Scan(&n); err != nil || n != 0 {
			t.Errorf("%d messages are left once the chat is deleted, %v", n, err)
		}
	})
}
