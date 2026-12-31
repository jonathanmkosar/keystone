package turn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"keystone/internal/fixes"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/memory"
	"keystone/internal/problems"
	"keystone/internal/seam"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/undo"
)

// looker stands in for the private model: it answers a look with answer, and
// a try by whether the skill's words hold rule.
type looker struct {
	mu           sync.Mutex
	answer, rule string
	seen         []seam.Request
	fail         bool
}

func (l *looker) ask(_ context.Context, req seam.Request) (seam.Message, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen = append(l.seen, req)
	if l.fail {
		return seam.Message{}, errors.New("no private model")
	}
	said := func(s string) (seam.Message, error) {
		return seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: s}}}, nil
	}
	if strings.HasPrefix(req.System[0].Text, "You find out") || strings.HasPrefix(req.System[0].Text, "You look at") {
		return said(l.answer)
	}
	if len(req.System) > 1 && l.rule != "" && strings.Contains(req.System[1].Text, l.rule) {
		return said("Slack water is at six.")
	}
	return said("High tide is at noon.")
}

func (l *looker) set(answer, rule string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.answer, l.rule = answer, rule
}

func (sv *served) fixesOf(who string) FixesReply {
	var out FixesReply
	sv.call(who, "GET", "fixes", "", http.StatusOK, &out)
	return out
}

// looked waits until a thing was looked at.
func (sv *served) looked(who, id string) fixes.Thing {
	sv.g.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		for _, th := range sv.fixesOf(who).Things {
			if th.ID == id && th.State != fixes.New {
				return th
			}
		}
	}
	sv.g.t.Fatalf("%s was not looked at: %+v", id, sv.fixesOf(who))
	return fixes.Thing{}
}

func (sv *served) wrongReply(who, chatID, turnID, note string) fixes.Thing {
	sv.g.t.Helper()
	body, _ := json.Marshal(WrongBody{Note: note})
	var th fixes.Thing
	sv.call(who, "POST", "chats/"+chatID+"/turns/"+turnID+"/wrong", string(body), http.StatusOK, &th)
	return sv.looked(who, th.ID)
}

const tideSkill = `{"cause":"skill","says":"I left out slack water. I would say it each time.","skill":{"name":"Tide times","when":"Tide times","instructions":"Say high tide.\nSay slack water."},"check":{"has":["slack water"]}}`

// A reply a person marks as not right becomes a changed skill: tried before
// it is shown, changed only on their yes, and held to its case after.
func TestAReplyThatWasNotRightBecomesASkillThatIs(t *testing.T) {
	g := newRig(t)
	sv := g.serveTools(nil, nil, nil)
	look := &looker{answer: tideSkill, rule: "slack water"}
	sv.runner.fixesAsk = look.ask
	who, ctx := g.test.ID, context.Background()
	id := sv.newChat(who)
	_, turnID, _ := sv.send(who, id, `{"text":"When are the tides?"}`)
	var k skills.Skill
	l := skills.Limits{Most: 10, NameMaxChars: 100, WhenMaxChars: 200, InstructionsMaxChars: 2000}
	g.with(who, func(s *tenant.Store) {
		var err error
		if k, err = skills.Add(ctx, s, l, skills.Draft{Name: "Tide times", When: "Tide times", Instructions: "Say high tide."}, skills.ByPerson); err != nil {
			t.Fatal(err)
		}
		if err = skills.NoteLoad(ctx, s, k, turnID, id); err != nil {
			t.Fatal(err)
		}
	})
	now := func() (got skills.Skill) {
		g.with(who, func(s *tenant.Store) { got, _ = skills.Get(ctx, s, k.ID) })
		return got
	}

	// A check that the wrong reply already meets proves nothing.
	look.set(strings.Replace(tideSkill, `"slack water"]`, `"tide"]`, 1), "slack water")
	if th := sv.wrongReply(who, id, turnID, "Say slack water too."); th.State != fixes.Looked || th.Cause != fixes.None || th.Says != nothingHeld {
		t.Fatalf("a check that sees nothing gave %+v", th)
	}
	look.set(tideSkill, "slack water")
	th := sv.wrongReply(who, id, turnID, "Say slack water too.")
	if th.State != fixes.Proposed || th.Cause != fixes.Skill || th.Times != 2 || th.Fix.SkillWas == nil || th.Fix.Skill.Instructions != "Say high tide.\nSay slack water." || th.Fix.Checks == "" || th.Note != "Say slack water too." {
		t.Fatalf("the proposal is %+v", th)
	}
	if now().Instructions != "Say high tide." {
		t.Fatal("the skill was changed before anybody said yes")
	}
	g.with(who, func(s *tenant.Store) {
		if list, _ := problems.List(ctx, s); len(list) != 1 || list[0].Link != "/skills/fixes" {
			t.Errorf("the problems are %+v", list)
		}
	})
	// It is this person's alone.
	if other := sv.fixesOf(g.ordinary.ID); len(other.Things) != 0 {
		t.Errorf("another person sees %+v", other)
	}
	for _, way := range []string{"apply", "decline", "look"} {
		sv.call(g.ordinary.ID, "POST", "fixes/"+th.ID+"/"+way, "", http.StatusNotFound, nil)
	}
	sv.call(g.ordinary.ID, "DELETE", "fixes/"+th.ID, "", http.StatusNotFound, nil)

	// Changed since, it is left as it is and still waits.
	change := func(words string) {
		g.with(who, func(s *tenant.Store) {
			if _, err := skills.Change(ctx, s, l, k.ID, skills.Draft{Name: "Tide times", When: "Tide times", Instructions: words}); err != nil {
				t.Fatal(err)
			}
		})
	}
	change("Say high tide first.")
	sv.call(who, "POST", "fixes/"+th.ID+"/apply", "", http.StatusConflict, nil)
	if got := sv.fixesOf(who).Things[0]; got.State != fixes.Proposed {
		t.Errorf("a fix that could not be made is %+v", got)
	}
	change("Say high tide.")
	sv.call(who, "POST", "fixes/"+th.ID+"/apply", "", http.StatusOK, &th)
	if th.State != fixes.Fixed || !strings.Contains(now().Instructions, "slack water") {
		t.Fatalf("said yes to, it is %+v and the skill %+v", th, now())
	}
	sv.call(who, "POST", "fixes/"+th.ID+"/apply", "", http.StatusConflict, nil)
	g.with(who, func(s *tenant.Store) {
		if list, _ := problems.List(ctx, s); len(list) != 0 {
			t.Errorf("nothing waits, and the problems are %+v", list)
		}
	})
	if cases := sv.fixesOf(who).Cases; len(cases) != 1 || !cases[0].OK || cases[0].Said != "When are the tides?" || cases[0].Says == "" {
		t.Fatalf("its case is %+v", cases)
	}

	// A later change that breaks it is caught by the next round.
	round := func() {
		g.with(who, func(s *tenant.Store) {
			if err := sv.runner.fixRound(ctx, s, time.Now()); err != nil {
				t.Fatal(err)
			}
		})
	}
	asked := len(look.seen)
	round()
	if len(look.seen) != asked {
		t.Error("a case was tried again with nothing changed")
	}
	change("Say it short.")
	round()
	got := sv.fixesOf(who)
	if len(got.Cases) != 1 || got.Cases[0].OK || got.Things[0].How != fixes.CaseHow {
		t.Errorf("after a change that breaks it: %+v", got)
	}
	sv.call(who, "DELETE", "fixes/"+th.ID, "", http.StatusOK, nil)
	if got := sv.fixesOf(who); len(got.Cases) != 0 {
		t.Errorf("a case outlived its fix: %+v", got.Cases)
	}
}

// A setting waits for a yes, and one of the rules is never proposed. With no
// private model a look is tried again and then left.
func TestASettingWaitsForAYes(t *testing.T) {
	g := newRig(t)
	sv := g.serveTools(nil, nil, nil)
	look := &looker{answer: `{"cause":"setting","says":"Show Celsius.","setting":{"key":"weather.units","value":"metric"}}`}
	sv.runner.fixesAsk = look.ask
	who, ctx := g.test.ID, context.Background()
	id := sv.newChat(who)
	_, turnID, _ := sv.send(who, id, `{"text":"How warm is it?"}`)
	units := func() (v string) {
		g.with(who, func(s *tenant.Store) { v = sv.runner.setting(ctx, s, "weather.units") })
		return v
	}
	th := sv.wrongReply(who, id, turnID, "Celsius please.")
	if th.State != fixes.Proposed || th.Fix.Setting == nil || th.Fix.Setting.Was != "imperial" || units() != "imperial" {
		t.Fatalf("the proposal is %+v", th)
	}
	sv.call(who, "POST", "fixes/"+th.ID+"/apply", "", http.StatusOK, nil)
	if units() != "metric" {
		t.Errorf("said yes to, the units are %s", units())
	}
	for _, a := range []string{`{"key":"agents.mandate","value":"false"}`, `{"key":"weather.units","value":"kelvin"}`, `{"key":"no.such","value":"1"}`} {
		look.set(`{"cause":"setting","says":"Change it.","setting":`+a+`}`, "")
		if th := sv.wrongReply(who, id, turnID, ""); th.State != fixes.Looked || th.Fix.Setting != nil {
			t.Errorf("%s was proposed: %+v", a, th)
		}
	}
	look.fail = true
	body := `{"note":""}`
	sv.call(who, "POST", "chats/"+id+"/turns/"+turnID+"/wrong", body, http.StatusOK, &th)
	g.with(who, func(s *tenant.Store) {
		for range fixTries {
			if err := sv.runner.look(ctx, s, th); err != nil {
				t.Fatal(err)
			}
		}
	})
	if th = sv.looked(who, th.ID); th.Says != notLooked {
		t.Errorf("with no model it is %+v", th)
	}
}

// What a person does and what fails is noticed by itself; a tool that works
// again is off the list; and an incognito chat leaves nothing.
func TestWhatGoesWrongIsNoticed(t *testing.T) {
	g := newRig(t)
	var ran atomic.Int32
	broken := true
	gauge := counting("gauge", true, &ran, nil)
	gauge.Run = func(context.Context, tools.Input) (string, error) {
		if broken {
			return "", errors.New("no reading")
		}
		return "4 feet", nil
	}
	moor := counting("moor", false, &ran, nil)
	moor.Run = func(ctx context.Context, _ tools.Input) (string, error) {
		undo.Can(ctx, "Moored the boat", "unmoor", "Casts it off.", nil)
		return "moored", nil
	}
	sv := g.serveTools(scripted(t, calls("gauge", "gauge", "gauge", "moor")), registry(t, gauge, moor), nil)
	sv.runner.o.Undo = undo.Ways{"unmoor": func(context.Context, *tenant.Store, json.RawMessage) (string, error) { return "Cast off.", nil }}
	who, ctx := g.test.ID, context.Background()
	hows := func() map[string]fixes.Thing {
		out := map[string]fixes.Thing{}
		g.with(who, func(s *tenant.Store) {
			all, err := fixes.Waiting(ctx, s, time.Now().Add(time.Hour), 1, 50)
			if err != nil {
				t.Fatal(err)
			}
			for _, th := range all {
				out[th.How] = th
			}
		})
		return out
	}
	sv.setPolicyFor(who, "moor", "ask")
	id := sv.newChat(who)
	sv.sendAnswering(who, id, `{"text":"Do the task."}`, "decline", nil)
	got := hows()
	if got[fixes.Tool].Times != 3 || got[fixes.Declined].Tool != "moor" {
		t.Fatalf("noticed: %+v", got)
	}
	g.with(who, func(s *tenant.Store) {
		if err := sv.runner.look(ctx, s, got[fixes.Tool]); err != nil {
			t.Fatal(err)
		}
	})
	if list := sv.fixesOf(who).Things; len(list) != 1 || list[0].Cause != fixes.Outside {
		t.Errorf("the list shows %+v", list)
	}
	broken = false
	id = sv.newChat(who)
	sv.sendAnswering(who, id, `{"text":"Do the task."}`, "approve", nil)
	if list := sv.fixesOf(who).Things; len(list) != 0 {
		t.Errorf("the gauge works again, and the list shows %+v", list)
	}
	var p undo.Page
	sv.call(who, "GET", "done?chat="+id, "", http.StatusOK, &p)
	sv.call(who, "POST", "done/"+p.Things[0].ID+"/undo", "", http.StatusOK, nil)
	if hows()[fixes.Undone].Tool != "moor" {
		t.Errorf("what was taken back was not noticed: %+v", hows())
	}

	hidden := sv.newChat(who)
	g.with(who, func(s *tenant.Store) {
		if _, err := s.DB().Exec("DELETE FROM fixes"); err != nil {
			t.Fatal(err)
		}
		if err := memory.SetIncognito(ctx, s, hidden, true); err != nil {
			t.Fatal(err)
		}
	})
	broken = true
	_, turnID, _ := sv.sendAnswering(who, hidden, `{"text":"Do the task."}`, "decline", nil)
	sv.call(who, "POST", "chats/"+hidden+"/turns/"+turnID+"/wrong", `{"note":"no"}`, http.StatusConflict, nil)
	if got := hows(); len(got) != 0 {
		t.Errorf("an incognito chat left %+v", got)
	}
}

// A fact is corrected with no yes only in the person's own words, is told
// with an Undo, and otherwise waits.
func TestAFactIsPutRightAndToldWithAWayBack(t *testing.T) {
	g := newRig(t)
	g.setFor(g.test.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	sv := g.serveScreens()
	who := g.test.ID
	const was = "The person keeps two beehives at the allotment."
	look := &looker{answer: `{"cause":"memory","says":"It is three.","fact":{"was":"` + was + `","is":"The person keeps three beehives at the allotment."}}`}
	sv.runner.fixesAsk = look.ask
	id := sv.newChat(who)
	body, _ := json.Marshal(SendBody{Text: beesAsk})
	_, turnID, _ := sv.send(who, id, string(body))
	waitPass(g, who, turnID)
	facts := func() string {
		var over MemoryOverview
		sv.call(who, "GET", "memory", "", http.StatusOK, &over)
		var all []string
		for _, sp := range over.Spaces {
			for _, m := range sp.Memories {
				all = append(all, m.Facts...)
			}
		}
		return strings.Join(all, "|")
	}
	th := sv.wrongReply(who, id, turnID, "That is out of date.")
	if th.State != fixes.Proposed || th.Fix.Fact == nil || !strings.Contains(facts(), was) {
		t.Fatalf("not in their words, it is %+v and memory holds %s", th, facts())
	}
	sv.call(who, "POST", "fixes/"+th.ID+"/decline", "", http.StatusOK, nil)
	if list := sv.fixesOf(who).Things; len(list) != 0 {
		t.Errorf("said no to, the list shows %+v", list)
	}
	th = sv.wrongReply(who, id, turnID, "I have three beehives now.")
	if th.State != fixes.Fixed || !strings.Contains(facts(), "three beehives") || strings.Contains(facts(), was) {
		t.Fatalf("in their words, it is %+v and memory holds %s", th, facts())
	}
	var p undo.Page
	sv.call(who, "GET", "done?chat="+id, "", http.StatusOK, &p)
	if len(p.Things) != 1 || p.Things[0].State != undo.StateCan || p.Things[0].TurnID != turnID {
		t.Fatalf("it is told as %+v", p.Things)
	}
	sv.call(who, "POST", "done/"+p.Things[0].ID+"/undo", "", http.StatusOK, nil)
	if !strings.Contains(facts(), was) {
		t.Errorf("taken back, memory holds %s", facts())
	}
}
