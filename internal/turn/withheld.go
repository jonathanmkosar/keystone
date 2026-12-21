package turn

import (
	"context"

	"keystone/internal/seam"
	"keystone/internal/tenant"
)

// Withheld tools (P15-04). A view that is off for a person is off: the
// tools that are the view's own are not offered to a model in that
// person's turns, and a call that names one anyway is refused by the
// registry (tools.Call.Withheld) with words the model can read. What a
// view is, and who has which, is internal/views'; the server gives the
// runner its answer as Options.Withheld, so this package knows no view.
//
// It holds for every turn of the person's, whoever started it: their own,
// a background task's, a sub-agent's, a scheduled run's.

// withholder returns, for one model call or one step of a turn, the
// function that says what a model reads in place of a tool's result when
// the tool is withheld from the person, or "" when it is theirs to use.
// The person's views are read once for it.
func (r *Runner) withholder(ctx context.Context, s *tenant.Store, t row) func(name string) string {
	if r.o.Withheld == nil {
		return func(string) string { return "" }
	}
	ask := r.o.Withheld(ctx, s)
	if ask == nil {
		return func(string) string { return "" }
	}
	return func(name string) string {
		// As toolFor finds a tool: a knowledge lookup, then the server's
		// own, then a connector's.
		_, lookup := t.lookup(name)
		connector := false
		if !lookup && !r.serverHas(name) {
			_, connector = t.connectorTool(name)
		}
		return ask(name, lookup, connector)
	}
}

// withoutWithheld is what a model call offers, without the tools withheld
// from the person.
func (r *Runner) withoutWithheld(ctx context.Context, s *tenant.Store, t row, offered []seam.Tool) []seam.Tool {
	if r.o.Withheld == nil || len(offered) == 0 {
		return offered
	}
	withheld := r.withholder(ctx, s, t)
	var out []seam.Tool
	for _, d := range offered {
		if withheld(d.Name) == "" {
			out = append(out, d)
		}
	}
	return out
}
