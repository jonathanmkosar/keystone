package router

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/seam"
)

// tiersBase is base asking the tier question (P14-09).
func tiersBase() Settings {
	s := base()
	s.VerdictQuestion = QuestionTiers
	return s
}

// tierAnswer is a verdict for req: the tiers' probabilities, tier 0 first,
// and the effort at 0.8. Any other question (the kind) gets its first
// option.
func tierAnswer(req seam.DecisionRequest, probs [Tiers]float64, effort string) seam.DecisionResult {
	res := seam.DecisionResult{Model: req.Model}
	for _, q := range req.Questions {
		ids := seam.OptionIDs(q)
		p := map[string]float64{}
		switch q.ID {
		case QuestionTier:
			score := 0.0
			for i, id := range ids {
				p[id] = probs[i]
				score += float64(i) * probs[i]
			}
			res.Answers = append(res.Answers, seam.DecisionAnswer{Question: q.ID, Choice: seam.ChoiceOf(ids, p), Probabilities: p, Score: score})
			continue
		case QuestionEffort:
			for _, id := range ids {
				p[id] = 0.1
			}
			p[effort] = 0.8
		default:
			for _, id := range ids {
				p[id] = 0
			}
			p[ids[0]] = 1
		}
		res.Answers = append(res.Answers, seam.DecisionAnswer{Question: q.ID, Choice: seam.ChoiceOf(ids, p), Probabilities: p})
	}
	return res
}

func tierSays(probs [Tiers]float64, effort string) *verdicts {
	return &verdicts{answer: func(_ context.Context, req seam.DecisionRequest) (seam.DecisionResult, error) {
		return tierAnswer(req, probs, effort), nil
	}}
}

// The measured rule, with its edge cases.
func TestTierOf(t *testing.T) {
	cases := []struct {
		name  string
		probs []float64
		q     float64
		want  int
	}{
		{"tier 0 the most probable", []float64{0.41, 0.31, 0.16, 0.12}, 0.7, 0},
		{"tier 0 most probable though under the quantile", []float64{0.3, 0.25, 0.25, 0.2}, 0.7, 0},
		{"tier 0 tied with a higher tier is tier 0", []float64{0.4, 0.4, 0.1, 0.1}, 0.7, 0},
		{"tier 1 most probable, the sum reaches at 1", []float64{0.3, 0.5, 0.1, 0.1}, 0.7, 1},
		{"tier 1 most probable, the sum reaches at 3", []float64{0.15, 0.45, 0.05, 0.35}, 0.7, 3},
		{"exactly at the quantile, with floating point's rounding", []float64{0.2, 0.5, 0.2, 0.1}, 0.7, 1},
		{"a hair under the quantile does not reach it", []float64{0.2, 0.4999, 0.2, 0.1001}, 0.7, 2},
		{"never tier 0 from the sum, with a low quantile", []float64{0.35, 0.4, 0.15, 0.1}, 0.3, 1},
		{"a quantile of 1 climbs to the last tier with probability", []float64{0.1, 0.6, 0.3, 0}, 1, 2},
		{"a total short of the quantile is the top tier", []float64{0.1, 0.5, 0.2, 0.19}, 1, 3},
		{"tier 3 surest", []float64{0.01, 0.02, 0.07, 0.9}, 0.7, 3},
		{"tier 2 surest, reached at 2", []float64{0.05, 0.1, 0.8, 0.05}, 0.7, 2},
	}
	for _, c := range cases {
		if got := TierOf(c.probs, c.q); got != c.want {
			t.Errorf("%s: TierOf(%v, %v) = %d, want %d", c.name, c.probs, c.q, got, c.want)
		}
	}
}

// With no tier steps, tier i goes to step round(i*(n-1)/3) of n.
func TestTierStepSpreadsTheTiers(t *testing.T) {
	want := map[int][Tiers]int{
		1: {0, 0, 0, 0},
		2: {0, 0, 1, 1},
		3: {0, 1, 1, 2},
		4: {0, 1, 2, 3},
		5: {0, 1, 3, 4},
		7: {0, 2, 4, 6},
	}
	for n, w := range want {
		s := base()
		s.Ladder = nil
		for i := 0; i < n; i++ {
			s.Ladder = append(s.Ladder, Rung{Name: string(rune('a' + i))})
		}
		for tier := 0; tier < Tiers; tier++ {
			if got := tierStep(s, tier); got != w[tier] {
				t.Errorf("%d steps, tier %d: step %d, want %d", n, tier, got, w[tier])
			}
		}
	}
	s := base()
	s.TierSteps = []string{"local-chat", "local-chat", "mid-hosted", "large-hosted"}
	for tier, want := range []int{0, 0, 2, 3} {
		if got := tierStep(s, tier); got != want {
			t.Errorf("named steps, tier %d: step %d, want %d", tier, got, want)
		}
	}
}

// A tier whose step is not a candidate moves up to the next candidate, and
// down to the highest when there is none above.
func TestTierCandidateWithStepsMissing(t *testing.T) {
	s := base() // local-chat, small-hosted, mid-hosted, large-hosted
	cand := func(steps ...int) []Candidate {
		var out []Candidate
		for _, st := range steps {
			out = append(out, Candidate{Model: usable[0], Step: st})
		}
		return out
	}
	cases := []struct {
		name  string
		cands []Candidate
		want  [Tiers]int // the candidate's Step for each tier
	}{
		{"every step", cand(1, 2, 3, 4), [Tiers]int{1, 2, 3, 4}},
		{"the local step left out", cand(2, 3, 4), [Tiers]int{2, 2, 3, 4}},
		{"the middle steps left out", cand(1, 4), [Tiers]int{1, 4, 4, 4}},
		{"the top steps left out", cand(1, 2), [Tiers]int{1, 2, 2, 2}},
		{"only the local and the trusted", cand(1, 3), [Tiers]int{1, 3, 3, 3}},
	}
	for _, c := range cases {
		for tier := 0; tier < Tiers; tier++ {
			if got := c.cands[tierCandidate(s, c.cands, tier)].Step; got != c.want[tier] {
				t.Errorf("%s, tier %d: step %d, want %d", c.name, tier, got, c.want[tier])
			}
		}
	}
}

// The cut: a message longer than head and tail together is its first and
// last characters, counted as runes, joined by the marker line.
func TestTierTextIsCut(t *testing.T) {
	s := base()
	s.VerdictHeadChars, s.VerdictTailChars = 5, 3
	cases := map[string]string{
		"":           "",
		"short":      "short",
		"eight ch":   "eight ch",
		"ninechars":  "ninec" + cutMarker + "ars",
		"ééééé-üüü!": "ééééé" + cutMarker + "üü!",
	}
	for in, want := range cases {
		if got := tierText(s, in); got != want {
			t.Errorf("tierText(%q) = %q, want %q", in, got, want)
		}
	}
	s.VerdictTailChars = 0
	if got := tierText(s, "abcdefgh"); got != "abcde"+cutMarker {
		t.Errorf("with no tail: %q", got)
	}
	s = tiersBase()
	long := strings.Repeat("a", 2800) + strings.Repeat("m", 5000) + strings.Repeat("z", 1200)
	if got := tierText(s, long); got != strings.Repeat("a", 2800)+cutMarker+strings.Repeat("z", 1200) {
		t.Errorf("the defaults cut a long message to %d characters", len(got))
	}
}

func TestParseTierSteps(t *testing.T) {
	got, err := ParseTierSteps(" 0=local-chat , 1 = small-hosted,2=mid-hosted, 3=large-hosted ,")
	if err != nil || !reflect.DeepEqual(got, []string{"local-chat", "small-hosted", "mid-hosted", "large-hosted"}) {
		t.Errorf("ParseTierSteps = %v, %v", got, err)
	}
	if got, err := ParseTierSteps("  "); got != nil || err != nil {
		t.Errorf("empty: %v, %v", got, err)
	}
	for _, bad := range []string{"0=a,1=b,2=c", "0=a,1=b,2=c,3=d,3=e", "0=a,1=b,2=c,4=d", "0=a,1=b,2=c,3=", "a,b,c,d", "0=a,1=b,2=c,x=d", "-1=a,0=a,1=b,2=c,3=d"} {
		if _, err := ParseTierSteps(bad); err == nil {
			t.Errorf("ParseTierSteps(%q) was not refused", bad)
		}
	}
}

// The tier steps must be on the ladder, in its order.
func TestTierStepsAreOnTheLadder(t *testing.T) {
	s := tiersBase()
	s.TierSteps = []string{"local-chat", "small-hosted", "mid-hosted", "large-hosted"}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	s.TierSteps = []string{"local-chat", "small-hosted", "huge-hosted", "large-hosted"}
	if err := s.Check(); err == nil || !strings.Contains(err.Error(), "not on the ladder") {
		t.Errorf("a name not on the ladder: %v", err)
	}
	s.TierSteps = []string{"local-chat", "mid-hosted", "small-hosted", "large-hosted"}
	if err := s.Check(); err == nil || !strings.Contains(err.Error(), "lower step") {
		t.Errorf("a higher tier on a lower step: %v", err)
	}
	s.TierSteps = []string{"local-chat", "mid-hosted"}
	if err := s.Check(); err == nil {
		t.Error("two tier steps were taken")
	}
	// With an empty ladder there is no Auto, and the steps are not held to it.
	s.Ladder, s.TierSteps = nil, []string{"a", "b", "c", "d"}
	if err := s.Check(); err != nil {
		t.Errorf("an empty ladder with tier steps: %v", err)
	}
	if _, err := Route(context.Background(), Input{Settings: s, Usable: usable}); err == nil || err.(*Refusal).Code != CodeNoLadder {
		t.Errorf("an empty ladder with tier steps routed with %v", err)
	}
}

// What the tier question is shown and asked: the message's text alone, cut,
// never the facts; the tier question with the settings' wording, and the
// effort.
func TestTheTierRequest(t *testing.T) {
	s := tiersBase()
	s.VerdictHeadChars, s.VerdictTailChars = 10, 6
	v := tierSays([Tiers]float64{0.9, 0.05, 0.03, 0.02}, "low")
	text := "  Sort the seed packets by month, every packet, then tell me the count.  "
	f := Facts{Text: text, Tokens: 900, Tools: 3, PreviousStep: "mid-hosted", Turns: 4}
	if _, err := Route(context.Background(), Input{Settings: s, Facts: f, Usable: usable, Verdict: v.fn}); err != nil {
		t.Fatal(err)
	}
	req := v.sent[0]
	if req.State != "Sort the s"+cutMarker+"count." || strings.Contains(req.State, "Facts") || strings.Contains(req.State, "Mid hosted") {
		t.Errorf("the state is %q", req.State)
	}
	if len(req.Questions) != 2 || req.Questions[0].ID != QuestionTier || req.Questions[1].ID != QuestionEffort {
		t.Fatalf("the questions are %+v", req.Questions)
	}
	tier := req.Questions[0]
	if tier.Type != seam.QuestionScore || tier.Instructions != s.TierInstructions || len(tier.Options) != Tiers {
		t.Errorf("the tier question is %+v", tier)
	}
	for i, o := range tier.Options {
		if o.ID != seam.LevelIDs(Tiers)[i] || o.Description != s.TierLevels[i] {
			t.Errorf("level %d is %+v", i, o)
		}
	}
	if err := seam.ValidateDecisionRequest(req); err != nil {
		t.Error(err)
	}
	// A short message is sent whole, and no text is said.
	v = tierSays([Tiers]float64{0.9, 0.05, 0.03, 0.02}, "low")
	if _, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Text: " What day is it? "}, Usable: usable, Verdict: v.fn}); err != nil || v.sent[0].State != "What day is it?" {
		t.Errorf("a short message: %v, %q", err, v.sent[0].State)
	}
	v = tierSays([Tiers]float64{0.9, 0.05, 0.03, 0.02}, "low")
	if _, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Images: true}, Usable: usable, Verdict: v.fn}); err != nil || v.sent[0].State != "(no text)" {
		t.Errorf("no text: %v, %q", err, v.sent[0].State)
	}
	// The kind question rides on the same call.
	v = tierSays([Tiers]float64{0.9, 0.05, 0.03, 0.02}, "low")
	res, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Text: "x"}, Usable: usable, Verdict: v.fn, Kinds: Kinds})
	if err != nil || len(v.sent[0].Questions) != 3 || res.Record.Kind != KindAnswer {
		t.Errorf("with the kind question: %v, %+v, %+v", err, v.sent[0].Questions, res.Record)
	}
}

// Tiers mode on the owner's example ladder: each tier to its step, the
// measured rule's move up, the effort, the record and the reason, and
// router.min_confidence not used.
func TestTierVerdict(t *testing.T) {
	cases := []struct {
		name     string
		probs    [Tiers]float64
		facts    Facts
		want     string
		answered string
		p        float64
		movedUp  bool
		reason   string
	}{
		{name: "tier 0 stays local", probs: [Tiers]float64{0.41, 0.31, 0.16, 0.12}, want: "local-chat", answered: "local-chat", p: 0.41,
			reason: "Local model, tier 0, effort low, decision 0.41"},
		{name: "tier 1, sure", probs: [Tiers]float64{0.1, 0.8, 0.05, 0.05}, want: "small-hosted", answered: "small-hosted", p: 0.8,
			reason: "Small hosted, tier 1, effort low, decision 0.80"},
		{name: "tier 3, sure", probs: [Tiers]float64{0.01, 0.02, 0.07, 0.9}, want: "large-hosted", answered: "large-hosted", p: 0.9,
			reason: "Large hosted, tier 3, effort low, decision 0.90"},
		{name: "spread: the rule climbs past the most probable tier", probs: [Tiers]float64{0.15, 0.45, 0.05, 0.35}, want: "large-hosted",
			answered: "small-hosted", p: 0.45, movedUp: true, reason: "Moved up to tier 3: decision unsure (0.45)"},
		{name: "unsure but under min_confidence does not move up by it", probs: [Tiers]float64{0.15, 0.58, 0.17, 0.1}, want: "small-hosted",
			answered: "small-hosted", p: 0.58, reason: "Small hosted, tier 1, effort low, decision 0.58"},
		{name: "an image: tier 0's local step cannot take it, so up", probs: [Tiers]float64{0.9, 0.05, 0.03, 0.02}, facts: Facts{Images: true},
			want: "small-hosted", answered: "small-hosted", p: 0.9, reason: "Small hosted, tier 0, effort low, decision 0.90"},
		{name: "over the size limit: tier 1 moves to the middle", probs: [Tiers]float64{0.1, 0.8, 0.05, 0.05}, facts: Facts{Tokens: 150000},
			want: "mid-hosted", answered: "mid-hosted", p: 0.8, reason: "Mid hosted, tier 1, effort low, decision 0.80"},
	}
	for _, c := range cases {
		v := tierSays(c.probs, "low")
		f := c.facts
		if f.Text == "" {
			f.Text = "An invented task."
		}
		res, err := Route(context.Background(), Input{Settings: tiersBase(), Facts: f, Usable: usable, Verdict: v.fn})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		r := res.Record
		if res.Model.Name != c.want || r.StepAnswered != c.answered || r.Probability != c.p || r.MovedUp != c.movedUp ||
			res.Reason != c.reason || res.Effort != seam.EffortLow || r.EffortAnswered != seam.EffortLow || r.RulesOnly {
			t.Errorf("%s: %s, answered %s at %v, moved up %v, %q", c.name, res.Model.Name, r.StepAnswered, r.Probability, r.MovedUp, res.Reason)
		}
	}
	// The effort is capped as before.
	s := tiersBase()
	s.MaxEffort = seam.EffortMedium
	v := tierSays([Tiers]float64{0.9, 0.05, 0.03, 0.02}, "high")
	if res, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Text: "x"}, Usable: usable, Verdict: v.fn}); err != nil || res.Effort != seam.EffortMedium {
		t.Errorf("the effort cap: %v, %s", err, res.Effort)
	}
	// Named tier steps.
	s = tiersBase()
	s.TierSteps = []string{"local-chat", "local-chat", "mid-hosted", "mid-hosted"}
	v = tierSays([Tiers]float64{0.1, 0.8, 0.05, 0.05}, "low")
	if res, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Text: "x"}, Usable: usable, Verdict: v.fn}); err != nil || res.Model.Name != "local-chat" {
		t.Errorf("tier 1 named to the local step went to %s, %v", res.Model.Name, err)
	}
	// An answer to the steps question, or with the tier left out, is the
	// rules alone.
	v = says("mid-hosted", 0.9, "low")
	if res, err := Route(context.Background(), Input{Settings: tiersBase(), Facts: Facts{Text: "x"}, Usable: usable, Verdict: v.fn}); err != nil || res.Record.RulesOnlyWhy != OnlyError {
		t.Errorf("a steps answer to the tier question: %v, %+v", err, res.Record)
	}
}

// A held chat never gets a hosted step in tiers mode, whatever tier the
// verdict is sure of: a hosted tier's step is never a candidate, so it
// moves to a local or trusted one.
func TestTiersNeverGiveAHeldChatAHostedStep(t *testing.T) {
	s := tiersBase()
	s.Ladder = []Rung{{Name: "small-hosted"}, {Name: "local-chat"}, {Name: "large-hosted"}, {Name: "trusted-chat"}, {Name: "mid-hosted"}}
	for tier := 0; tier < Tiers; tier++ {
		for _, sure := range []float64{0.97, 0.4} {
			var probs [Tiers]float64
			for i := range probs {
				probs[i] = (1 - sure) / float64(Tiers-1)
			}
			probs[tier] = sure
			v := tierSays(probs, "high")
			res, err := Route(context.Background(), Input{Settings: s, Facts: Facts{Text: "A held task.", Held: true}, Usable: usable, Verdict: v.fn})
			if err != nil || !res.Model.MayReadSensitive() {
				t.Errorf("tier %d at %v: a held chat got %s, %v", tier, sure, res.Model.Name, err)
			}
			if v.calls != 1 || v.models[0] != "house-decide" || !v.sensitive[0] {
				t.Errorf("tier %d: the verdict went to %v, sensitive %v", tier, v.models, v.sensitive)
			}
		}
	}
}
