package router

import (
	"fmt"
	"math"

	"github.com/jonathanmkosar/keystone/internal/seam"
)

// The tier question (P14-09). With router.verdict_question at tiers, the
// default, the verdict asks the question the owner measured on his decision
// model: a score over four tiers of model, worded by the settings, on the
// newest message's text alone, cut to its head and tail when it is long.
// The answer becomes a tier by the measured rule (TierOf), and the tier a
// candidate by router.tier_steps (tierCandidate). The effort and kind
// questions ride on the same call, as they do in steps mode.
//
// docs/architecture/router.md, "The tier question", and decision 0997
// describe it.

// QuestionTier is the tier question's id.
const QuestionTier = "tier"

// Tiers is how many tiers the tier question has: the four the measurement
// asked about. The levels' wording is settings; their number is the shape
// of the measured question, and router.tier_steps names a step for each.
const Tiers = 4

// tierSlack is how far below the quantile a sum of probabilities still
// reaches it, for the rounding of adding them up: 0.2+0.5 is a hair under
// 0.7 in floating point, and is meant to reach it.
const tierSlack = 1e-9

// cutMarker joins the head and the tail of a long message.
const cutMarker = "\n[...]\n"

// TierOf is the measured rule. probabilities are the tiers', tier 0 first.
// When tier 0 is the most probable (on a tie with a higher tier too), the
// tier is 0. Otherwise the probabilities are added from tier 0 upward and
// the tier is the first whose sum reaches quantile, and never tier 0 from
// this step: a message the decision model does not put most surely on the
// small local model leaves it. When no sum reaches the quantile, as when
// the endpoint's rounding leaves the total under it, the tier is the top.
func TierOf(probabilities []float64, quantile float64) int {
	if mostProbableTier(probabilities) == 0 {
		return 0
	}
	sum := 0.0
	for i, p := range probabilities {
		sum += p
		if i > 0 && sum >= quantile-tierSlack {
			return i
		}
	}
	return len(probabilities) - 1
}

// tierStep is the ladder's place, from 0, of the step for a tier: the one
// router.tier_steps names, or with none, round(tier*(n-1)/3) of the n
// steps, so the tiers spread from the smallest step to the largest.
func tierStep(s Settings, tier int) int {
	if s.TierSteps != nil {
		return s.ladderIndex(s.TierSteps[tier])
	}
	n := len(s.Ladder)
	if n <= 1 {
		return 0
	}
	return int(math.Round(float64(tier) * float64(n-1) / float64(Tiers-1)))
}

// tierCandidate is the candidate a tier goes to: its step when that step is
// a candidate, or else the next candidate above it, as moving up already
// works (decision 0673), or with none above, the highest candidate. A step
// the rules left out for this call (an image the model cannot take, the
// local machine down, a held chat) is never chosen.
func tierCandidate(s Settings, cands []Candidate, tier int) int {
	at := tierStep(s, tier)
	for i, c := range cands {
		if c.Step-1 >= at {
			return i
		}
	}
	return len(cands) - 1
}

// tierText is the newest message's text as the tier question sees it: when
// it is longer than router.verdict_head_chars and router.verdict_tail_chars
// together, its first and last characters joined by a marker line. The
// measurement found the same accuracy, and the slowest decision 1.2 s in
// place of 15 s.
func tierText(s Settings, text string) string {
	r := []rune(text)
	if len(r) <= s.VerdictHeadChars+s.VerdictTailChars {
		return text
	}
	return string(r[:s.VerdictHeadChars]) + cutMarker + string(r[len(r)-s.VerdictTailChars:])
}

// tierQuestion is the tier question with the settings' wording.
func tierQuestion(s Settings) seam.DecisionQuestion {
	levels := make([]seam.DecisionOption, Tiers)
	for i, ids := range seam.LevelIDs(Tiers) {
		levels[i] = seam.DecisionOption{ID: ids, Description: s.TierLevels[i]}
	}
	return seam.DecisionQuestion{ID: QuestionTier, Type: seam.QuestionScore, Instructions: s.TierInstructions, Options: levels}
}

// tierProbabilities are a tier answer's probabilities, tier 0 first. The
// answer was checked against the request, so each level has one.
func tierProbabilities(a seam.DecisionAnswer) []float64 {
	out := make([]float64, Tiers)
	for i, id := range seam.LevelIDs(Tiers) {
		out[i] = a.Probabilities[id]
	}
	return out
}

// mostProbableTier is the tier with the highest probability, the lower of
// two equal ones, or 0 with none.
func mostProbableTier(probabilities []float64) int {
	top := 0
	for i, p := range probabilities {
		if p > probabilities[top] {
			top = i
		}
	}
	return top
}

// tierChoice is what a tier verdict comes to for these candidates: the
// candidate the most probable tier goes to and that tier's probability,
// which the record keeps as the step answered, and the candidate the
// measured rule's tier goes to, which is chosen. MovedUp is the second
// above the first: the rule climbed past the most probable tier.
type tierChoice struct {
	answered, chosen int
	top, tier        int
	probability      float64
}

func chooseTier(s Settings, cands []Candidate, a seam.DecisionAnswer) tierChoice {
	probs := tierProbabilities(a)
	top := mostProbableTier(probs)
	tier := TierOf(probs, s.TierQuantile)
	return tierChoice{
		answered: tierCandidate(s, cands, top), chosen: tierCandidate(s, cands, tier),
		top: top, tier: tier, probability: probs[top],
	}
}

// reason is the reason line for a tier verdict.
func (c tierChoice) reason(cands []Candidate, effort seam.Effort) string {
	if c.chosen > c.answered {
		return fmt.Sprintf("Moved up to tier %d: decision unsure (%.2f)", c.tier, c.probability)
	}
	return fmt.Sprintf("%s, tier %d, effort %s, decision %.2f", label(cands[c.chosen].Model), c.tier, effort, c.probability)
}
