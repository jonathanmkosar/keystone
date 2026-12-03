package research

import (
	"net/http"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
)

// A task whose report its budget would refuse waits and asks. With "add"
// the budget is raised, the paid model writes the report, and the task did
// not stop at its budget. With "finish" it ends as it did before there was
// an ask, and with no answer in time it does the same. A task that is not
// asking refuses an answer.
func TestAResearchTaskAtItsBudgetAsksBeforeItStops(t *testing.T) {
	askPoll = 10 * time.Millisecond
	g := newRig(t, museumPages)
	g.ask = true
	g.config = func(c *Config) { c.ReportSharePercent = 10 }
	paid := onePart()
	paid.found = &seam.Usage{InputTokens: 20_000, OutputTokens: 1000}
	g.extra = adapters.Set{models.AdapterAnthropic: func(models.Model, string) (seam.Provider, error) { return paid, nil }}
	g.addModels(paidModel)
	who := g.ordinary.ID
	g.set(who, tenantsettings.Person, "chats.default_model", paidModel.Name)
	g.set(who, tenantsettings.Person, KeyBudgetAdd, "0.05")
	sv := g.serve(nil)

	asks := func(chatID, id string) Research {
		t.Helper()
		var got Research
		g.waitFor("the research task to ask at its budget", func() bool {
			got = sv.one(who, chatID, id)
			return got.BudgetAsk != nil
		})
		return got
	}

	// Add more and continue.
	chatID := sv.newChat(who)
	id := sv.start(who, chatID, StartBody{Question: museumQuestion, BudgetUSD: ptr(0.06)}).ID
	waiting := asks(chatID, id)
	if !waiting.Waiting || waiting.BudgetAsk.AddMicros != 50_000 || waiting.BudgetAsk.Why == "" || waiting.Progress != "At its budget: waiting for you" || waiting.Status != StatusRunning {
		t.Fatalf("a task asking at its budget reads %+v, its ask %+v", waiting, waiting.BudgetAsk)
	}
	if _, _, reports := paid.count(); reports != 0 {
		t.Fatalf("the report was asked for %d times before the answer", reports)
	}
	var answered Research
	sv.call(who, "POST", "chats/"+chatID+"/research/"+id+"/budget", `{"answer":"add"}`, http.StatusOK, &answered)
	if answered.BudgetAsk != nil || answered.BudgetMicros != 110_000 || answered.BudgetAddedMicros != 50_000 {
		t.Fatalf("after add the task reads %+v", answered)
	}
	got := sv.ends(who, chatID, id)
	if _, _, reports := paid.count(); got.Status != StatusDone || got.AtBudget || reports != 1 || got.SpentMicros > got.BudgetMicros || got.BudgetMicros != 110_000 {
		t.Fatalf("a task given more ended as %+v after %d report calls", got, reports)
	}
	sv.call(who, "POST", "chats/"+chatID+"/research/"+id+"/budget", `{"answer":"add"}`, http.StatusConflict, nil)
	sv.call(who, "POST", "chats/"+chatID+"/research/"+id+"/budget", `{"answer":"more"}`, http.StatusBadRequest, nil)

	// Finish with what it has: as before there was an ask.
	chatID = sv.newChat(who)
	id = sv.start(who, chatID, StartBody{Question: museumQuestion, BudgetUSD: ptr(0.06)}).ID
	asks(chatID, id)
	sv.call(who, "POST", "chats/"+chatID+"/research/"+id+"/budget", `{"answer":"finish"}`, http.StatusOK, &answered)
	got = sv.ends(who, chatID, id)
	if _, _, reports := paid.count(); got.Status != StatusDone || !got.AtBudget || reports != 1 || got.BudgetMicros != 60_000 || got.BudgetAsk != nil {
		t.Fatalf("a task told to finish ended as %+v after %d report calls in all", got, reports)
	}

	// No answer in time is finish.
	g.set(who, tenantsettings.Person, KeyBudgetAskWait, "50ms")
	chatID = sv.newChat(who)
	got = sv.ends(who, chatID, sv.start(who, chatID, StartBody{Question: museumQuestion, BudgetUSD: ptr(0.06)}).ID)
	if got.Status != StatusDone || !got.AtBudget || got.BudgetAsk != nil || got.BudgetMicros != 60_000 {
		t.Fatalf("a task nobody answered ended as %+v", got)
	}

	// A person who is not asked is not: the task ends at its budget at once.
	g.set(who, tenantsettings.Person, KeyBudgetAskWait, "30m")
	g.set(who, tenantsettings.Person, KeyBudgetAsk, "false")
	chatID = sv.newChat(who)
	got = sv.ends(who, chatID, sv.start(who, chatID, StartBody{Question: museumQuestion, BudgetUSD: ptr(0.06)}).ID)
	if got.Status != StatusDone || !got.AtBudget {
		t.Fatalf("a task of a person who is not asked ended as %+v", got)
	}
}
