package turn

import (
	"context"
	"strings"

	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// Acting for the person (P10-22). The owner asked his agent to do a thing
// a tool of its could do, and it answered that he should do it himself.
// Nothing in a call said otherwise. Two paragraphs do, each a setting the
// person can reword: how the agent works for them, and what it does when a
// step fails twice or it cannot tell what they want. Decision 1040 has the
// choices.
const (
	KeyActForMe      = "agents.act_for_me_text"
	KeyAskWhenUnsure = "agents.ask_when_unsure_text"
)

// withActing adds agents.act_for_me_text to the standing instructions of a
// call that offers tools. A setting that does not read, and an empty one,
// add nothing.
func (r *Runner) withActing(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool) string {
	return r.withWords(ctx, s, system, offered, KeyActForMe)
}

// withAsking adds agents.ask_when_unsure_text to the standing instructions
// of a call that offers tools: what the agent does when a step fails twice
// or it cannot tell what the person wants. A call with no tools, a setting
// that does not read and an empty one add nothing.
func (r *Runner) withAsking(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool) string {
	return r.withWords(ctx, s, system, offered, KeyAskWhenUnsure)
}

// withWords adds one setting's paragraph to the standing instructions of a
// call that offers tools.
func (r *Runner) withWords(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool, key string) string {
	if len(offered) == 0 {
		return system
	}
	words, err := tenantsettings.Get(ctx, s, r.reg, key)
	if err != nil {
		return system
	}
	return withRule(system, strings.TrimSpace(words))
}
