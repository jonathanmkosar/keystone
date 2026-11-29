package router

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
)

// P8-10: a research turn that finds every one of the person's research
// slots on the local machine taken is routed with Facts.LocalBusy.

func TestLocalBusySkipsLocalSteps(t *testing.T) {
	s := base()
	s.Ladder = []Rung{{Name: "local-chat"}, {Name: "trusted-chat"}, {Name: "small-hosted"}}
	cands, skipped := Candidates(s, Facts{Tokens: 500, LocalBusy: true}, usable)
	if got := names(cands); !reflect.DeepEqual(got, []string{"trusted-chat", "small-hosted"}) {
		t.Errorf("candidates = %v, want the trusted and hosted steps", got)
	}
	if !reflect.DeepEqual(skipped, []Skip{{"local-chat", SkipLocalBusy}}) {
		t.Errorf("skipped = %v", skipped)
	}

	// A down machine says so first: it is the truer reason.
	_, skipped = Candidates(s, Facts{Tokens: 500, LocalBusy: true, LocalFailedAt: now, Now: now}, usable)
	if !reflect.DeepEqual(skipped, []Skip{{"local-chat", SkipLocalDown}}) {
		t.Errorf("down and busy: skipped = %v, want local_down", skipped)
	}

	// Without the fact nothing changes.
	cands, _ = Candidates(s, Facts{Tokens: 500}, usable)
	if names(cands)[0] != "local-chat" {
		t.Errorf("not busy: candidates = %v", names(cands))
	}
}

func TestLocalBusyRoute(t *testing.T) {
	ctx := context.Background()

	t.Run("a local decision model is not asked, and the notice says why", func(t *testing.T) {
		v := says("local-chat", 0.9, "low")
		res, err := Route(ctx, Input{Settings: base(), Facts: Facts{Tokens: 500, LocalBusy: true}, Usable: usable, Verdict: v.fn})
		if err != nil {
			t.Fatal(err)
		}
		if v.calls != 0 {
			t.Errorf("the local decision model was asked %d times", v.calls)
		}
		if res.Model.Name != "small-hosted" || res.Notice != NoticeLocalBusy || res.Record.RulesOnlyWhy != OnlyLocalBusy ||
			res.Reason != "Rules only: research is using its share of the local machine" {
			t.Errorf("got %s, notice %q, why %q, reason %q", res.Model.Name, res.Notice, res.Record.RulesOnlyWhy, res.Reason)
		}
	})

	t.Run("a hosted decision model chooses among the steps left", func(t *testing.T) {
		s := base()
		s.DecisionModel = "cloud-decide"
		v := says("mid-hosted", 0.9, "low")
		res, err := Route(ctx, Input{Settings: s, Facts: Facts{Tokens: 500, LocalBusy: true}, Usable: usable, Verdict: v.fn})
		if err != nil {
			t.Fatal(err)
		}
		if v.calls != 1 || res.Model.Name != "mid-hosted" || res.Notice != NoticeLocalBusy || res.Record.RulesOnly {
			t.Errorf("calls %d, got %s, notice %q, rules only %v", v.calls, res.Model.Name, res.Notice, res.Record.RulesOnly)
		}
		for _, q := range v.sent[0].Questions {
			for _, id := range seam.OptionIDs(q) {
				if id == "local-chat" {
					t.Errorf("the verdict was offered the local step")
				}
			}
		}
	})

	t.Run("a ladder with no local step has no notice", func(t *testing.T) {
		s := base()
		s.Ladder = []Rung{{Name: "small-hosted"}, {Name: "mid-hosted"}}
		res, err := Route(ctx, Input{Settings: s, Facts: Facts{Tokens: 500, LocalBusy: true}, Usable: usable})
		if err != nil {
			t.Fatal(err)
		}
		if res.Notice != "" {
			t.Errorf("notice = %q", res.Notice)
		}
	})

	t.Run("a down machine's notice wins", func(t *testing.T) {
		res, err := Route(ctx, Input{Settings: base(), Facts: Facts{Tokens: 500, LocalBusy: true, LocalFailedAt: now, Now: now}, Usable: usable})
		if err != nil {
			t.Fatal(err)
		}
		if res.Notice != NoticeLocalUnavailable {
			t.Errorf("notice = %q", res.Notice)
		}
	})
}

func TestLocalBusyRefusals(t *testing.T) {
	cases := []struct {
		name   string
		ladder []Rung
		facts  Facts
		code   string
	}{
		{name: "only a local step", ladder: []Rung{{Name: "local-chat"}}, facts: Facts{LocalBusy: true}, code: CodeLocalBusy},
		{name: "a held chat whose only step it may use is local", ladder: []Rung{{Name: "local-chat"}, {Name: "small-hosted"}},
			facts: Facts{Held: true, LocalBusy: true}, code: CodeLocalBusy},
		{name: "busy and down", ladder: []Rung{{Name: "local-chat"}}, facts: Facts{LocalBusy: true, LocalFailedAt: now, Now: now}, code: CodeLocalUnavailable},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := base()
			s.Ladder = c.ladder
			v := says("small-hosted", 0.99, "high")
			res, err := Route(context.Background(), Input{Settings: s, Facts: c.facts, Usable: usable, Verdict: v.fn})
			var refused *Refusal
			if !errors.As(err, &refused) || refused.Code != c.code {
				t.Fatalf("err = %v, want the code %s", err, c.code)
			}
			if res.Model.Name != "" || v.calls != 0 {
				t.Errorf("a refusal chose %q and asked %d verdicts", res.Model.Name, v.calls)
			}
			if refused.Message == "" {
				t.Errorf("no message")
			}
		})
	}
}

// A held chat is never moved to a hosted step by the busy fact, whatever
// the verdict says.
func TestLocalBusyNeverWidensAHeldChat(t *testing.T) {
	s := base()
	s.Ladder = []Rung{{Name: "local-chat"}, {Name: "trusted-chat"}, {Name: "small-hosted"}, {Name: "large-hosted"}}
	for _, dm := range []string{"house-decide", "cloud-decide", ""} {
		for _, m := range usable {
			s.DecisionModel = dm
			v := says(m.Name, 0.99, "high")
			res, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Tokens: 500, Held: true, LocalBusy: true}, Usable: usable, Verdict: v.fn})
			if err != nil {
				t.Fatalf("decision model %q, verdict %s: %v", dm, m.Name, err)
			}
			if res.Model.Class == models.ClassHosted || res.Model.Name != "trusted-chat" {
				t.Errorf("decision model %q, verdict %s: a held, busy chat got %s", dm, m.Name, res.Model.Name)
			}
		}
	}
}
