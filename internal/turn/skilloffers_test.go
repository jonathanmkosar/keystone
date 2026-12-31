package turn

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"keystone/internal/knowledge/memory"
	"keystone/internal/problems"
	"keystone/internal/skills"
	"keystone/internal/tenant"
)

const noticeSkill = `{"same":[2],"name":"Harbour notice","when":"The person asks for the harbour notice","instructions":"1. Give high tide first.\n2. Keep it to three lines."}`

// A job asked for again is offered as a skill once, from the person's own
// words, and is kept only on their yes.
func TestAJobAskedForAgainIsOfferedAsASkill(t *testing.T) {
	g := newRig(t)
	sv := g.serveTools(nil, nil, nil)
	look := &looker{answer: noticeSkill}
	sv.runner.fixesAsk = look.ask
	who, ctx := g.test.ID, context.Background()
	ask := func(said string, ago time.Duration) string {
		id := sv.newChat(who)
		_, turnID, _ := sv.send(who, id, fmt.Sprintf(`{"text":%q}`, said))
		g.with(who, func(s *tenant.Store) {
			at := time.Now().Add(-ago).UTC().Format(timeLayout)
			if _, err := s.DB().Exec("UPDATE turns SET created_at = ?, ended_at = ? WHERE id = ?", at, at, turnID); err != nil {
				t.Fatal(err)
			}
		})
		return id
	}
	round := func() (out SkillsReply) {
		t.Helper()
		g.with(who, func(s *tenant.Store) {
			if err := sv.runner.offerRound(ctx, s, time.Now()); err != nil {
				t.Fatal(err)
			}
		})
		sv.call(who, "GET", "skills", "", http.StatusOK, &out)
		return out
	}
	calls := func() int { look.mu.Lock(); defer look.mu.Unlock(); return len(look.seen) }

	ask("Please write the harbour notice for the ferry crews, high tide first", 200*time.Hour)
	hidden := ask("Write the secret harbour notice for the ferry crews", 100*time.Hour)
	g.with(who, func(s *tenant.Store) {
		if err := memory.SetIncognito(ctx, s, hidden, true); err != nil {
			t.Fatal(err)
		}
	})
	ask("Which soup keeps best on a cold boat in the winter months?", 3*time.Hour)
	if got := round(); len(got.Offers) != 0 || calls() != 0 {
		t.Fatalf("one job asked for once gave %+v after %d calls", got.Offers, calls())
	}
	last := ask("Write the harbour notice for the ferry crews for Friday", time.Hour)
	got := round()
	if len(got.Offers) != 1 || len(got.Skills) != 0 || calls() != 1 {
		t.Fatalf("a job asked for again gave %+v and the skills %+v after %d calls", got.Offers, got.Skills, calls())
	}
	o := got.Offers[0]
	if o.Name != "Harbour notice" || len(o.Asked) != 2 || o.Asked[0].ChatID != last || !strings.Contains(o.Instructions, "three lines") {
		t.Errorf("the offer is %+v", o)
	}
	given := look.seen[0].Messages[0].Blocks[0].Text
	if strings.Contains(given, "secret") || strings.Contains(given, "soup") || !strings.Contains(given, "high tide first") {
		t.Errorf("the model was given %s", given)
	}
	if strings.Contains(given, "fake provider") || strings.Contains(given, "reply") {
		t.Errorf("the model was given what the assistant wrote: %s", given)
	}
	g.with(who, func(s *tenant.Store) {
		if list, _ := problems.List(ctx, s); len(list) != 1 || list[0].Link != "/skills" {
			t.Errorf("what waits is %+v", list)
		}
	})
	if round(); calls() != 1 {
		t.Error("a turn was looked at twice")
	}
	for _, way := range []string{"save", "decline"} {
		sv.call(g.ordinary.ID, "POST", "skill-offers/"+o.ID+"/"+way, "", http.StatusNotFound, nil)
	}

	// No, and the same job is not offered again.
	sv.call(who, "POST", "skill-offers/"+o.ID+"/decline", "", http.StatusOK, nil)
	sv.call(who, "POST", "skill-offers/"+o.ID+"/save", "", http.StatusConflict, nil)
	ask("Write the harbour notice for the ferry crews for Sunday", 30*time.Minute)
	if got := round(); len(got.Offers) != 0 || calls() != 2 {
		t.Errorf("a declined job was offered again: %+v, %d calls", got.Offers, calls())
	}
	g.with(who, func(s *tenant.Store) {
		if list, _ := problems.List(ctx, s); len(list) != 0 {
			t.Errorf("an answered offer still waits: %+v", list)
		}
	})

	// Yes, with a word of it changed first.
	g.with(who, func(s *tenant.Store) {
		if _, err := s.DB().Exec("DELETE FROM skill_offers"); err != nil {
			t.Fatal(err)
		}
	})
	if got = round(); len(got.Offers) != 1 {
		t.Fatalf("the offers are %+v", got.Offers)
	}
	var k skills.Skill
	sv.call(who, "POST", "skill-offers/"+got.Offers[0].ID+"/save", `{"name":"Ferry notice"}`, http.StatusOK, &k)
	if k.Name != "Ferry notice" || k.MadeBy != skills.ByAgent || !k.On || !strings.Contains(k.Instructions, "three lines") {
		t.Errorf("the skill is %+v", k)
	}
	sv.call(who, "POST", "skill-offers/"+got.Offers[0].ID+"/save", "", http.StatusConflict, nil)

	// Off, nothing is looked at.
	n := calls()
	g.setIn(who, sv.runner.reg, KeySkillOffers, "false")
	ask("Write the harbour notice for the ferry crews for Monday", 20*time.Minute)
	if round(); calls() != n {
		t.Error("it looked while it was off")
	}
}
