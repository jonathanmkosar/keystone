package research

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/adapters/fake"
	"github.com/jonathanmkosar/keystone/internal/artifacts"
	"github.com/jonathanmkosar/keystone/internal/contextbuild"
	"github.com/jonathanmkosar/keystone/internal/research/cite"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/testtenant"
	"github.com/jonathanmkosar/keystone/internal/tools/web"
	"github.com/jonathanmkosar/keystone/internal/turn"
)

// The messages fixtures/test-tenant/turns/research-follow-up.json sorts, in a
// chat with a report: as extend, sure enough for the card; as extend, not
// sure enough; and as answer.
const (
	reportQuestion = "When is the harbour museum open this week, and what is on show?"
	extendQuestion = "So when does the harbour museum close in the evening?"
	unsureQuestion = "Is the harbour museum ever open late?"
	answerQuestion = "Which day of the week is the harbour museum shut?"
	closingQuery   = "harbour museum closing time"
)

// followPages are the stand-in's pages: the museum's, and what the pass
// that extends the report finds, one page the report cites and one new.
func followPages() map[string][]web.Result {
	pages := map[string][]web.Result{closingQuery: {
		{Title: "Harbour Museum: opening hours", URL: "https://museum.example/hours", Content: "Open from ten in the morning to five in the evening, Tuesday to Sunday."},
		{Title: "Harbour café evenings", URL: "https://cafe.example/evenings", Content: "The café beside the museum stays open until seven on Thursdays."},
	}}
	for q, r := range museumPages {
		pages[q] = r
	}
	return pages
}

// withReport serves the test tenant on its recorded ladder, answered by its
// recorded turns and verdicts alone, and gives a chat with a finished report,
// started with the Research switch, and its artifact's first version.
func withReport(t *testing.T) (*rig, *served, string, Research, string) {
	t.Helper()
	g := newRig(t, followPages())
	g.set(g.test.ID, tenantsettings.Admin, router.KeyLadder, turn.TestSmallModel+", "+turn.TestMiddleModel+", "+turn.TestLargeModel)
	g.set(g.test.ID, tenantsettings.Admin, router.KeyDecisionModel, turn.TestDecisionModel)
	recorded, err := testtenant.Provider(g.fx, fake.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sv := g.serve(recorded)
	chatID := sv.newChat(g.test.ID)
	report := sv.ends(g.test.ID, chatID, sv.start(g.test.ID, chatID, StartBody{Question: reportQuestion}).ID)
	if report.Status != StatusDone || report.ArtifactID == "" || report.ArtifactChatID != chatID {
		t.Fatalf("the report ended as %+v", report)
	}
	return g, sv, chatID, report, sv.content(g.test.ID, report.ArtifactID, 1)
}

// content is one version of an artifact.
func (sv *served) content(tenantID, id string, version int) string {
	sv.g.t.Helper()
	var text string
	sv.g.with(tenantID, func(s *tenant.Store) {
		_, c, err := artifacts.Content(context.Background(), s, id, version)
		if err != nil {
			sv.g.t.Fatalf("version %d of artifact %s: %v", version, id, err)
		}
		text = c
	})
	return text
}

// The spec's proof for follow-ups: after a report, a follow-up the model
// sorts as extend shows the card for a small pass, which gives a new version
// of the same artifact, with the change noted and sources numbered across
// versions.
func TestAFollowUpSortedAsExtendGivesANewVersionOfTheReport(t *testing.T) {
	g, sv, chatID, report, first := withReport(t)
	base := splitReport(first)
	if len(base.sources) == 0 || base.last < 1 {
		t.Fatalf("the report cites nothing to number after:\n%s", first)
	}

	sv.send(g.test.ID, chatID, extendQuestion)
	msgs := sv.messages(g.test.ID, chatID)
	if text(msgs[len(msgs)-1]) != turn.ExtendCardText {
		t.Fatalf("the follow-up was answered %q", text(msgs[len(msgs)-1]))
	}
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Offers) != 1 || len(listed.Research) != 2 {
		t.Fatalf("offers %+v and %d tasks", listed.Offers, len(listed.Research))
	}
	o, task := listed.Offers[0], listed.Research[1]
	if o.Offer != turn.OfferCard || o.Kind != router.KindExtend || o.Probability != 0.82 || o.ResearchID != task.ID {
		t.Errorf("the offer %+v for task %s", o, task.ID)
	}
	if v := sv.verdictOf(g.test.ID, chatID); v.Kind != router.KindExtend || v.ResearchOffer != turn.OfferCard || v.ResearchID != task.ID {
		t.Errorf("the verdict %+v", v)
	}

	task = sv.ready(g.test.ID, chatID, task.ID)
	x := task.Card.Extends
	if x == nil || x.ArtifactID != report.ArtifactID || x.Version != 1 || x.ResearchID != report.ID || x.Parts != 2 {
		t.Fatalf("the card extends %+v", x)
	}
	if task.BudgetMicros != 1_000_000 || len(task.Plan) != 1 || task.Plan[0].Title != "Closing time" || task.Question != extendQuestion {
		t.Errorf("the card's plan %+v, budget %d, question %q", task.Plan, task.BudgetMicros, task.Question)
	}
	if !strings.Contains(task.Card.Why, "82%") || !strings.Contains(task.Card.Why, "new version") {
		t.Errorf("why: %q", task.Card.Why)
	}
	// Edit plan holds to research.extend_parts.
	resp := sv.request(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", `{"plan":[{"task":"a"},{"task":"b"},{"task":"c"}]}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("three parts for an extension gave %d", resp.StatusCode)
	}

	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+task.ID+"/start", "", http.StatusOK, nil)
	done := sv.ends(g.test.ID, chatID, task.ID)
	if done.Status != StatusDone || done.ArtifactID != report.ArtifactID || done.ArtifactChatID != chatID || len(done.Parts) != 1 {
		t.Fatalf("the extension ended as %+v", done)
	}

	// The same artifact, a second version; the first as it was.
	var a artifacts.Artifact
	var requestID, versionRequest string
	g.with(g.test.ID, func(s *tenant.Store) {
		var err error
		if a, err = artifacts.Get(context.Background(), s, report.ArtifactID); err != nil {
			t.Fatal(err)
		}
		if all, _ := artifacts.List(context.Background(), s, chatID); len(all) != 1 {
			t.Errorf("the chat has %d artifacts", len(all))
		}
		if err := s.DB().QueryRow("SELECT request_id FROM research WHERE id = ?", task.ID).Scan(&requestID); err != nil {
			t.Fatal(err)
		}
		if err := s.DB().QueryRow("SELECT request_id FROM artifact_versions WHERE artifact_id = ? AND version = 2", a.ID).Scan(&versionRequest); err != nil {
			t.Fatal(err)
		}
	})
	if a.Latest != 2 || versionRequest != requestID {
		t.Fatalf("the report's newest version is %d, written for %q, not the extension's %q", a.Latest, versionRequest, requestID)
	}
	if again := sv.content(g.test.ID, a.ID, 1); again != first {
		t.Error("the first version changed")
	}
	second := sv.content(g.test.ID, a.ID, 2)
	now := splitReport(second)

	// The old text stands, and the new section follows it.
	if !strings.HasPrefix(now.body, base.body) || !strings.Contains(now.body, "## Closing time") {
		t.Fatalf("the new version does not build on the old:\n%s", second)
	}
	added := strings.TrimSpace(strings.TrimPrefix(now.body, base.body))
	// Numbered across versions: the report's source keeps its number, the
	// new one is the next, and the invented one is gone.
	next := base.last + 1
	if !strings.Contains(added, "five in the evening [1]") || !strings.Contains(added, "Thursdays ["+itoa(next)+"]") || strings.Contains(added, "[9]") {
		t.Errorf("the new section's citations:\n%s", added)
	}
	if len(now.sources) != len(base.sources)+1 {
		t.Fatalf("the sources went from %d to %d", len(base.sources), len(now.sources))
	}
	for i, b := range base.sources {
		if now.sources[i].line != b.line {
			t.Errorf("source %d changed from %q to %q", i+1, b.line, now.sources[i].line)
		}
	}
	if last := now.sources[len(now.sources)-1].src; last.N != next || last.URL != "https://cafe.example/evenings" {
		t.Errorf("the new source %+v", last)
	}
	listedN := map[int]bool{}
	for _, s := range now.sources {
		listedN[s.src.N] = true
	}
	for _, n := range cite.Numbers(now.body) {
		if !listedN[n] {
			t.Errorf("[%d] names no listed source", n)
		}
	}
	// The change is noted, and the old notes stay.
	if len(now.about) < len(base.about)+2 {
		t.Fatalf("about: %q", now.about)
	}
	for i, l := range base.about {
		if now.about[i] != l {
			t.Errorf("an old line about the report changed: %q", now.about[i])
		}
	}
	change := now.about[len(base.about)]
	for _, want := range []string{"Extended on", extendQuestion, "“Closing time”", "version 1", "1 new source, numbered " + itoa(next)} {
		if !strings.Contains(change, want) {
			t.Errorf("the change line lacks %q: %q", want, change)
		}
	}
	if !strings.Contains(strings.Join(now.about, "\n"), "In that pass, 2 citations named no source") {
		t.Errorf("the dropped citations are not counted: %q", now.about)
	}
	// The task keeps every source the report now cites, and the note says so.
	if len(done.Sources) != len(now.sources) || done.Dropped != 2 {
		t.Errorf("the task keeps %d sources and %d dropped", len(done.Sources), done.Dropped)
	}
	msgs = sv.messages(g.test.ID, chatID)
	note := text(msgs[len(msgs)-1])
	if msgs[len(msgs)-1].ID != done.NoteMessageID || !strings.Contains(note, "brought up to date") || !strings.Contains(note, "1 source new to the report") {
		t.Errorf("the note reads %q", note)
	}

	// The chat's report is now the new version, and the next follow-up is
	// answered from it.
	var rep turn.ChatReport
	var ok bool
	g.with(g.test.ID, func(s *tenant.Store) { rep, ok = sv.research.ReportOf(context.Background(), s, chatID) })
	if !ok || rep.ResearchID != task.ID || rep.Version != 2 || rep.Content != second {
		t.Errorf("the chat's report is %s v%d, %v", rep.ResearchID, rep.Version, ok)
	}
}

// After a report, a follow-up sorted as answer is answered as an ordinary
// turn, with the report in its context; a chat with no report is never
// offered to extend one.
func TestAFollowUpSortedAsAnswerIsAnsweredFromTheReport(t *testing.T) {
	g, sv, chatID, report, _ := withReport(t)
	sv.send(g.test.ID, chatID, answerQuestion)
	msgs := sv.messages(g.test.ID, chatID)
	reply := msgs[len(msgs)-1]
	if !strings.HasPrefix(text(reply), "From the report:") {
		t.Fatalf("the follow-up was answered %q", text(reply))
	}
	if v := sv.verdictOf(g.test.ID, chatID); v.Kind != router.KindAnswer || v.ResearchOffer != "" {
		t.Errorf("the verdict %+v", v)
	}
	if l := sv.offers(g.test.ID, chatID); len(l.Offers) != 0 || len(l.Research) != 1 {
		t.Errorf("offers %+v, %d tasks", l.Offers, len(l.Research))
	}
	if item, kept := sv.reportItem(g.test.ID, chatID, report.ArtifactID); !kept {
		t.Errorf("the answer's call did not carry the report: %+v", item)
	}

	// A chat with no report: the same follow-up is an ordinary reply, with no
	// card, no offer and no report carried.
	other := sv.newChat(g.test.ID)
	sv.send(g.test.ID, other, extendQuestion)
	if m := sv.messages(g.test.ID, other); len(m) != 2 || text(m[1]) == turn.ExtendCardText {
		t.Errorf("a chat with no report reads %d messages", len(m))
	}
	if l := sv.offers(g.test.ID, other); len(l.Offers) != 0 || len(l.Research) != 0 {
		t.Errorf("a chat with no report: %+v", l)
	}
}

// With less confidence the follow-up is answered from the report and its
// reply carries "Extend the report instead", whose card extends the report.
func TestExtendTheReportInstead(t *testing.T) {
	g, sv, chatID, report, _ := withReport(t)
	sv.send(g.test.ID, chatID, unsureQuestion)
	msgs := sv.messages(g.test.ID, chatID)
	if text(msgs[len(msgs)-1]) == turn.ExtendCardText {
		t.Fatal("the unsure follow-up showed the card")
	}
	listed := sv.offers(g.test.ID, chatID)
	if len(listed.Offers) != 1 || listed.Offers[0].Offer != turn.OfferAction || listed.Offers[0].Kind != router.KindExtend || len(listed.Research) != 1 {
		t.Fatalf("offers %+v, %d tasks", listed.Offers, len(listed.Research))
	}
	body, _ := json.Marshal(CardsBody{TurnID: listed.Offers[0].TurnID})
	var opened Research
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/cards", string(body), http.StatusCreated, &opened)
	if opened.Card == nil || opened.Card.Extends == nil || opened.Card.Extends.ArtifactID != report.ArtifactID || opened.Question != unsureQuestion || opened.BudgetMicros != 1_000_000 {
		t.Fatalf("opened %+v", opened.Card)
	}
	ready := sv.ready(g.test.ID, chatID, opened.ID)
	if !strings.Contains(ready.Card.Why, "Extend the report instead") {
		t.Errorf("why: %q", ready.Card.Why)
	}
	var answered AnswerReply
	sv.call(g.test.ID, "POST", "chats/"+chatID+"/research/"+opened.ID+"/answer", "", http.StatusOK, &answered)
	if answered.Turn != nil || answered.Research.Card.State != CardAnswered {
		t.Errorf("Just answer below a reply: %+v", answered)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		if a, err := artifacts.Get(context.Background(), s, report.ArtifactID); err != nil || a.Latest != 1 {
			t.Errorf("the report was changed by an unanswered card: %+v, %v", a, err)
		}
	})
}

// The plain functions: a report read back as Keystone wrote it, the sources
// a pass read numbered after it, and the new version put together.
func TestTheNewVersionIsNumberedAfterTheReport(t *testing.T) {
	first := "# Tide mills\n\n## Summary\n\nTwo mills stand [1], and one is gone [3].\n\n## Sources\n\n" +
		"1. [Mill \\[north\\] survey](https://mills.example/north%28a%29)\n" +
		"3. [Coast archive](https://archive.example/coast) (read as a search result's extract)\n\n" +
		"## About this report\n\n- Keystone's research mode wrote this from 2 parts.\n- 1 citation named no source that was read, and was taken out.\n"
	base := splitReport(first)
	if len(base.sources) != 2 || base.last != 3 || base.sources[0].src.Title != "Mill [north] survey" || base.sources[0].src.URL != "https://mills.example/north(a)" ||
		!base.sources[0].src.Fetched || base.sources[1].src.Fetched || len(base.about) != 2 || strings.Contains(base.body, "## Sources") {
		t.Fatalf("read back as %+v", base)
	}
	if edited := splitReport("Two mills stand [1], and one is gone [4]."); len(edited.sources) != 0 || edited.last != 4 {
		t.Errorf("a report with its list taken out: %+v", edited)
	}

	j := row{Research: Research{Title: "Mill wheels", Question: "And what turned the wheels?", Plan: []PlanPart{{Title: "Wheels"}, {Title: "Gears"}}}}
	j.ext = &extension{base: first, version: 4, title: "Tide mills"}
	read := []cite.Source{
		{N: 1, Title: "Wheel survey", URL: "https://wheels.example/a", Part: 1},
		{N: 2, Title: "Mill [north] survey", URL: "https://mills.example/north(a)", Part: 1, Fetched: true},
		{N: 3, Title: "Gear notes", URL: "https://gears.example/b", Part: 2},
	}
	findings := []finding{{position: 1, title: "Wheels", text: "Undershot wheels [1], as the survey says [2]."}, {position: 2, title: "Gears", text: "Wooden gears [3]."}}
	all, out := continueNumbers(j, read, findings)
	if len(all) != 4 || all[0].N != 1 || all[0].Part != 1 || all[1].N != 3 || all[2].N != 4 || all[3].N != 5 {
		t.Fatalf("numbered %+v", all)
	}
	if out[0].text != "Undershot wheels [4], as the survey says [1]." || out[1].text != "Wooden gears [5]." || findings[0].text == out[0].text {
		t.Errorf("the findings read %q, %q", out[0].text, out[1].text)
	}

	// The section cites the second new source first, a source of the report,
	// and one that names nothing; its own heading is kept.
	c, passRead := composeExtension(j, "## What turned them\n\nGears [5] and wheels [4], surveyed before [1], and a mill nobody read [8].\n\n## Sources\n\n- made up", all, []string{"The part “Gears” did not finish."}, 1, 200)
	now := splitReport(c.report)
	if !strings.HasPrefix(now.body, base.body+"\n\n## What turned them\n\nGears [4] and wheels [5], surveyed before [1], and a mill nobody read.") {
		t.Fatalf("the new version:\n%s", c.report)
	}
	if len(now.sources) != 4 || now.sources[0].line != base.sources[0].line || now.sources[1].line != base.sources[1].line ||
		now.sources[2].src.URL != "https://gears.example/b" || now.sources[2].src.N != 4 || now.sources[3].src.N != 5 {
		t.Errorf("the sources %+v", now.sources)
	}
	if len(now.about) != 5 || now.about[0] != base.about[0] || !strings.Contains(now.about[2], "2 new sources, numbered 4 to 5") ||
		!strings.Contains(now.about[2], "version 4") || now.about[3] != "The part “Gears” did not finish." || !strings.Contains(now.about[4], "2 citations") {
		t.Errorf("about: %q", now.about)
	}
	if c.dropped != 2 || len(c.cited) != 4 || len(passRead) != 3 || !strings.HasPrefix(c.summary, "Gears [4]") {
		t.Errorf("dropped %d, cited %d, read in the pass %d, summary %q", c.dropped, len(c.cited), len(passRead), c.summary)
	}

	// A section with no heading of its own, or one Keystone put together,
	// goes under the task's title, its own headings a level down.
	for in, want := range map[string]string{
		"Just text [1].":                     "## Mill wheels\n\nJust text [1].",
		"## Summary\n\nWhy.\n\n## Part 1: A": "## Mill wheels\n\n### Summary\n\nWhy.\n\n### Part 1: A",
		"# Wheels\n\nText.":                  "## Wheels\n\nText.",
	} {
		if _, got := sectionHeading(in, j.Title); got != want {
			t.Errorf("%q became %q", in, got)
		}
	}
}

// reportItem is the report among what the newest turn of a chat carried in
// its first call, and whether it was sent.
func (sv *served) reportItem(tenantID, chatID, artifactID string) (contextbuild.ItemRecord, bool) {
	sv.g.t.Helper()
	var found contextbuild.ItemRecord
	sv.g.with(tenantID, func(s *tenant.Store) {
		var turnID string
		if err := s.DB().QueryRow("SELECT id FROM turns WHERE chat_id = ? ORDER BY seq DESC LIMIT 1", chatID).Scan(&turnID); err != nil {
			sv.g.t.Fatal(err)
		}
		calls, err := turn.Contexts(context.Background(), s, turnID)
		if err != nil || len(calls) == 0 {
			sv.g.t.Fatalf("the contexts of turn %s: %v, %d", turnID, err, len(calls))
		}
		for _, it := range calls[0].Record.Part(contextbuild.PartAttached).Items {
			if it.Ref == "artifact:"+artifactID {
				found = it
			}
		}
	})
	return found, found.Kept
}

func itoa(n int) string {
	raw, _ := json.Marshal(n)
	return string(raw)
}
