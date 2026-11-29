package turn

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/contextbuild"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Follow-ups on a research report (P8-09). In a chat whose research report
// is done and saved there, a follow-up is one of three things:
//
//   - answered from the report: an ordinary turn, which carries the report's
//     newest version in its context, as every turn of that chat does;
//   - extended: the verdict sorted it as extend, a fourth kind asked only in
//     such a chat. The card stands in place of the reply, as P8-07's does,
//     for a small research pass whose findings are written into the same
//     report as a new version. Under research.suggest_confidence the turn
//     answers from the report and its reply carries "Extend the report
//     instead", which opens that card;
//   - new research: the verdict sorted it as research, and P8-07's card is
//     shown for a new task and a new report.
//
// The research runner gives itself to the turn runner once, as P8-07's
// ResearchOffers; ReportFollowUps is a second interface the same runner
// has, found on it when it is used, so P8-07's hook is unchanged.
//
// docs/architecture/research-mode.md, "Follow-ups on a report", is the
// contract.

// The settings this file reads, in settings/agents.json.
const (
	// KeyFollowupReportChars is the most characters of the report a turn of
	// its chat carries (install).
	KeyFollowupReportChars = "research.followup_report_chars"
	// KeyFollowupReportHeading is what the report is introduced with in a
	// turn's context (install).
	KeyFollowupReportHeading = "research.followup_report_heading"
)

// ExtendCardText is the card's message when it offers to extend the report:
// the reply a turn writes in place of an answer. A screen that draws the card
// draws it in its place.
const ExtendCardText = "This follow-up looks like one the report does not answer yet: a small research pass could find it and add it to the same report, as a new version. " +
	"Keystone is making a plan first, and starts nothing more until you answer: Start research, Just answer, or Edit plan."

// ChatReport is a chat's finished research report, as a turn of that chat
// carries it.
type ChatReport struct {
	// ResearchID is the research task whose report it is: the one that wrote
	// it, or the last that extended it.
	ResearchID string
	// ArtifactID is the report's artifact in the chat, Version its newest
	// version, Title its title and Content that version's text.
	ArtifactID string
	Version    int
	Title      string
	Content    string
	// Sensitive says the artifact holds content from a sensitive space.
	Sensitive bool
}

// ReportFollowUps is the research runner's side of follow-ups on a report.
type ReportFollowUps interface {
	// ReportOf returns the chat's finished report: the newest research task
	// of the chat that is done and whose report is an artifact of that chat.
	// ok is false when it has none.
	ReportOf(ctx context.Context, s *tenant.Store, chatID string) (ChatReport, bool)
	// Extend makes a research task for the card that extends the chat's
	// report: its plan starts at once, and nothing more starts without the
	// person's answer. It returns the task's id. An error means no card, and
	// the turn answers.
	Extend(ctx context.Context, s *tenant.Store, o ResearchOffer) (string, error)
}

// reportFollowUps is the research runner as follow-ups need it, or nil.
func (r *Runner) reportFollowUps() ReportFollowUps {
	f, _ := r.researchOffers().(ReportFollowUps)
	return f
}

// hasReport says the chat has a finished report.
func (r *Runner) hasReport(ctx context.Context, s *tenant.Store, chatID string) bool {
	f := r.reportFollowUps()
	if f == nil {
		return false
	}
	_, ok := f.ReportOf(ctx, s, chatID)
	return ok
}

// offerExtend shows the card that extends the report in place of the reply,
// when the verdict sorted the message as extend with enough confidence, and
// says so: the turn then ends. Under the level, or when no card can be made,
// the verdict is marked to carry the action and the turn answers from the
// report.
func (r *Runner) offerExtend(ctx context.Context, s *tenant.Store, t *row, tail int64, say func(string, any)) (bool, *TurnError) {
	tr := t.route
	if tr == nil || !tr.routed || tr.VerdictID == "" || tr.rec.Kind != router.KindExtend {
		return false, nil
	}
	f := r.reportFollowUps()
	if f == nil {
		return false, nil
	}
	mark := func(offer, researchID string) {
		if _, err := s.DB().Exec("UPDATE router_verdicts SET research_offer = ?, research_id = ? WHERE id = ?", offer, researchID, tr.VerdictID); err != nil {
			r.logf("turns: %s turn %s: keeping how extending the report was offered: %v", t.requestID, t.ID, err)
		}
	}
	level, err := strconv.ParseFloat(r.setting(ctx, s, KeyResearchSuggestConfidence), 64)
	if err != nil {
		r.logf("turns: %s turn %s: %s does not read, so extending the report is offered below the reply: %v", t.requestID, t.ID, KeyResearchSuggestConfidence, err)
		level = 2 // never reached: the action, never the card
	}
	if tr.rec.KindProbability < level {
		mark(OfferAction, "")
		return false, nil
	}
	id, err := f.Extend(ctx, s, ResearchOffer{ChatID: t.ChatID, TurnID: t.ID, VerdictID: tr.VerdictID, RequestID: t.requestID,
		Actor: t.actor, Question: newestText(s, *t), Probability: tr.rec.KindProbability})
	if err != nil {
		r.logf("turns: %s turn %s: no card to extend the report, so the turn answers: %v", t.requestID, t.ID, err)
		mark(OfferAction, "")
		return false, nil
	}
	mark(OfferCard, id)
	msg, err := r.store(s, *t, tail, seam.RoleAssistant, []seam.Block{{Type: seam.BlockText, Text: ExtendCardText}}, meta{stopReason: string(seam.StopEnd)})
	if err != nil {
		r.logf("turns: %s turn %s: writing the card's message: %v", t.requestID, t.ID, err)
		return true, &TurnError{Code: CodeFailed, Message: "The turn failed inside Keystone. The reason is in the server's log."}
	}
	if _, err := s.DB().Exec("UPDATE turns SET stop_reason = ? WHERE id = ?", string(seam.StopEnd), t.ID); err != nil {
		r.logf("turns: %s turn %s: noting the card's end: %v", t.requestID, t.ID, err)
	}
	say(EventMessage, msg)
	return true, nil
}

// reportItems are what a call of a chat with a finished report carries of
// it: its newest version, under the heading, cut at the most characters. A
// report of a sensitive space reaches only a call whose every model may read
// such content; the chat it is in is held, so its calls are such calls.
func (r *Runner) reportItems(ctx context.Context, s *tenant.Store, t row, p seam.Provider, m models.Model) []contextbuild.Item {
	f := r.reportFollowUps()
	if f == nil {
		return nil
	}
	rep, ok := f.ReportOf(ctx, s, t.ChatID)
	if !ok || strings.TrimSpace(rep.Content) == "" {
		return nil
	}
	if rep.Sensitive && !readsSensitive(p, m) {
		return nil
	}
	most, err := strconv.Atoi(r.setting(ctx, s, KeyFollowupReportChars))
	if err != nil || most < 0 {
		most = 0
	}
	if most == 0 {
		return nil // switched off
	}
	content := rep.Content
	if runes := []rune(content); len(runes) > most {
		content = string(runes[:most]) + "\n\n[Cut here: the rest is in the artifact.]"
	}
	heading := r.setting(ctx, s, KeyFollowupReportHeading)
	text := fmt.Sprintf("%s\n\nThe report “%s”, version %d (artifact %s):\n\n%s", heading, rep.Title, rep.Version, rep.ArtifactID, content)
	return []contextbuild.Item{{Label: fmt.Sprintf("research report “%s”, version %d", rep.Title, rep.Version), Text: strings.TrimSpace(text), Ref: "artifact:" + rep.ArtifactID}}
}

// VerdictKind is the kind a verdict sorted its message as, or nothing: the
// card a "Research this instead" opens is an extension when it is extend.
func VerdictKind(ctx context.Context, s *tenant.Store, verdictID string) (string, error) {
	var kind string
	err := s.DB().QueryRowContext(ctx, "SELECT kind FROM router_verdicts WHERE id = ?", verdictID).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return kind, err
}
