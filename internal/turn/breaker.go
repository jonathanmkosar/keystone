package turn

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"keystone/internal/fixes"
	"keystone/internal/knowledge/memory"
	"keystone/internal/problems"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
)

// The breakers (P23-01, decision 1119). A run that goes round in circles is
// stopped long before the step limit: the same call that gives the same
// result over and over, the same call that fails the same way, or one call
// after another that the person or their rules refuse. The model is told
// with the result, and is asked to say what it tried and put one plain
// question. If it calls a tool all the same, none is run and the turn ends
// with a note, as at the step limit.
//
// It is kept with the turn's work and not stored: a turn that goes on after
// a restart counts from nothing again.

// Breakers is the values of the install's settings the breakers run with,
// all in settings/agents.json. A limit of 0 is off.
type Breakers struct {
	SameResult int    // agents.breaker_same_result
	SameError  int    // agents.breaker_same_error
	Refusals   int    // agents.breaker_refusals
	Note       string // agents.breaker_note
}

// What the model reads after the result that tripped a breaker, and in
// place of a result when it calls a tool after that.
const (
	breakerWords = "Keystone: %s, so going on like this will not help. Do not call another tool now. Tell the person in a few plain words what you tried and what is in the way, and ask one plain question whose answer would let you go on."
	afterBreaker = "This tool was not run. Keystone stopped the turn because it was going round in circles."
)

// breaker counts one turn's calls.
type breaker struct {
	limits Breakers
	// ever is every call and result of the turn so far, and same is how often
	// each came since something new last did.
	ever map[[32]byte]bool
	same map[[32]byte]int
	// refused is how many steps in a row had a call refused, and at the last
	// of them. The calls of one step are made together, so they count once.
	refused, at int
	// over says a breaker tripped: no more tools in this turn, unless the
	// person says something.
	over bool
}

func newBreaker(limits Breakers) *breaker {
	return &breaker{limits: limits, ever: map[[32]byte]bool{}, same: map[[32]byte]int{}}
}

// heard starts the count again: the person has said something meanwhile,
// so what was in the way may not be any more.
func (b *breaker) heard() {
	b.same, b.refused, b.at, b.over = map[[32]byte]int{}, 0, 0, false
}

// saw counts one call's result. It returns why the run is to stop, for the
// model and for the person's problems list, or "" to go on. looped is false
// when it is because calls were refused.
func (b *breaker) saw(step int, c tools.Call, res tools.Result) (why string, looped bool) {
	if b.over || res.Status == tools.StatusStopped {
		return "", false
	}
	if res.Status == tools.StatusRefused {
		if b.at != step {
			b.refused, b.at = b.refused+1, step
		}
		if b.limits.Refusals > 0 && b.refused >= b.limits.Refusals {
			b.over = true
			return fmt.Sprintf("%d steps in a row were refused", b.refused), false
		}
		return "", false
	}
	b.refused, b.at = 0, 0
	key := callAndResult(c, res)
	if !b.ever[key] && !res.Block.IsError {
		// Something new came of it, so the run is getting somewhere: a test
		// that fails again after an edit is not a circle.
		b.same = map[[32]byte]int{}
	}
	b.ever[key] = true
	b.same[key]++
	times := b.same[key]
	most, what := b.limits.SameResult, "the same call gave the same result"
	if res.Block.IsError {
		most, what = b.limits.SameError, "the same call failed the same way"
	}
	if most > 0 && times >= most {
		b.over = true
		return fmt.Sprintf("%s %d times", what, times), true
	}
	return "", false
}

// callAndResult is one call's tool, input and result, as a short value. The
// input is compared as JSON, so its spaces and order do not matter.
func callAndResult(c tools.Call, res tools.Result) [32]byte {
	var input any
	if err := json.Unmarshal(c.Input, &input); err != nil {
		input = string(c.Input)
	}
	raw, _ := json.Marshal([]any{c.Name, input, res.Block.IsError, res.Block.Content})
	return sha256.Sum256(raw)
}

// watch counts a call's result and, when a breaker trips, tells the model
// with it and puts a loop on the person's problems list.
func (r *Runner) watch(ctx context.Context, s *tenant.Store, t row, step int, c tools.Call, res *tools.Result) {
	if t.breaker == nil {
		return
	}
	why, looped := t.breaker.saw(step, c, *res)
	if why == "" {
		return
	}
	r.logf("turns: %s turn %s: stopped by a breaker after %s: %s", t.requestID, t.ID, c.Name, why)
	res.Block.Content = append(append([]seam.Block{}, res.Block.Content...), seam.Block{Type: seam.BlockText, Text: fmt.Sprintf(breakerWords, why)})
	if hidden, err := memory.Incognito(ctx, s, t.ChatID); !looped || err != nil || hidden {
		return // an incognito chat leaves nothing behind
	}
	r.notice(ctx, s, fixes.Noticed{Key: "loop:" + c.Name, How: fixes.Loop, ChatID: t.ChatID, TurnID: t.ID, Tool: c.Name, Input: string(c.Input),
		What: "I went round in circles with " + strings.ReplaceAll(c.Name, "_", " ") + "."})
	what := fmt.Sprintf("A chat went round in circles with %s: %s. Keystone stopped it there.", strings.ReplaceAll(c.Name, "_", " "), why)
	if err := problems.Raise(context.WithoutCancel(ctx), s, "loop."+c.Name, what, "/chats/"+t.ChatID, time.Now()); err != nil {
		r.logf("turns: %s turn %s: noting the loop: %v", t.requestID, t.ID, err)
	}
}
