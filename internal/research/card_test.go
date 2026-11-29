package research

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters/fake"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/testtenant"
	"github.com/jonathanmkosar/keystone/internal/turn"
)

// The messages fixtures/test-tenant/turns/research-suggested.json sorts as
// research: one sure enough for the card, one not.
const (
	cardQuestion   = "Please write me a report on how the tide mills of the north coast compare."
	actionQuestion = "So how did the old tide mills on the north coast work?"
)

// recordedOnAuto serves the test tenant on its recorded ladder, answered by
// its recorded turns and verdicts alone (the shipped fixtures).
func recordedOnAuto(t *testing.T) (*rig, *served) {
	t.Helper()
	g := newRig(t, museumPages)
	g.set(g.test.ID, tenantsettings.Admin, router.KeyLadder, turn.TestSmallModel+", "+turn.TestMiddleModel+", "+turn.TestLargeModel)
	g.set(g.test.ID, tenantsettings.Admin, router.KeyDecisionModel, turn.TestDecisionModel)
	recorded, err := testtenant.Provider(g.fx, fake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return g, g.serve(recorded)
}

// offers reads a chat's research and the research offered on its turns.
func (sv *served) offers(tenantID, chatID string) ListReply {
	sv.g.t.Helper()
	var got ListReply
	sv.call(tenantID, "GET", "chats/"+chatID+"/research", "", http.StatusOK, &got)
	return got
}

// ready waits for a card's plan to be made, and returns its task.
func (sv *served) ready(tenantID, chatID, id string) Research {
	sv.g.t.Helper()
	var got Research
	sv.g.waitFor("the card's plan", func() bool {
		got = sv.one(tenantID, chatID, id)
		return got.Card != nil && got.Card.Ready
	})
	return got
}

// verdictOf is the verdict of the newest turn of a chat.
func (sv *served) verdictOf(tenantID, chatID string) turn.Verdict {
	sv.g.t.Helper()
	var v turn.Verdict
	sv.g.with(tenantID, func(s *tenant.Store) {
		var turnID string
		if err := s.DB().QueryRow(`SELECT t.id FROM turns t JOIN router_verdicts v ON v.turn_id = t.id WHERE t.chat_id = ?
			ORDER BY v.created_at DESC, v.rowid DESC LIMIT 1`, chatID).Scan(&turnID); err != nil {
			sv.g.t.Fatal(err)
		}
		all, err := turn.Verdicts(context.Background(), s, turn.VerdictFilter{TurnID: turnID})
		if err != nil || len(all) == 0 {
			sv.g.t.Fatalf("the verdict of turn %s: %v, %d", turnID, err, len(all))
		}
		v = all[len(all)-1]
	})
	return v
}

// The card (the spec's proof): a message the decision model sorts as
// research with enough confidence shows the card, with a real plan and the
// budget, in place of any reply; nothing beyond the plan starts while it
// waits; Start research starts the task with that plan; and the verdict
// keeps the kind and the answer.
func TestAMessageSortedAsResearchShowsTheCardFirst(t *testing.T) {
	g, sv := recordedOnAuto(t)
	chatID := sv.newChat(g.test.ID)
	sv.send(g.test.ID, chatID, cardQuestion)

	msgs := sv.messages(g.test.ID, chatID)
	if len(msgs) != 2 || text(msgs[0]) != cardQuestion || text(msgs[1]) != turn.CardText {
		t.Fatalf("the chat holds %d messages, the last %q", len(msgs), text(msgs[len(msgs)-1]))
	}
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Offers) != 1 || len(listed.Research) != 1 {
		t.Fatalf("offers %+v and tasks %d", listed.Offers, len(listed.Research))
	}
	o, task := listed.Offers[0], listed.Research[0]
	if o.Offer != turn.OfferCard || o.Probability != 0.86 || o.ResearchID != task.ID || o.ReplyMessageID != msgs[1].ID || o.UserMessageID != msgs[0].ID {
		t.Errorf("the offer %+v for task %s", o, task.ID)
	}
	if task.Card == nil || task.Card.State != CardWaiting || task.Card.Offer != turn.OfferCard || task.Question != cardQuestion {
		t.Fatalf("the task %+v", task)
	}

	task = sv.ready(g.test.ID, chatID, task.ID)
	if len(task.Plan) != 2 || task.Plan[0].Title != "Opening hours" || task.BudgetMicros != 3_000_000 {
		t.Errorf("the card's plan %+v and budget %d", task.Plan, task.BudgetMicros)
	}
	if task.Card.Minutes < 1 || !strings.Contains(task.Card.Why, "86%") || task.Progress != "Waiting for your answer" {
		t.Errorf("the card says %+v, %q", task.Card, task.Progress)
	}
	// Nothing beyond the plan starts while the card waits, and it holds no
	// place among the tasks under way.
	time.Sleep(300 * time.Millisecond)
	task = sv.one(g.test.ID, chatID, task.ID)
	if len(task.Parts) != 0 || !task.Card.Ready || task.Status != StatusRunning {
		t.Fatalf("a waiting card started: %+v", task)
	}
	var terms Terms
	sv.call(g.test.ID, "GET", "research", "", http.StatusOK, &terms)
	if terms.Open != 0 {
		t.Errorf("a waiting card counts as %d open", terms.Open)
	}
	v := sv.verdictOf(g.test.ID, chatID)
	if v.Kind != router.KindResearch || v.KindProbability != 0.86 || v.ResearchOffer != turn.OfferCard || v.ResearchID != task.ID || v.ResearchAnswer != "" {
		t.Errorf("the verdict %+v", v)
	}

	// Start research: the task goes on with that plan.
	var started Research
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", "", http.StatusOK, &started)
	if started.Card.State != CardStarted || started.Card.Ready {
		t.Errorf("started %+v", started.Card)
	}
	ended := sv.ends(g.test.ID, chatID, task.ID)
	if len(ended.Parts) != 2 || ended.Parts[0].Title != task.Plan[0].Title || ended.Parts[1].Title != task.Plan[1].Title {
		t.Errorf("the task ran parts %+v for the plan %+v", ended.Parts, task.Plan)
	}
	if v := sv.verdictOf(g.test.ID, chatID); v.ResearchAnswer != turn.AnswerStarted {
		t.Errorf("the verdict keeps the answer %q", v.ResearchAnswer)
	}
	// A card answered once is not answered again.
	resp := sv.request(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/answer", "")
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("a second answer gave %d", resp.StatusCode)
	}
	// Another person reaches none of it.
	for _, path := range []string{"chats/" + chatID + "/research", "chats/" + chatID + "/research/" + task.ID + "/start", "chats/" + chatID + "/research/" + task.ID + "/answer"} {
		method := "POST"
		if strings.HasSuffix(path, "/research") {
			method = "GET"
		}
		resp := sv.request(g.ordinary.ID, method, path, "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("another person's %s %s gave %d", method, path, resp.StatusCode)
		}
	}
}

// Edit plan starts the task with the edited parts, and the verdict says so;
// a plan with no parts, or too many, is refused.
func TestEditPlanStartsWithTheEditedParts(t *testing.T) {
	g, sv := recordedOnAuto(t)
	chatID := sv.newChat(g.test.ID)
	resp := sv.request(g.test.ID, "POST", "chats/"+chatID+"/research/cards", `{"turn_id":"nothing"}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a card for a turn that offered none gave %d", resp.StatusCode)
	}
	sv.send(g.test.ID, chatID, cardQuestion)
	task := sv.ready(g.test.ID, chatID, sv.offers(g.test.ID, chatID).Research[0].ID)

	for _, bad := range []string{`{"plan":[{"title":" ","task":""}]}`, `{"plan":[{"task":"a"},{"task":"b"},{"task":"c"},{"task":"d"},{"task":"e"}]}`} {
		resp := sv.request(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", bad)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("the plan %s gave %d", bad, resp.StatusCode)
		}
	}
	edited := []PlanPart{{Title: "Mill sites", Task: "Find where the tide mills of the north coast stood."}}
	raw, _ := json.Marshal(CardStartBody{Plan: edited})
	var started Research
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", string(raw), http.StatusOK, &started)
	if started.Card.State != CardEdited || len(started.Plan) != 1 || started.Plan[0] != edited[0] {
		t.Fatalf("started %+v with %+v", started.Card, started.Plan)
	}
	got := sv.ends(g.test.ID, chatID, task.ID)
	if len(got.Parts) != 1 || got.Parts[0].Title != "Mill sites" {
		t.Errorf("the edited task ran %+v", got.Parts)
	}
	if v := sv.verdictOf(g.test.ID, chatID); v.ResearchAnswer != turn.AnswerEdited {
		t.Errorf("the verdict keeps %q", v.ResearchAnswer)
	}
}

// Just answer: the task ends unstarted with no note, and the message is
// answered as an ordinary turn, a branch beside the card, which asks no
// kind.
func TestJustAnswerAnswersTheMessage(t *testing.T) {
	g, sv := recordedOnAuto(t)
	chatID := sv.newChat(g.test.ID)
	sv.send(g.test.ID, chatID, cardQuestion)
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
	if len(msgs) != 2 || text(msgs[0]) != cardQuestion || text(msgs[1]) == turn.CardText || !strings.Contains(text(msgs[1]), "fake provider") {
		t.Fatalf("after Just answer the chat reads %d messages, the last %q", len(msgs), text(msgs[len(msgs)-1]))
	}
	if v := sv.verdictOf(g.test.ID, chatID); v.Kind != "" || v.ResearchOffer != "" {
		t.Errorf("the answer's own turn was asked its kind: %+v", v)
	}
	time.Sleep(300 * time.Millisecond)
	got := sv.one(g.test.ID, chatID, task.ID)
	if got.NoteMessageID != 0 || len(got.Parts) != 0 || got.Card.State != CardAnswered {
		t.Errorf("the answered task %+v", got)
	}
	if n := len(sv.messages(g.test.ID, chatID)); n != 2 {
		t.Errorf("a note was written: %d messages", n)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		var answer string
		if err := s.DB().QueryRow("SELECT research_answer FROM router_verdicts WHERE id = ?", task.Card.VerdictID).Scan(&answer); err != nil || answer != turn.AnswerAnswered {
			t.Errorf("the card's verdict keeps %q, %v", answer, err)
		}
	})
}

// Before its plan is made a card cannot start, and Just answer stops the
// plan, ends the task with no note and answers the message.
func TestACardBeforeItsPlan(t *testing.T) {
	g := newRig(t, museumPages)
	g.set(g.test.ID, tenantsettings.Admin, router.KeyLadder, turn.TestSmallModel+", "+turn.TestMiddleModel+", "+turn.TestLargeModel)
	g.set(g.test.ID, tenantsettings.Admin, router.KeyDecisionModel, turn.TestDecisionModel)
	verdicts, err := testtenant.Provider(g.fx, fake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := museumModel()
	var held atomic.Int32
	m.block = func(ctx context.Context, step, _ string) error {
		if step == "plan" {
			return untilCancelled(ctx, &held)
		}
		return nil
	}
	sv := g.serve(decidingResearcher{researcher: m, verdicts: verdicts})
	chatID := sv.newChat(g.test.ID)
	sv.send(g.test.ID, chatID, cardQuestion)
	task := sv.offers(g.test.ID, chatID).Research[0]
	g.waitFor("the plan to be asked", func() bool { return held.Load() == 1 })

	resp := sv.request(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", "")
	var refused api.ErrorBody
	json.NewDecoder(resp.Body).Decode(&refused)
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict || refused.Code != "plan_not_ready" {
		t.Errorf("a start before the plan gave %d %q", resp.StatusCode, refused.Code)
	}
	if got := sv.one(g.test.ID, chatID, task.ID); got.Progress != "Making the plan" || got.Card.Ready {
		t.Errorf("while planning the card reads %q, %+v", got.Progress, got.Card)
	}

	var reply AnswerReply
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/answer", "", http.StatusOK, &reply)
	if reply.Turn == nil {
		t.Fatal("Just answer sent no turn")
	}
	g.waitFor("the plan's turn to stop and the answer to end", func() bool {
		var tt turn.Turn
		sv.call(g.test.ID, "GET", "chats/"+chatID+"/turns/"+reply.Turn.ID, "", http.StatusOK, &tt)
		got := sv.one(g.test.ID, chatID, task.ID)
		return tt.Status == turn.StatusDone && got.Status == StatusStopped
	})
	time.Sleep(300 * time.Millisecond)
	got := sv.one(g.test.ID, chatID, task.ID)
	if got.NoteMessageID != 0 || got.Card.State != CardAnswered || len(got.Parts) != 0 {
		t.Errorf("the task answered while planning: %+v", got)
	}
	if plans, parts, reports := m.count(); plans != 1 || parts != 0 || reports != 0 {
		t.Errorf("calls: %d plans, %d parts, %d reports", plans, parts, reports)
	}
	if msgs := sv.messages(g.test.ID, chatID); len(msgs) != 2 || text(msgs[1]) != "Nothing to add." {
		t.Errorf("the chat reads %d messages", len(msgs))
	}
}

// With less confidence the reply is written and carries "Research this
// instead", which opens the card once; research.suggest off, no card and no
// kind asked; a research task's own chat is never offered research.
func TestResearchThisInsteadAndTheSwitch(t *testing.T) {
	g, sv := recordedOnAuto(t)
	chatID := sv.newChat(g.test.ID)
	sv.send(g.test.ID, chatID, actionQuestion)
	msgs := sv.messages(g.test.ID, chatID)
	if len(msgs) != 2 || text(msgs[1]) == turn.CardText {
		t.Fatalf("the unsure message was not answered: %d messages", len(msgs))
	}
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Offers) != 1 || listed.Offers[0].Offer != turn.OfferAction || listed.Offers[0].ResearchID != "" || len(listed.Research) != 0 {
		t.Fatalf("offers %+v, tasks %d", listed.Offers, len(listed.Research))
	}
	body := `{"turn_id":"` + listed.Offers[0].TurnID + `"}`
	var opened, again Research
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/cards", body, http.StatusCreated, &opened)
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/cards", body, http.StatusOK, &again)
	if opened.Card == nil || opened.Card.Offer != turn.OfferAction || opened.Question != actionQuestion || again.ID != opened.ID {
		t.Fatalf("opened %+v, then %s", opened.Card, again.ID)
	}
	if o := sv.offers(g.test.ID, chatID).Offers[0]; o.ResearchID != opened.ID {
		t.Errorf("the offer does not name its task: %+v", o)
	}
	ready := sv.ready(g.test.ID, chatID, opened.ID)
	if !strings.Contains(ready.Card.Why, "Research this instead") {
		t.Errorf("why: %q", ready.Card.Why)
	}
	var answered AnswerReply
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+opened.ID+"/answer", "", http.StatusOK, &answered)
	if answered.Turn != nil {
		t.Errorf("Just answer on a card below a reply sent a turn")
	}

	// A research task's own chat is never offered research.
	sv.send(g.test.ID, opened.WorkChatID, cardQuestion)
	if work := sv.messages(g.test.ID, opened.WorkChatID); text(work[len(work)-1]) == turn.CardText {
		t.Error("a research task's own chat was shown the card")
	}

	// Switched off: no card, and the kind is not asked.
	g.set(g.test.ID, tenantsettings.Person, turn.KeyResearchSuggest, "false")
	off := sv.newChat(g.test.ID)
	sv.send(g.test.ID, off, cardQuestion)
	if m := sv.messages(g.test.ID, off); len(m) != 2 || text(m[1]) == turn.CardText {
		t.Errorf("with suggestions off the chat reads %d messages", len(m))
	}
	if v := sv.verdictOf(g.test.ID, off); v.Kind != "" || v.ResearchOffer != "" {
		t.Errorf("with suggestions off the verdict %+v", v)
	}
	if l := sv.offers(g.test.ID, off); len(l.Offers) != 0 || len(l.Research) != 0 {
		t.Errorf("with suggestions off: %+v", l)
	}
}
