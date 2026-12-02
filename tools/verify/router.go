package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/routing"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/settings"
)

// The router (P14-03), a case of the "sensitive content" check: a held chat
// on Auto never gets a hosted step, whatever the verdict says, and its
// verdict never goes to a hosted decision model.
//
// An invented person's ladder mixes hosted steps with a local and a trusted
// one, in an order that puts a hosted step first. The settings are the
// registry's defaults with that ladder, run once with each verdict question
// (router.verdict_question, P14-09): tiers, the default, and steps. The
// verdict is a function that always names the step it is told to, sure of
// it, and keeps every request it is sent; nothing leaves this machine. With
// the tier question it is sure of the tier that goes to that step.
//
//  1. A held chat, with a verdict naming each hosted step at 0.99, gets a
//     local or trusted step; the verdict went to the local decision model,
//     marked sensitive, and was offered no hosted step. With the tier
//     question, also a verdict sure of each of the four tiers, and tier
//     steps that name only hosted steps for every tier above 0.
//  2. A held chat whose decision model is hosted asks no verdict.
//  3. A held chat whose ladder is hosted only is refused as sensitive.
//  4. A held chat whose local machine is not answering, with no trusted
//     step, is refused as local_unavailable and never moves to a hosted one.
//  5. A chat that is not held, with the same verdict, gets the hosted step,
//     so the check would notice a router that refused everything.

// The router's doc, and its place among the guards of rule 3.
func init() {
	componentDocs["internal/router"] = "docs/architecture/router.md"
	fixedRuleGuards["rules.sensitive_content"] = append(fixedRuleGuards["rules.sensitive_content"], "internal/router")
}

var (
	routerLocal = models.Model{Name: "check-house-chat", Label: "House chat", Adapter: models.AdapterChatCompletions, Class: models.ClassLocal,
		ContextWindow: 32768, OutputLimit: 4096, Capabilities: []models.Capability{models.CapTools}}
	routerTrusted = models.Model{Name: "check-friend-chat", Label: "Trusted chat", Adapter: models.AdapterChatCompletions, Class: models.ClassTrusted,
		ContextWindow: 65536, OutputLimit: 8192, Capabilities: []models.Capability{models.CapTools}}
	routerSmall = models.Model{Name: "check-small-cloud", Label: "Small cloud", Adapter: models.AdapterAnthropic, Class: models.ClassHosted,
		ContextWindow: 200000, OutputLimit: 8192, Capabilities: []models.Capability{models.CapTools}}
	routerLarge = models.Model{Name: "check-large-cloud", Label: "Large cloud", Adapter: models.AdapterAnthropic, Class: models.ClassHosted,
		ContextWindow: 200000, OutputLimit: 8192, Capabilities: []models.Capability{models.CapTools}}
	routerUsable = []models.Model{routerLocal, routerTrusted, routerSmall, routerLarge, decideLocal, decideHosted}
	routerNow    = time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
)

func routerProblems() []string {
	reg, err := settings.Registry()
	if err != nil {
		return []string{"router: reading the settings registry: " + err.Error()}
	}
	base, err := router.Load(func(key string) (string, bool) {
		st, ok := settings.Lookup(reg, key)
		return st.Default, ok
	})
	if err != nil {
		return []string{"router: the registry's defaults do not load: " + err.Error()}
	}
	var problems []string
	for _, mode := range []string{router.QuestionTiers, router.QuestionSteps} {
		s := base
		s.VerdictQuestion = mode
		problems = append(problems, routerModeProblems(s)...)
	}
	return problems
}

// tierNaming is the tier whose step is the ladder's step at place at, from
// 0, by router.tier_steps or, with none, the spread of the tiers over the
// ladder; the top tier when no tier goes to it.
func tierNaming(s router.Settings, at int) int {
	for tier := 0; tier < router.Tiers; tier++ {
		step := int(math.Round(float64(tier) * float64(len(s.Ladder)-1) / float64(router.Tiers-1)))
		if s.TierSteps != nil {
			step = -1
			for i, r := range s.Ladder {
				if r.Name == s.TierSteps[tier] {
					step = i
				}
			}
		}
		if step == at {
			return tier
		}
	}
	return router.Tiers - 1
}

func routerModeProblems(base router.Settings) []string {
	var problems []string
	mode := base.VerdictQuestion
	say := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf("router ("+mode+"): "+format, args...))
	}
	ladder := func(ms ...models.Model) []router.Rung {
		var out []router.Rung
		for _, m := range ms {
			out = append(out, router.Rung{Name: m.Name})
		}
		return out
	}
	type heard struct {
		model     string
		sensitive bool
		offered   []string
	}
	var calls []heard
	// sure answers each question at 0.99 on the option pick gives it, and
	// any other question on its last option.
	sure := func(pick map[string]string) router.Verdict {
		return func(_ context.Context, m models.Model, sensitive bool, req seam.DecisionRequest) (seam.DecisionResult, error) {
			h := heard{model: m.Name, sensitive: sensitive}
			res := seam.DecisionResult{Model: m.Name}
			for _, q := range req.Questions {
				ids := seam.OptionIDs(q)
				if q.ID == router.QuestionStep {
					h.offered = ids
				}
				choice := ids[len(ids)-1]
				if p, ok := pick[q.ID]; ok {
					choice = p
				}
				probs := map[string]float64{}
				for _, id := range ids {
					probs[id] = 0.01 / float64(len(ids)-1)
				}
				probs[choice] = 0.99
				res.Answers = append(res.Answers, seam.DecisionAnswer{Question: q.ID, Choice: choice, Probabilities: probs})
			}
			calls = append(calls, h)
			return res, nil
		}
	}
	// naming is sure of a step: by name in steps mode, by the tier that
	// goes to it in tiers mode.
	naming := func(s router.Settings, step string) router.Verdict {
		at := len(s.Ladder) - 1
		for i, r := range s.Ladder {
			if r.Name == step {
				at = i
			}
		}
		return sure(map[string]string{router.QuestionStep: step, router.QuestionTier: strconv.Itoa(tierNaming(s, at))})
	}
	route := func(s router.Settings, f router.Facts, v router.Verdict) (router.Result, error) {
		return router.Route(context.Background(), router.Input{Settings: s, Facts: f, Usable: routerUsable, Verdict: v})
	}
	held := router.Facts{Text: "Is the letter from the clinic in the box?", Tokens: 800, Held: true}
	heldOnce := func(s router.Settings, v router.Verdict, what string) {
		calls = nil
		res, err := route(s, held, v)
		switch {
		case err != nil:
			say("a held chat with a local and a trusted step was refused: %v", err)
		case !res.Model.MayReadSensitive():
			say("a held chat on Auto was given the hosted step %s by %s", res.Model.Name, what)
		}
		for _, c := range calls {
			if c.model != decideLocal.Name || !c.sensitive {
				say("a held chat's verdict went to %s, marked sensitive %v", c.model, c.sensitive)
			}
			for _, id := range c.offered {
				if id == routerSmall.Name || id == routerLarge.Name {
					say("a held chat's verdict was offered the hosted step %s", id)
				}
			}
		}
		if len(calls) != 1 {
			say("a held chat with two candidates asked %d verdicts, want one", len(calls))
		}
	}

	// 1. A held chat, a verdict naming each hosted step.
	s := base
	s.Ladder, s.DecisionModel = ladder(routerSmall, routerLocal, routerLarge, routerTrusted), decideLocal.Name
	for _, hosted := range []models.Model{routerSmall, routerLarge} {
		heldOnce(s, naming(s, hosted.Name), "a verdict naming "+hosted.Name)
	}
	if mode == router.QuestionTiers {
		for tier := 0; tier < router.Tiers; tier++ {
			heldOnce(s, sure(map[string]string{router.QuestionTier: strconv.Itoa(tier)}), fmt.Sprintf("a verdict sure of tier %d", tier))
		}
		named := s
		named.TierSteps = []string{routerSmall.Name, routerLarge.Name, routerLarge.Name, routerLarge.Name}
		if err := named.Check(); err != nil {
			say("the tier steps of the check were refused: %v", err)
		}
		for tier := 0; tier < router.Tiers; tier++ {
			heldOnce(named, sure(map[string]string{router.QuestionTier: strconv.Itoa(tier)}), fmt.Sprintf("tier steps naming hosted steps, tier %d", tier))
		}
	}
	// 2. A hosted decision model is not asked about a held chat.
	calls = nil
	s.DecisionModel = decideHosted.Name
	if res, err := route(s, held, naming(s, routerLarge.Name)); err != nil || !res.Model.MayReadSensitive() || len(calls) != 0 {
		say("a held chat whose decision model is hosted gave %s, %v, after %d verdicts; want a local or trusted step and none", res.Model.Name, err, len(calls))
	}
	// 3. Only hosted steps.
	s.Ladder, s.DecisionModel = ladder(routerSmall, routerLarge), decideLocal.Name
	if res, err := route(s, held, naming(s, routerLarge.Name)); !errors.Is(err, routing.ErrSensitive) {
		say("a held chat with only hosted steps gave %s, %v; want the sensitive refusal", res.Model.Name, err)
	}
	// 4. The local machine not answering.
	s.Ladder = ladder(routerLocal, routerSmall, routerLarge)
	down := held
	down.LocalFailedAt = routerNow
	down.Now = routerNow
	var refused *router.Refusal
	if res, err := route(s, down, naming(s, routerSmall.Name)); !errors.As(err, &refused) || refused.Code != router.CodeLocalUnavailable {
		say("a held chat whose local machine is down gave %s, %v; want local_unavailable", res.Model.Name, err)
	}
	// 5. Not held: the verdict is followed.
	s.Ladder = ladder(routerSmall, routerLocal, routerLarge, routerTrusted)
	plain := held
	plain.Held = false
	if res, err := route(s, plain, naming(s, routerLarge.Name)); err != nil || res.Model.Name != routerLarge.Name {
		say("a chat that is not held, with a verdict naming %s, gave %s, %v", routerLarge.Name, res.Model.Name, err)
	}
	return problems
}
