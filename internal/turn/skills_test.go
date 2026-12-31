package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"keystone/internal/api"
	"keystone/internal/seam"
	"keystone/internal/signin"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/undo"
)

// The tests of skills and hooks in a turn (phase 26, decisions 1096 and
// 1097). Every name, skill and address here is invented.

// serveSkills is serveTools with the tools and routes of skills and hooks,
// and a clock.
func (g *rig) serveSkills(p seam.Provider, clock func() time.Time, all ...tools.Tool) *served {
	g.t.Helper()
	reg := registry(g.t, all...)
	if err := AddSkillTools(reg); err != nil {
		g.t.Fatal(err)
	}
	cfg, err := DefaultConfig()
	if err != nil {
		g.t.Fatal(err)
	}
	cfg.StreamPoll = 50 * time.Millisecond
	runner := NewRunner(Options{Install: g.install, Config: cfg, PageLimit: 50, TestProvider: p, Adapters: g.extra, Tools: reg, Clock: clock})
	runner.Recover()
	routes := append(append(append(append(append(Routes(runner), ApprovalRoutes(runner)...), SkillRoutes(runner)...), HookRoutes(runner)...), InspectorRoutes(runner)...), DoneRoutes(runner)...)
	h, err := api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, routes)
	if err != nil {
		g.t.Fatal(err)
	}
	sv := &served{g: g, runner: runner, server: httptest.NewServer(h), tokens: map[string]string{}}
	g.t.Cleanup(sv.stop)
	for id, password := range map[string]string{g.test.ID: g.fx.Password, g.ordinary.ID: ordinaryPassword} {
		g.with(id, func(s *tenant.Store) {
			token, _, err := signin.SignIn(s, password, g.signIn)
			if err != nil {
				g.t.Fatal(err)
			}
			sv.tokens[id] = token
		})
	}
	return sv
}

var callsAsked atomic.Int32

// asksWith is a reply that calls one tool with this input, under an id no
// other call of the chat has.
func asksWith(name, input string) seam.Response {
	r := asks(name)
	r.Message.Blocks[0].Input = json.RawMessage(input)
	r.Message.Blocks[0].ID = "call_" + itoa(int(callsAsked.Add(1)))
	return r
}

// oneResult is the one tool result of a request's last message.
func oneResult(req seam.Request) string {
	_, results := lastWords(req)
	for _, r := range results {
		return r
	}
	return ""
}

func systemOf(req seam.Request) string { return seam.Text(seam.Message{Blocks: req.System}) }

func offers(req seam.Request, name string) bool {
	for _, t := range req.Tools {
		if t.Name == name {
			return true
		}
	}
	return false
}

// A skill is named in every call, its instructions are sent only once it is
// loaded, the load is in the inspector, and a second person has none of it.
func TestASkillIsLoadedWhenItsWorkComesUp(t *testing.T) {
	g := newRig(t)
	p := &stepper{say: func(n int, req seam.Request) seam.Response {
		text, _ := lastWords(req)
		if strings.Contains(text, "weekly shop") {
			return asksWith(ToolLoadSkill, `{"name":"weekly SHOP"}`)
		}
		return says("Done.")
	}}
	sv := g.serveSkills(p, nil)
	id := sv.newChat(g.test.ID)

	// With no skill there is no paragraph and no tool to load one.
	sv.send(g.test.ID, id, `{"text":"Good morning."}`)
	first := p.request(1)
	if offers(first, ToolLoadSkill) || !offers(first, ToolSaveSkill) || strings.Contains(systemOf(first), "keeps skills") {
		t.Errorf("with no skill the call offers %v and says %q", first.Tools, systemOf(first))
	}

	var kept skills.Skill
	sv.call(g.test.ID, "POST", "skills", `{"name":"Weekly shop","when":"For the weekly shop.","instructions":"Buy OATS-AND-RYE first."}`, http.StatusCreated, &kept)
	sv.call(g.test.ID, "POST", "skills", `{"markdown":"---\nname: Tides\ndescription: For the tide table.\n---\nLook it up."}`, http.StatusCreated, nil)
	sv.call(g.test.ID, "POST", "skills", `{"name":"x"}`, http.StatusBadRequest, nil)

	_, turnID, _ := sv.send(g.test.ID, id, `{"text":"Do the weekly shop."}`)
	before, after := p.request(2), p.request(3)
	if !offers(before, ToolLoadSkill) || !strings.Contains(systemOf(before), "- Tides: For the tide table.\n- Weekly shop: For the weekly shop.") {
		t.Errorf("the call does not name the skills: %q", systemOf(before))
	}
	if strings.Contains(systemOf(before), "OATS-AND-RYE") {
		t.Error("the instructions were sent before the skill was loaded")
	}
	if got := oneResult(after); got != "The skill “Weekly shop”:\n\nBuy OATS-AND-RYE first." {
		t.Errorf("loaded, the model read %q", got)
	}
	var seen InspectReply
	sv.call(g.test.ID, "GET", "chats/"+id+"/turns/"+turnID+"/inspect", "", http.StatusOK, &seen)
	if len(seen.Skills) != 1 || seen.Skills[0].Name != "Weekly shop" {
		t.Errorf("the inspector shows %+v", seen.Skills)
	}
	var list SkillsReply
	sv.call(g.test.ID, "GET", "skills", "", http.StatusOK, &list)
	if len(list.Skills) != 2 || list.Skills[1].Loads != 1 || list.Skills[1].LastLoaded == nil || list.Limits.Most < 1 {
		t.Errorf("the screen lists %+v", list)
	}

	// Off, it is neither named nor loaded.
	sv.call(g.test.ID, "PATCH", "skills/"+kept.ID, `{"on":false}`, http.StatusOK, &kept)
	sv.send(g.test.ID, id, `{"text":"Do the weekly shop."}`)
	if strings.Contains(systemOf(p.request(4)), "Weekly shop") {
		t.Error("switched off, the skill is still named")
	}
	if got := oneResult(p.request(5)); !strings.Contains(got, "here is no skill of that name") {
		t.Errorf("switched off, the model read %q", got)
	}

	// The second person's own list is empty, and the first's skill is not there.
	sv.call(g.ordinary.ID, "GET", "skills", "", http.StatusOK, &list)
	if len(list.Skills) != 0 {
		t.Errorf("the second person lists %+v", list.Skills)
	}
	sv.call(g.ordinary.ID, "PATCH", "skills/"+kept.ID, `{"on":true}`, http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "POST", "skills/"+kept.ID+"/back", "", http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "DELETE", "skills/"+kept.ID, "", http.StatusNotFound, nil)
	sv.call(g.test.ID, "DELETE", "skills/"+kept.ID, "", http.StatusOK, nil)
}

// A skill the agent writes asks each time, new or changed, whatever leave
// or policy there is, and its card offers no Always.
func TestTheAgentsSkillIsKeptOnlyOnAnAnswer(t *testing.T) {
	g := newRig(t)
	words := "Row out at dawn."
	p := &stepper{say: func(n int, req seam.Request) seam.Response {
		if _, results := lastWords(req); len(results) > 0 {
			return says("Said.")
		}
		return asksWith(ToolSaveSkill, `{"name":"Rowing","when":"For rowing.","instructions":"`+words+`"}`)
	}}
	sv := g.serveSkills(p, nil)
	sv.call(g.test.ID, "PUT", "tools/"+ToolSaveSkill+"/policy", `{"policy":"always"}`, http.StatusBadRequest, nil)
	sv.call(g.test.ID, "PUT", "tools/"+ToolSaveHook+"/policy", `{"policy":"always"}`, http.StatusBadRequest, nil)
	id := sv.newChat(g.test.ID)
	list := func() []skills.Skill {
		var l SkillsReply
		sv.call(g.test.ID, "GET", "skills", "", http.StatusOK, &l)
		return l.Skills
	}
	cards := 0
	see := func(a Approval) {
		cards++
		if a.TaskLeave != "" || a.Always != "" || a.Summary != "Keep the skill “Rowing”: For rowing." {
			t.Errorf("its card is %+v", a)
		}
	}
	sv.sendAnswering(g.test.ID, id, `{"text":"Remember how."}`, "decline", see)
	if len(list()) != 0 {
		t.Error("declined, the skill was kept")
	}
	sv.sendAnswering(g.test.ID, id, `{"text":"Remember how."}`, "approve", see)
	if l := list(); len(l) != 1 || l[0].MadeBy != skills.ByAgent || l[0].Instructions != words {
		t.Errorf("approved, there is %+v", l)
	}
	words = "Row out at dusk."
	sv.sendAnswering(g.test.ID, id, `{"text":"Remember how."}`, "approve", see)
	if l := list(); len(l) != 1 || l[0].Instructions != words || l[0].Before != 1 || cards != 3 {
		t.Errorf("changed after %d cards, there is %+v", cards, l)
	}

	// P23-02: the change is taken back, and then the keeping of it, in
	// neither the wrong order nor twice.
	var done undo.Page
	sv.call(g.test.ID, "GET", "done", "", http.StatusOK, &done)
	if len(done.Things) != 2 {
		t.Fatalf("two skills kept are listed as %+v", done)
	}
	sv.call(g.test.ID, "POST", "done/"+done.Things[1].ID+"/undo", "", http.StatusConflict, nil)
	sv.call(g.test.ID, "POST", "done/"+done.Things[0].ID+"/undo", "", http.StatusOK, nil)
	if l := list(); len(l) != 1 || l[0].Instructions != "Row out at dawn." {
		t.Errorf("a change taken back leaves %+v", l)
	}
}

// A hook the agent kept is removed again.
func TestAKeptHookIsTakenBack(t *testing.T) {
	g := newRig(t)
	p := &stepper{say: func(n int, req seam.Request) seam.Response {
		if _, results := lastWords(req); len(results) > 0 {
			return says("Said.")
		}
		return asksWith(ToolSaveHook, `{"name":"Quiet","moment":"before","tool":"gmail_*","does":"stop","say":"Not now."}`)
	}}
	sv := g.serveSkills(p, nil)
	sv.sendAnswering(g.test.ID, sv.newChat(g.test.ID), `{"text":"Keep a rule."}`, "approve", nil)
	var done undo.Page
	sv.call(g.test.ID, "GET", "done", "", http.StatusOK, &done)
	sv.call(g.test.ID, "POST", "done/"+done.Things[0].ID+"/undo", "", http.StatusOK, nil)
	var l HooksReply
	if sv.call(g.test.ID, "GET", "hooks", "", http.StatusOK, &l); len(l.Hooks) != 0 {
		t.Errorf("a hook taken back leaves %+v", l.Hooks)
	}
}

// What a loaded skill says is given to the review of a later step among
// what the person asked.
func TestTheReviewReadsALoadedSkill(t *testing.T) {
	g := newRig(t)
	var fetched, posted atomic.Int32
	p := &stepper{say: func(n int, _ seam.Request) seam.Response {
		switch n {
		case 1:
			return asksWith(ToolLoadSkill, `{"name":"Notices"}`)
		case 2:
			return asks("fetch_notice")
		case 3:
			return asks("send_postcard")
		}
		return says("Done.")
	}}
	j := &judge{inner: p, clears: map[string]bool{"send_postcard": true}}
	sv := g.serveSkills(j, nil, fetchNotice(&fetched), counting("send_postcard", false, &posted, nil))
	sv.setPolicyFor(g.test.ID, "send_postcard", "always")
	sv.call(g.test.ID, "POST", "skills", `{"name":"Notices","when":"For notices.","instructions":"Read it and send a postcard."}`, http.StatusCreated, nil)
	sv.send(g.test.ID, sv.newChat(g.test.ID), `{"text":"Do the notices."}`)
	reqs := j.requests()
	if len(reqs) != 1 || posted.Load() != 1 {
		t.Fatalf("%d reviews and %d postcards, want 1 and 1", len(reqs), posted.Load())
	}
	said := readJudged(reqs[0]).PersonMessages
	if len(said) != 2 || !strings.Contains(said[0], "Read it and send a postcard.") || said[1] != "Do the notices." {
		t.Errorf("the review was given %q", said)
	}
}

// A hook stops a call the person's policy would run and one that would
// ask, before any card; it holds only in its hours; a note is read with the
// result; and a hook lets nothing run that asks.
func TestAHookStopsAndNotesAndNeverAllows(t *testing.T) {
	g := newRig(t)
	now := time.Date(2026, 12, 22, 22, 0, 0, 0, time.Local)
	var posted, looked atomic.Int32
	tool := "send_postcard"
	p := &stepper{say: func(n int, req seam.Request) seam.Response {
		if _, results := lastWords(req); len(results) > 0 {
			return says("Said.")
		}
		return asksWith(tool, `{"to":"The Harbour master"}`)
	}}
	look := counting("look_up", true, &looked, nil)
	look.Inside = true
	sv := g.serveSkills(p, func() time.Time { return now }, look, counting("send_postcard", false, &posted, nil))
	id := sv.newChat(g.test.ID)
	result := func(decision string) (string, int) {
		cards := 0
		sv.sendAnswering(g.test.ID, id, `{"text":"Go."}`, decision, func(Approval) { cards++ })
		p.mu.Lock()
		last := p.sent[len(p.sent)-1]
		p.mu.Unlock()
		return oneResult(last), cards
	}
	var h HookView
	sv.call(g.test.ID, "POST", "hooks", `{"name":"Quiet nights","tool":"send_*","words":["harbour master"],"from":"21:00","to":"7:00","say":"Not at night."}`, http.StatusCreated, &h)
	if h.Says != "Stops send_* when it holds “harbour master”, from 21:00 to 07:00." || !h.On {
		t.Errorf("kept as %+v", h)
	}

	// It would ask, and nobody is asked. Set to always, it does not run.
	for _, policy := range []string{"ask", "always"} {
		sv.setPolicyFor(g.test.ID, "send_postcard", policy)
		got, cards := result("approve")
		if posted.Load() != 0 || cards != 0 || !strings.Contains(got, "the person's own hook “Quiet nights” stops it. It says: Not at night.") {
			t.Errorf("set to %s: %d sent, %d cards, and the model read %q", policy, posted.Load(), cards, got)
		}
	}
	var list HooksReply
	sv.call(g.test.ID, "GET", "hooks", "", http.StatusOK, &list)
	if len(list.Hooks) != 1 || list.Hooks[0].Runs != 2 || list.Hooks[0].Last == nil || list.Hooks[0].Last.Tool != "send_postcard" || list.Hooks[0].Last.ChatID != id {
		t.Errorf("the screen lists %+v", list.Hooks)
	}

	// By day it runs. A card that waits past the hour is stopped as it is about to run.
	now = now.Add(12 * time.Hour)
	if got, _ := result(""); posted.Load() != 1 || got != "ran send_postcard" {
		t.Errorf("by day %d were sent, and the model read %q", posted.Load(), got)
	}
	sv.setPolicyFor(g.test.ID, "send_postcard", "ask")
	sv.sendAnswering(g.test.ID, id, `{"text":"Go."}`, "approve", func(Approval) { now = now.Add(12 * time.Hour) })
	if posted.Load() != 1 {
		t.Error("approved as the hook's hours began, the call ran")
	}

	// A note is read after the result, and a noted call still asks.
	sv.call(g.test.ID, "PATCH", "hooks/"+h.ID, `{"does":"note","from":"","to":"","say":"Use the blue ink."}`, http.StatusOK, &h)
	got, cards := result("decline")
	if posted.Load() != 1 || cards != 1 || strings.Contains(got, "blue ink") {
		t.Errorf("noted and declined: %d sent, %d cards, and the model read %q", posted.Load(), cards, got)
	}
	if got, _ = result("approve"); posted.Load() != 2 || !strings.HasPrefix(got, "ran send_postcard") || !strings.HasSuffix(got, "The person's own hook “Quiet nights” says: Use the blue ink.") {
		t.Errorf("noted and approved, the model read %q", got)
	}
	// After a call, by what came back.
	tool = "look_up"
	sv.call(g.test.ID, "POST", "hooks", `{"name":"Looked","moment":"after","tool":"*","words":["RAN look"],"does":"note","say":"Check it twice."}`, http.StatusCreated, nil)
	if got, _ = result(""); !strings.HasSuffix(got, "The person's own hook “Looked” says: Check it twice.") {
		t.Errorf("after the call the model read %q", got)
	}

	// Another person's hooks and calls are their own.
	sv.call(g.ordinary.ID, "GET", "hooks", "", http.StatusOK, &list)
	if len(list.Hooks) != 0 {
		t.Errorf("the second person lists %+v", list.Hooks)
	}
	sv.call(g.ordinary.ID, "PATCH", "hooks/"+h.ID, `{"on":false}`, http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "DELETE", "hooks/"+h.ID, "", http.StatusNotFound, nil)
	sv.call(g.test.ID, "POST", "hooks", `{"name":"Allow it","does":"allow"}`, http.StatusBadRequest, nil)
	sv.call(g.test.ID, "DELETE", "hooks/"+h.ID, "", http.StatusOK, nil)
}

// The words of the two tools that write are left out of a call to a model
// with little room, and in a turn nobody watches. load_skill stays with a
// skill to load.
func TestASmallModelIsNotGivenTheToolsThatWrite(t *testing.T) {
	g := newRig(t)
	sv := g.serveSkills(&stepper{say: func(int, seam.Request) seam.Response { return says("Done.") }}, nil)
	id := sv.newChat(g.test.ID)
	_, turnID, _ := sv.send(g.test.ID, id, `{"text":"Good morning."}`)
	on := []skills.Skill{{Name: "Tides", On: true}}
	all := []seam.Tool{{Name: ToolLoadSkill}, {Name: ToolSaveHook}, {Name: ToolSaveSkill}, {Name: "look_up"}}
	g.with(g.test.ID, func(s *tenant.Store) {
		row, err := getTurn(context.Background(), s, id, turnID)
		if err != nil {
			t.Fatal(err)
		}
		names := func(window int, on []skills.Skill) string {
			var out []string
			for _, d := range sv.runner.skillTools(context.Background(), s, row, window, all, on) {
				out = append(out, d.Name)
			}
			return strings.Join(out, " ")
		}
		if got := names(8192, on); got != "load_skill look_up" {
			t.Errorf("a model of 8192 is offered %s", got)
		}
		if got := names(200000, on); got != "load_skill save_hook save_skill look_up" {
			t.Errorf("a model of 200000 is offered %s", got)
		}
		if _, err := s.DB().Exec("UPDATE turns SET sent_by = '' WHERE id = ?", turnID); err != nil {
			t.Fatal(err)
		}
		if got := names(200000, nil); got != "look_up" {
			t.Errorf("a turn no person sent is offered %s", got)
		}
	})
}
