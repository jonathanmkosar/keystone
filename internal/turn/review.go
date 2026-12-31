package turn

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"keystone/internal/chat"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools/review"
)

// Keystone's own review of a step (P10-31, decision 1051). A tool the
// person set to always asked for a card at every step once the chat had
// read outside content. Now the step is reviewed first: one more call to
// the turn's own model, given the person's own messages of the chat and
// the step's calls and nothing the chat read, says of each call whether it
// follows from what the person asked. A call it clears runs under the
// person's always, as approval.Decide's Cleared; any other shows its card.
//
// The request and the reading of the answer are internal/tools/review's.
// What is here is the turn's side: which turns are reviewed, what the
// person's own messages are, the model call and its record, and the words
// a card gives when a step is not cleared. docs/architecture/step-review.md
// is the whole of it.

// The settings of the review, in settings/agents.json. Each is the
// person's own.
const (
	KeyStepReview        = "agents.step_review"
	KeyStepReviewText    = "agents.step_review_text"
	KeyStepReviewSaid    = "agents.step_review_said_max_chars"
	KeyStepReviewInput   = "agents.step_review_input_max_chars"
	KeyStepReviewTokens  = "agents.step_review_max_tokens"
	KeyStepReviewTimeout = "agents.step_review_timeout"
	KeyStepReviewWhy     = "agents.step_review_why_max_chars"
)

// StepReviewOn is the value of agents.step_review that reviews a step. The
// other value, ask, makes every such call ask, as before the review. No
// value lets such a call run without one or the other.
const StepReviewOn = "review"

// The bounds of the review's settings. A value outside them is brought in.
const (
	reviewSaidMin, reviewSaidMax       = 200, 100000
	reviewInputMin, reviewInputMax     = 100, 100000
	reviewTokensMin, reviewTokensMax   = 50, 16000
	reviewTimeoutMin, reviewTimeoutMax = time.Second, 5 * time.Minute
)

// stepReview is the step a review call is made with. Runner.used records
// it as a call of the kind review.
const stepReview = -3

// sentByPerson marks a turn a signed-in person sent through a route that
// sends a message (turns.sent_by). Every other turn has none: one a job, a
// schedule, a research run or a sub-agent's runner sent from code.
const sentByPerson = "person"

// What tool_approvals.review says of a call.
const (
	reviewCleared    = "cleared"     // the review found it follows from what the person asked
	reviewNotCleared = "not_cleared" // the review judged it and did not find that
	reviewUnreviewed = "unreviewed"  // the review could not judge it at all
)

// What a card adds to its sentence when the review did not clear its call.
const (
	whyNotCleared = "Keystone's review could not tie this step to what you asked."
	whyUnreviewed = "Keystone could not review this step, so it asks."
)

// turnReviewer is the model a turn's steps are reviewed with: the turn's
// own, as the turn opened it, so the review goes only where the chat
// itself may go (fixed rule 3) and behind the same spend cap.
type turnReviewer struct {
	m       models.Model
	p       seam.Provider
	secrets []string
}

// reviewed is what the review said of one call of a step.
type reviewed struct {
	// state is cleared, not_cleared or unreviewed.
	state string
	// why is the review's own short reason: a model's words.
	why string
	// money says the review found that the call moves money, and free that it
	// said plainly that it does not (P23-03). An answer that says neither
	// clears a call for the person's always, as before, and never as their
	// request.
	money, free bool
}

// sentence is what a card adds after why it asks.
func (v reviewed) sentence() string {
	switch {
	case v.state == reviewNotCleared && v.why != "":
		return whyNotCleared + " The review said: “" + v.why + "”"
	case v.state == reviewNotCleared:
		return whyNotCleared
	case v.state == reviewUnreviewed:
		return whyUnreviewed
	}
	return ""
}

// standingWhy is what the record of a cleared call says of why it ran.
func (v reviewed) standingWhy(ran string) string {
	why := ran + " Keystone's review found that it follows from what you asked."
	if v.why != "" {
		why += " The review said: “" + v.why + "”"
	}
	return why
}

// reviewStep reviews the calls of one step that only a review can let run,
// and answers what it said of each, by the call's id. An empty answer says
// no review was made: the review is switched to ask, or the turn is not
// one the person sent. Otherwise every call has an answer, and anything
// that went wrong on the way (a setting that does not read, a model call
// that failed, was refused or ran out of time, an answer that is no
// verdict) leaves the calls unreviewed, so they ask. closing says the
// server is stopping.
func (r *Runner) reviewStep(ctx context.Context, s *tenant.Store, t row, calls []review.Call) (out map[string]reviewed, closing bool) {
	if len(calls) == 0 || r.setting(ctx, s, KeyStepReview) != StepReviewOn {
		return nil, false
	}
	said, task, ok := r.askedOf(ctx, s, t) // in a task's chat, what the task was asked (mandate.go)
	if !ok {
		return nil, false
	}
	said = append(r.saidInSkills(ctx, s, t), said...) // P26: the skills the chat loaded, which the person wrote or approved (skills.go)
	out = make(map[string]reviewed, len(calls))
	for _, c := range calls {
		out[c.ID] = reviewed{state: reviewUnreviewed}
	}
	unreviewed := func(why string) (map[string]reviewed, bool) {
		r.logf("turns: %s turn %s: a step was not reviewed, so its calls ask: %s", t.requestID, t.ID, why)
		return out, false
	}
	if t.reviewer == nil || t.reviewer.p == nil {
		return unreviewed("the turn has no model to review with")
	}
	o, timeout, err := r.reviewOptions(ctx, s)
	if err != nil {
		return unreviewed(err.Error())
	}
	q, err := review.Request(review.Ask{Options: o, Model: t.reviewer.m.Name, Said: said, Task: task, Calls: calls})
	if err != nil {
		if errors.Is(err, review.ErrNothing) {
			return unreviewed("no call's input is short enough to send")
		}
		return unreviewed(err.Error())
	}
	var verdicts map[string]review.Verdict
	for try := 1; ; try++ {
		var why string
		var closing, once, refused bool
		if verdicts, why, closing, once, refused = r.askReview(ctx, s, t, q, timeout); closing {
			return nil, true
		}
		if why == "" {
			break
		}
		if once || try == reviewTries {
			return unreviewed(why)
		}
		// Asked once more before a card is shown for it (decisions 1092, 1093).
		q = q.Again(refused)
		r.logf("turns: %s turn %s: a step is reviewed again: %s", t.requestID, t.ID, why)
	}
	for _, c := range calls {
		v, named := verdicts[c.ID]
		switch {
		case !named:
		case v.Follows:
			out[c.ID] = reviewed{state: reviewCleared, why: v.Why, money: v.Money, free: v.Free}
		default:
			out[c.ID] = reviewed{state: reviewNotCleared, why: v.Why, money: v.Money, free: v.Free}
		}
	}
	return out, false
}

// reviewTries is how many times a step is reviewed at most: a review that
// failed or did not answer with a verdict is asked once more.
const reviewTries = 2

// askReview makes one review call and reads its verdicts. why says what went
// wrong, and once that asking again would do no good: the turn was stopped,
// or the call was refused by the spend cap. refused says that the provider
// would not take the request as it was.
func (r *Runner) askReview(ctx context.Context, s *tenant.Store, t row, q review.Asked, timeout time.Duration) (verdicts map[string]review.Verdict, why string, closing, once, refused bool) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// Nothing of the review is streamed to the chat: its words are a card's,
	// when a call asks, and the record's.
	got := r.call(cctx, s, t, stepReview, t.reviewer.m, t.reviewer.p, t.reviewer.secrets, q.Request, func(string, any) {})
	switch {
	case got.closing:
		return nil, "", true, false, false
	case got.err == nil:
		verdicts, err := q.Read(got.resp)
		if err != nil {
			// How it ended and how much it wrote, and never its words.
			return nil, fmt.Sprintf("the model's answer was not the verdict asked for (%v; %d characters)", err, len([]rune(seam.Text(got.resp.Message)))), false, false, false
		}
		return verdicts, "", false, false, false
	case ctx.Err() != nil:
		return nil, "the turn was stopped", false, true, false
	case cctx.Err() != nil:
		return nil, "the review's call took longer than " + timeout.String(), false, false, false
	case got.failure != nil:
		return nil, "the review's call failed: " + got.failure.Message, false, got.failure.Code == string(seam.ErrSpendCap), got.failure.Code == string(seam.ErrInvalid)
	}
	return nil, "the review's call failed", false, false, false
}

// reviewOptions reads the review's settings for a person.
func (r *Runner) reviewOptions(ctx context.Context, s *tenant.Store) (review.Options, time.Duration, error) {
	var bad []string
	whole := func(key string, least, most int) int {
		n, err := strconv.Atoi(r.setting(ctx, s, key))
		if err != nil {
			bad = append(bad, key)
		}
		return min(max(n, least), most)
	}
	o := review.Options{
		Instruction:     r.setting(ctx, s, KeyStepReviewText),
		SaidMaxChars:    whole(KeyStepReviewSaid, reviewSaidMin, reviewSaidMax),
		InputMaxChars:   whole(KeyStepReviewInput, reviewInputMin, reviewInputMax),
		MaxOutputTokens: whole(KeyStepReviewTokens, reviewTokensMin, reviewTokensMax),
		WhyMaxChars:     whole(KeyStepReviewWhy, 0, review.WhyMost),
	}
	timeout, err := time.ParseDuration(r.setting(ctx, s, KeyStepReviewTimeout))
	if err != nil {
		bad = append(bad, KeyStepReviewTimeout)
	}
	if len(bad) > 0 {
		return review.Options{}, 0, errors.New("these settings do not read: " + strings.Join(bad, ", "))
	}
	return o, min(max(timeout, reviewTimeoutMin), reviewTimeoutMax), review.CheckOptions(o)
}

// personSaid returns the person's own messages of the turn's branch,
// oldest first, for a turn that may be reviewed. ok is false for a turn
// that is not reviewed at all, whose calls ask as they did before the
// review:
//
//   - a turn the person did not send themselves: its row is not marked
//     sent by the person, which only the routes that take a person's
//     message do. A research run's turn and a wiki job's are sent from code
//     and have no mark, as a task's, a schedule's and a sub-agent's have
//     none: those are judged by what they were asked (askedOf, mandate.go);
//   - a turn in a chat, or a turn, one of the runner's hooks claims: a
//     sub-agent's chat, research's, a wiki job's, an unattended run;
//   - a turn whose own message is not among those the person sent, such as
//     a reply written again in a chat a job wrote the message of.
//
// A message counts as the person's only when a turn they sent wrote it,
// and only its text is taken: not a tool's results, which are kept as user
// messages too, not a file's text, and not a line Keystone added. So
// nothing a model, a tool or a job wrote reaches the review as the
// person's words. Anything that cannot be read is not reviewed.
func (r *Runner) personSaid(ctx context.Context, s *tenant.Store, t row) (said []string, ok bool) {
	unread := func(what string, err error) ([]string, bool) {
		r.logf("turns: %s turn %s: %s, so its steps are not reviewed: %v", t.requestID, t.ID, what, err)
		return nil, false
	}
	var by string
	if err := s.DB().QueryRowContext(ctx, "SELECT sent_by FROM turns WHERE id = ?", t.ID).Scan(&by); err != nil {
		return unread("reading who sent the turn", err)
	}
	if by != sentByPerson || t.UserMessageID == 0 {
		return nil, false
	}
	switch {
	case r.o.MaxSteps != nil && r.o.MaxSteps(ctx, s, t.ChatID) >= 1: // a sub-agent's chat (subagents.go)
		return nil, false
	case r.o.ResearchChat != nil && r.o.ResearchChat(ctx, s, t.ChatID): // research's chat (researchslots.go)
		return nil, false
	case r.o.SkipMemory != nil && r.o.SkipMemory(ctx, s, t.ChatID): // a wiki job's chat
		return nil, false
	case r.o.ReplyRoom != nil && r.o.ReplyRoom(ctx, s, t.ID) > 0: // an unattended run's turn (unattended.go)
		return nil, false
	}
	rows, err := s.DB().QueryContext(ctx, `SELECT tm.message_id FROM turn_messages tm JOIN turns t ON t.id = tm.turn_id
		WHERE t.chat_id = ? AND t.sent_by = ?`, t.ChatID, sentByPerson)
	if err != nil {
		return unread("reading which messages the person sent", err)
	}
	defer rows.Close()
	theirs := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return unread("reading which messages the person sent", err)
		}
		theirs[id] = true
	}
	if err := rows.Err(); err != nil {
		return unread("reading which messages the person sent", err)
	}
	if !theirs[t.UserMessageID] {
		return nil, false
	}
	// What they sent while a turn worked is theirs too, and the newest of
	// it is where this turn stands (steer.go).
	newest := t.UserMessageID
	joined, err := steersIn(ctx, s, "chat_id = ?", t.ChatID)
	if err != nil {
		return unread("reading what the person sent meanwhile", err)
	}
	for _, id := range joined {
		theirs[id] = true
	}
	if joined, err = steersIn(ctx, s, "turn_id = ? AND status = 'joined'", t.ID); err != nil {
		return unread("reading what the person sent meanwhile", err)
	}
	if n := len(joined); n > 0 {
		newest = joined[n-1]
	}
	path, err := upTo(s, t.ChatID, newest)
	if err != nil {
		return unread("reading the chat", err)
	}
	for _, m := range path {
		if m.Role != seam.RoleUser || !theirs[m.ID] {
			continue
		}
		var words []string
		results := false
		for _, b := range m.Blocks {
			switch b.Type {
			case seam.BlockToolResult:
				results = true
			case seam.BlockText:
				if strings.TrimSpace(b.Text) != "" {
					words = append(words, b.Text)
				}
			}
		}
		if results || len(words) == 0 {
			continue
		}
		said = append(said, strings.Join(words, "\n"))
	}
	return said, len(said) > 0
}

// upTo returns a chat's branch from its first message down to one message,
// that message included.
func upTo(s *tenant.Store, chatID string, messageID int64) ([]chat.Message, error) {
	var out []chat.Message
	seen := map[int64]bool{}
	for id := messageID; id != 0; {
		if seen[id] {
			return nil, errors.New("the chat's messages form a ring")
		}
		seen[id] = true
		m, err := chat.GetMessage(s, chatID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
		id = m.ParentID
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// noteReview keeps what the review said of a call on the call's row: on
// the standing row of a call it cleared, so a second pass over the step,
// or a restart, does not judge it again, and on the card of a call it did
// not clear.
func noteReview(s *tenant.Store, id string, v reviewed) error {
	if v.state == "" {
		return nil
	}
	_, err := s.DB().Exec("UPDATE tool_approvals SET review = ?, review_why = ? WHERE id = ?", v.state, v.why, id)
	return err
}

// noteCleared keeps a cleared verdict on the standing row of the call it let
// run, with why it ran.
func noteCleared(s *tenant.Store, id string, v reviewed, ran string) error {
	_, err := s.DB().Exec("UPDATE tool_approvals SET review = ?, review_why = ?, why = ? WHERE id = ? AND status = ?", v.state, v.why, v.standingWhy(ran), id, approvalStanding)
	return err
}
