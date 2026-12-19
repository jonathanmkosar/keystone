package turn

import (
	"context"
	"strings"

	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools/browser"
)

// Acting for the person (P10-22). The owner asked his agent to sign in to
// a site, and it answered that it had no browser, that he should not give
// it a password, and that he should do it himself. It had a browser that
// was switched off, and a sign-in card that types a password it never
// sees. Nothing in a call said so. These three paragraphs do, each a
// setting the person can reword: how the agent works for them, what to say
// while the browser is off, and how a sign-in goes while it is on.
// docs/architecture/browser-use.md, "What the agent is told", describes it;
// decision 1040 has the choices.
const (
	KeyActForMe         = "agents.act_for_me_text"
	KeyBrowserOffText   = "agents.browser_off_text"
	KeyBrowserSignsText = "agents.browser_sign_in_text"
)

// withActing adds the paragraphs to the standing instructions of a call
// that offers tools. The browser's paragraph is the one for its state: the
// sign-in one when the call offers browser_sign_in, and the switched-off
// one when this install has a browser and the person has it off. An install
// with no browser adds neither. A setting that does not read, and an empty
// one, add nothing.
func (r *Runner) withActing(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool) string {
	if len(offered) == 0 {
		return system
	}
	add := func(key string) {
		if words, err := tenantsettings.Get(ctx, s, r.reg, key); err == nil {
			system = withRule(system, strings.TrimSpace(words))
		}
	}
	add(KeyActForMe)
	switch {
	case OffersSignIn(offered):
		add(KeyBrowserSignsText)
	case r.hasBrowser() && !r.browserOn(ctx, s):
		add(KeyBrowserOffText)
	}
	return system
}

// hasBrowser says whether this install registered the browser's tools.
func (r *Runner) hasBrowser() bool {
	if r.o.Tools == nil {
		return false
	}
	_, ok := r.o.Tools.Get(browser.SignInName)
	return ok
}

// OffersSignIn says a call's tools hold browser_sign_in, so the call is told
// how a sign-in goes. The load test's fast path asks it too.
func OffersSignIn(offered []seam.Tool) bool {
	return offersTool(offered, browser.SignInName)
}
