package turn

import (
	"context"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools/approval"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
)

// Ask only when it matters (P10-11). A click or a typing in the agent's
// browser that only browses is reading: approveStep asks
// browser.LookForCall, and gives approval.Decide such a call as one that
// reads and not as one that acts on a signed-in site. approval.Decide is
// unchanged, and so is every other call. A browser call that still asks
// says why in plain words ("This books something."). And when a step fails
// twice, or the agent cannot tell what the person wants, its standing
// instructions tell it to ask a plain question in the chat and end the turn
// (agents.ask_when_unsure_text). docs/architecture/browser-use.md is the
// whole of it.

// KeyAskWhenUnsure is the paragraph added to the standing instructions of a
// call that offers tools.
const KeyAskWhenUnsure = "agents.ask_when_unsure_text"

// browsing says how a call goes to approval.Decide: as one that reads when
// its tool only reads or the call only browses, and as one on a signed-in
// site only when it acts there.
func browsing(toolReadOnly bool, site string, look browser.Look) (readOnly, signedIn bool) {
	return toolReadOnly || look.Browses, site != "" && !look.Browses
}

// plainWhy is the card's sentence for a browser call that asks because the
// chat read outside content or the call acts on a signed-in site: what the
// call does, in plain words. Any other call, and a person who switched
// agents.browser_browse_free off, keep the sentence they had.
func plainWhy(look browser.Look, reason approval.Reason, had string) string {
	if look.Why == "" || look.Browses || (reason != approval.ReasonOutside && reason != approval.ReasonSignedIn) {
		return had
	}
	return look.Why
}

// plainCard puts the plain sentence on the card of a call on a signed-in
// site, in place of the one signedInCard gave. A card that cannot be
// changed keeps the words it has.
func (r *Runner) plainCard(s *tenant.Store, t row, a approvalRow, look browser.Look) approvalRow {
	why := plainWhy(look, approval.ReasonSignedIn, a.Why)
	if why == a.Why {
		return a
	}
	if _, err := s.DB().Exec("UPDATE tool_approvals SET why = ? WHERE id = ?", why, a.ID); err != nil {
		r.logf("turns: %s turn %s: saying on the card of %s why it asks: %v", t.requestID, t.ID, a.Tool, err)
		return a
	}
	a.Why = why
	return a
}

// withAsking adds agents.ask_when_unsure_text to the standing instructions
// of a call that offers tools: what the agent does when a step fails twice
// or it cannot tell what the person wants. A call with no tools, a setting
// that does not read and an empty one add nothing.
func (r *Runner) withAsking(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool) string {
	if len(offered) == 0 {
		return system
	}
	words, err := tenantsettings.Get(ctx, s, r.reg, KeyAskWhenUnsure)
	if err != nil {
		return system
	}
	return withRule(system, strings.TrimSpace(words))
}
