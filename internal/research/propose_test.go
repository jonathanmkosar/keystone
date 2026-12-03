package research

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters/fake"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/testtenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/turn"
)

// The item's proof (P8-08): propose_research shows the card and ends the
// step, and is never run without asking.

const (
	proposedQuestion = "When is the harbour museum open this week, and which ferry stops beside it?"
	proposedReason   = "Two searches found only part of the timetable, and the opening hours need the museum's own pages."
	ordinaryAnswer   = "From what I found: the museum opens at ten, and the north ferry stops beside it."
)

// proposing is the researcher, with a chat model that proposes research.
// A chat turn's first call asks for propose_research. A call that follows
// propose_research's answer proposes again (Just answer's turn, where the
// turn refuses it), and a call that follows that refusal, or any other
// tool's answer, answers in words. Every chat call's request is kept.
type proposing struct {
	*researcher
	mu   sync.Mutex
	chat []seam.Request
}

func (p *proposing) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	q := asked(req)
	if strings.Contains(q, planWords) || strings.Contains(q, partWords) || strings.Contains(q, reportWords) {
		return p.researcher.Stream(ctx, req, emit)
	}
	p.mu.Lock()
	p.chat = append(p.chat, req)
	p.mu.Unlock()
	propose := map[string]string{"question": proposedQuestion, "reason": proposedReason}
	result, after := lastResult(req)
	switch {
	case !after:
		return ask(emit, req.Model, "call-propose", turn.ProposeResearchTool, propose)
	case strings.Contains(result, "Not run by itself"):
		return ask(emit, req.Model, "call-propose-again", turn.ProposeResearchTool, propose)
	}
	return say(emit, req.Model, ordinaryAnswer)
}

func (p *proposing) chatCalls() []seam.Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]seam.Request(nil), p.chat...)
}

// systemText is a request's standing instructions as one text.
func systemText(req seam.Request) string {
	var b strings.Builder
	for _, bl := range req.System {
		b.WriteString(bl.Text + "\n\n")
	}
	return b.String()
}

// seen copies one of the researcher's lists of requests, under its lock.
func (p *proposing) seen(list *[]seam.Request) []seam.Request {
	p.researcher.mu.Lock()
	defer p.researcher.mu.Unlock()
	return append([]seam.Request(nil), (*list)...)
}

func offered(req seam.Request, name string) bool {
	for _, d := range req.Tools {
		if d.Name == name {
			return true
		}
	}
	return false
}

// proposingServer serves the test tenant answered by a proposing model,
// with propose_research among its tools.
func proposingServer(t *testing.T) (*rig, *served, *proposing) {
	t.Helper()
	g := newRig(t, museumPages)
	g.tools = append(g.tools, turn.ProposeResearch())
	model := &proposing{researcher: museumModel()}
	return g, g.serve(model), model
}

// sendTurn sends a message and returns the turn's id once it has ended.
func (sv *served) sendTurn(tenantID, chatID, words string) string {
	sv.g.t.Helper()
	sv.send(tenantID, chatID, words)
	var turnID string
	sv.g.with(tenantID, func(s *tenant.Store) {
		if err := s.DB().QueryRow("SELECT id FROM turns WHERE chat_id = ? ORDER BY seq DESC LIMIT 1", chatID).Scan(&turnID); err != nil {
			sv.g.t.Fatal(err)
		}
	})
	return turnID
}

func TestProposeResearchShowsTheCardAndEndsTheStep(t *testing.T) {
	g, sv, model := proposingServer(t)
	chatID := sv.newChat(g.test.ID)
	turnID := sv.sendTurn(g.test.ID, chatID, museumQuestion)

	// The step ends with the card: the model was called once, and the
	// turn's reply is the card's message, after the call and its answer.
	msgs := sv.messages(g.test.ID, chatID)
	if len(msgs) != 4 || text(msgs[0]) != museumQuestion || text(msgs[3]) != turn.ProposedCardText {
		t.Fatalf("the chat holds %d messages, the last %q", len(msgs), text(msgs[len(msgs)-1]))
	}
	calls := model.chatCalls()
	if len(calls) != 1 {
		t.Fatalf("the chat model was called %d times, want once: the step ends with the card", len(calls))
	}
	// The call was offered the tool, and told when to use it, right after
	// the paragraph on asking when unsure.
	sys := systemText(calls[0])
	ask, propose := strings.Index(sys, "When a step fails twice"), strings.Index(sys, "call propose_research with the question")
	if !offered(calls[0], turn.ProposeResearchTool) || propose < 0 || ask < 0 || propose < ask {
		t.Errorf("the call was offered propose_research %v, with the instruction at %d after asking at %d", offered(calls[0], turn.ProposeResearchTool), propose, ask)
	}
	var results []seam.Block
	for _, b := range msgs[2].Blocks {
		if b.Type == seam.BlockToolResult {
			results = append(results, b)
		}
	}
	if len(results) != 1 || !strings.Contains(seam.Text(seam.Message{Blocks: results[0].Content}), "Not run by itself") {
		t.Errorf("the call was answered %+v", results)
	}

	// The card: a task made for it, with no verdict, listed first among the
	// chat's offers as proposed, in place of the card's message.
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Offers) != 1 || len(listed.Research) != 1 {
		t.Fatalf("offers %+v and tasks %d", listed.Offers, len(listed.Research))
	}
	o, task := listed.Offers[0], listed.Research[0]
	if !o.Proposed || o.Offer != turn.OfferCard || o.TurnID != turnID || o.ResearchID != task.ID || o.ReplyMessageID != msgs[3].ID || o.UserMessageID != msgs[0].ID || o.VerdictID != "" {
		t.Errorf("the offer %+v for task %s", o, task.ID)
	}
	task = sv.ready(g.test.ID, chatID, task.ID)
	if task.Question != proposedQuestion || task.Card.State != CardWaiting || task.Card.Offer != turn.OfferCard || len(task.Plan) != 2 || task.BudgetMicros != 5_000_000 {
		t.Errorf("the card's task %+v", task)
	}
	if !strings.Contains(task.Card.Why, "Proposed by the agent") || !strings.Contains(task.Card.Why, proposedReason) {
		t.Errorf("the card says why: %q", task.Card.Why)
	}

	// Nothing beyond the plan starts while the card waits, and no approval
	// card was written: the research card is the asking.
	time.Sleep(300 * time.Millisecond)
	if got := sv.one(g.test.ID, chatID, task.ID); len(got.Parts) != 0 || got.Card.State != CardWaiting {
		t.Fatalf("a waiting proposed card started: %+v", got)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM tool_approvals WHERE turn_id = ?", turnID).Scan(&n); err != nil || n != 0 {
			t.Errorf("the turn wrote %d approvals: %v", n, err)
		}
		// The call is in the audit log, as not run.
		entries, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindTool})
		if err != nil {
			t.Fatal(err)
		}
		var outcomes []string
		for _, e := range entries {
			if e.Action == turn.ProposeResearchTool {
				outcomes = append(outcomes, string(e.Outcome))
			}
		}
		if len(outcomes) != 2 || outcomes[1] != string(audit.OutcomeRefused) {
			t.Errorf("the audit log holds the call as %v", outcomes)
		}
	})
	// Neither the plan's turn, in the task's own chat, nor its parts were
	// offered the tool.
	for _, req := range model.seen(&model.plans) {
		if offered(req, turn.ProposeResearchTool) {
			t.Errorf("the plan's call was offered propose_research")
		}
	}

	// Start research starts the task with that plan.
	var started Research
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", "", http.StatusOK, &started)
	done := sv.ends(g.test.ID, chatID, task.ID)
	if done.Status != StatusDone || len(done.Parts) != 2 || done.Card.State != CardStarted {
		t.Fatalf("the started task ended as %+v", done)
	}
	for _, req := range model.seen(&model.parts) {
		if offered(req, turn.ProposeResearchTool) {
			t.Errorf("a part's call was offered propose_research")
		}
	}
	if got := sv.offers(g.test.ID, chatID).Offers; len(got) != 1 || got[0].Answer != turn.AnswerStarted {
		t.Errorf("after Start research the offers read %+v", got)
	}
}

// Just answer: the task ends unstarted and the reply goes on from the
// tool's answer, as a branch beside the card; in that turn research is not
// proposed again.
func TestJustAnswerOnAProposedCard(t *testing.T) {
	g, sv, model := proposingServer(t)
	chatID := sv.newChat(g.test.ID)
	sv.sendTurn(g.test.ID, chatID, museumQuestion)
	task := sv.ready(g.test.ID, chatID, sv.offers(g.test.ID, chatID).Research[0].ID)

	var reply AnswerReply
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/answer", "", http.StatusOK, &reply)
	if reply.Turn == nil || reply.Research.Card.State != CardAnswered || reply.Research.Status != StatusStopped {
		t.Fatalf("Just answer gave %+v", reply)
	}
	g.waitFor("the answer", func() bool {
		var tt turn.Turn
		sv.call(g.test.ID, "GET", "chats/"+chatID+"/turns/"+reply.Turn.ID, "", http.StatusOK, &tt)
		return tt.Status == turn.StatusDone
	})
	msgs := sv.messages(g.test.ID, chatID)
	if last := text(msgs[len(msgs)-1]); last != ordinaryAnswer {
		t.Fatalf("after Just answer the chat reads %d messages, the last %q", len(msgs), last)
	}
	// The answer's turn proposed again and was refused, with no second card.
	calls := model.chatCalls()
	if len(calls) != 3 {
		t.Fatalf("the chat model was called %d times, want 3", len(calls))
	}
	if refused, _ := lastResult(calls[2]); !strings.Contains(refused, "Just answer on the research card") {
		t.Errorf("a second proposal in the answer's turn was answered %q", refused)
	}
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Research) != 1 || len(listed.Offers) != 1 || listed.Offers[0].Answer != turn.AnswerAnswered {
		t.Errorf("after Just answer: %d tasks and offers %+v", len(listed.Research), listed.Offers)
	}
	if got := sv.one(g.test.ID, chatID, task.ID); len(got.Parts) != 0 || got.NoteMessageID != 0 {
		t.Errorf("the answered task %+v", got)
	}
}

// Whatever the person's policy, propose_research asks with the card: the
// policy route refuses always, and always forced into the table still only
// shows the card. Never leaves it out, and a call to it is refused.
func TestProposeResearchAlwaysAsks(t *testing.T) {
	g, sv, model := proposingServer(t)
	resp := sv.request(g.test.ID, "PUT", "tools/"+turn.ProposeResearchTool+"/policy", `{"policy":"always"}`)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "always asks") {
		t.Errorf("setting always answered %d: %s", resp.StatusCode, raw)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		if _, err := s.DB().Exec("INSERT INTO tool_policies (tool, policy, updated_at) VALUES (?, 'always', '2026-11-29T12:00:00.000000000Z')", turn.ProposeResearchTool); err != nil {
			t.Fatal(err)
		}
	})
	chatID := sv.newChat(g.test.ID)
	sv.sendTurn(g.test.ID, chatID, museumQuestion)
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Research) != 1 || listed.Research[0].Card == nil || listed.Research[0].Card.State != CardWaiting {
		t.Fatalf("under always the call gave %+v", listed.Research)
	}
	task := sv.ready(g.test.ID, chatID, listed.Research[0].ID)
	time.Sleep(300 * time.Millisecond)
	if got := sv.one(g.test.ID, chatID, task.ID); len(got.Parts) != 0 {
		t.Fatalf("under always research started without an answer: %+v", got)
	}
	if n := len(model.chatCalls()); n != 1 {
		t.Errorf("under always the chat model was called %d times", n)
	}

	// Never: not offered, and a call made anyway is refused, with no card.
	sv.call(g.test.ID, "PUT", "tools/"+turn.ProposeResearchTool+"/policy", `{"policy":"never"}`, http.StatusOK, nil)
	other := sv.newChat(g.test.ID)
	sv.sendTurn(g.test.ID, other, museumQuestion)
	calls := model.chatCalls()
	if len(calls) != 3 || offered(calls[1], turn.ProposeResearchTool) || strings.Contains(systemText(calls[1]), "call propose_research") {
		t.Fatalf("under never: %d calls, the first offered it %v", len(calls), len(calls) > 1 && offered(calls[1], turn.ProposeResearchTool))
	}
	if refused, _ := lastResult(calls[2]); !strings.Contains(refused, "never") {
		t.Errorf("a call under never was answered %q", refused)
	}
	if got := sv.offers(g.test.ID, other); len(got.Research) != 0 || len(got.Offers) != 0 {
		t.Errorf("under never a card was made: %+v", got)
	}
	if last := sv.messages(g.test.ID, other); text(last[len(last)-1]) != ordinaryAnswer {
		t.Errorf("under never the reply is %q", text(last[len(last)-1]))
	}
}

// The test tenant's recorded exchange (fixtures/test-tenant/turns/
// research-proposed.json): the recorded agent proposes research, the card
// is made with the recorded plan, and Just answer gives the recorded answer
// as a branch beside the card.
func TestARecordedProposal(t *testing.T) {
	g := newRig(t, museumPages)
	g.tools = append(g.tools, turn.ProposeResearch())
	recorded, err := testtenant.Provider(g.fx, fake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sv := g.serve(recorded)
	chatID := sv.newChat(g.test.ID)
	sv.sendTurn(g.test.ID, chatID, "Please compare the ferry timetables of every harbour on the north coast over the last ten years.")
	msgs := sv.messages(g.test.ID, chatID)
	if len(msgs) != 4 || text(msgs[3]) != turn.ProposedCardText {
		t.Fatalf("the chat holds %d messages, the last %q", len(msgs), text(msgs[len(msgs)-1]))
	}
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Offers) != 1 || !listed.Offers[0].Proposed || len(listed.Research) != 1 {
		t.Fatalf("offers %+v", listed.Offers)
	}
	task := sv.ready(g.test.ID, chatID, listed.Research[0].ID)
	if len(task.Plan) != 2 || !strings.Contains(task.Card.Why, "Each harbour keeps its own timetables") || !strings.HasPrefix(task.Question, "How have the ferry timetables") {
		t.Errorf("the recorded card %+v, plan %+v", task.Card, task.Plan)
	}
	var reply AnswerReply
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/answer", "", http.StatusOK, &reply)
	if reply.Turn == nil {
		t.Fatalf("Just answer sent no turn: %+v", reply)
	}
	g.waitFor("the answer", func() bool {
		var tt turn.Turn
		sv.call(g.test.ID, "GET", "chats/"+chatID+"/turns/"+reply.Turn.ID, "", http.StatusOK, &tt)
		return tt.Status == turn.StatusDone
	})
	msgs = sv.messages(g.test.ID, chatID)
	if last := text(msgs[len(msgs)-1]); len(msgs) != 4 || !strings.HasPrefix(last, "Without research, from what I have") {
		t.Errorf("after Just answer the chat reads %d messages, the last %q", len(msgs), last)
	}
}

// The registry never runs propose_research: with no approval it is refused,
// and its function is never called.
func TestTheRegistryRefusesProposeResearch(t *testing.T) {
	g := newRig(t, museumPages)
	reg := tools.New()
	if err := turn.AddProposeResearchTool(reg); err != nil {
		t.Fatal(err)
	}
	info := reg.List()
	if len(info) != 1 || info[0].ReadOnly || !info[0].Inside {
		t.Fatalf("propose_research is listed as %+v", info)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		input, _ := json.Marshal(map[string]string{"question": proposedQuestion, "reason": proposedReason})
		res := reg.Run(context.Background(), tools.Call{Store: s, RequestID: "req-propose", Actor: api.ActorPerson, ID: "call-1", Name: turn.ProposeResearchTool, Input: input})
		if res.Status != tools.StatusRefused || res.Ran {
			t.Errorf("run with no approval: %+v", res)
		}
	})
}
