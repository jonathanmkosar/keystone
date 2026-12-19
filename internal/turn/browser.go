package turn

import (
	"context"
	"strconv"
	"strings"

	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools/browser"
)

// Browser use (P10-03): the browser's tools are offered only to a person who
// has switched agents.browser_use on, and it ships off. A call the model
// makes to one anyway is refused without asking the person (approveStep),
// and the tool itself reads the same switch. docs/architecture/browser-use.md
// is the whole of it.

// browserOn reports whether the person has switched browser use on. A
// switch that cannot be read is off.
func (r *Runner) browserOn(ctx context.Context, s *tenant.Store) bool {
	on, err := strconv.ParseBool(r.setting(ctx, s, browser.KeyEnabled))
	return err == nil && on
}

// signedInCard puts the site on the card of a click or a typing on a
// signed-in site (P10-09): what the call does there, signed in as the
// person, and why it asks whatever the policy. A card that cannot be
// changed keeps the words it was asked with.
func (r *Runner) signedInCard(s *tenant.Store, t row, a approvalRow, c seam.Block, site string) approvalRow {
	summary, why := browser.SignedInSummary(c.Name, inputOf(c.Input), site), browser.SignedInWhy(site)
	if _, err := s.DB().Exec("UPDATE tool_approvals SET summary = ?, why = ? WHERE id = ?", summary, why, a.ID); err != nil {
		r.logf("turns: %s turn %s: naming the signed-in site on the card of %s: %v", t.requestID, t.ID, c.Name, err)
		return a
	}
	a.Summary, a.Why = summary, why
	return a
}

// withoutBrowser leaves the browser's tools out of a call's tools unless the
// person has switched browser use on. With it off a call offers what it
// offered before browser use was built.
func (r *Runner) withoutBrowser(ctx context.Context, s *tenant.Store, m models.Model, defs []seam.Tool) []seam.Tool {
	if r.browserOn(ctx, s) && browserFits(r.setting(ctx, s, KeyBrowserMinWindow), m) {
		return defs
	}
	var out []seam.Tool
	for _, d := range defs {
		if !browser.IsTool(d.Name) {
			out = append(out, d)
		}
	}
	return out
}

// KeyBrowserMinWindow is the smallest context window a model needs to be
// offered the browser's tools (decision 1041).
const KeyBrowserMinWindow = "agents.browser_min_window"

// browserFits says whether a model has room for the browser's tools. Their
// definitions are a few thousand tokens in every call, and with browser use
// on as shipped a model with a small window would have no room left for the
// chat. A setting that does not read, and zero, leave no model out.
func browserFits(least string, m models.Model) bool {
	n, err := strconv.Atoi(strings.TrimSpace(least))
	return err != nil || n <= 0 || m.ContextWindow >= n
}
