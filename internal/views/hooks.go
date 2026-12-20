package views

import (
	"context"
	"fmt"

	"keystone/internal/tenant"
)

// Gate answers, for one person at a time, what the rest of the server asks
// of their views: the door, whether a route's view is off; the turn,
// whether a tool is withheld; the scheduler, whether their schedules are
// held; the memory pass, whether it runs. internal/app makes one over the
// install and hands each its function, so none of them reads a setting or
// knows a view.
//
// Every answer is read fresh: an admin's change holds from the person's
// next call, their next model call and the scheduler's next look.
type Gate struct {
	in *tenant.Install
}

// NewGate returns the gate over an install.
func NewGate(in *tenant.Install) *Gate { return &Gate{in: in} }

// Off reports whether a view is off for the person whose store s is. A
// view that is always on, and an id that names no view, is never off. An
// error means the answer could not be read; the door then refuses.
func (g *Gate) Off(ctx context.Context, s *tenant.Store, view string) (bool, error) {
	v, ok := Get(view)
	if !ok || v.Always {
		return false, nil
	}
	p, err := For(ctx, g.in, s)
	if err != nil {
		return true, err
	}
	return !p.Has(view), nil
}

// WithheldText is what a model reads when it names a tool of a view the
// person does not have.
func WithheldText(name string) string {
	return fmt.Sprintf("The tool %s was not run. It is not part of what this person has in Keystone, so it is not available. Do not try it again; say so if the person asked for it.", name)
}

// Withholder reads the person's views once and returns the function that
// says, for a tool, what a model reads in place of its result when the tool
// is withheld from the person: the tool is a view's own, and the person
// does not have the view. Empty means the tool is theirs to use. kind is
// KindLookup or KindConnector for a tool of one of those kinds. Views that
// cannot be read withhold every tool that is a view's own.
func (g *Gate) Withholder(ctx context.Context, s *tenant.Store) func(name, kind string) string {
	p, err := For(ctx, g.in, s)
	if err == nil && len(p.Lacks()) == 0 {
		return func(string, string) string { return "" }
	}
	return func(name, kind string) string {
		view := OfTool(name, kind)
		if view == "" || always(view) || (err == nil && p.Has(view)) {
			return ""
		}
		return WithheldText(name)
	}
}

// Withheld is Withholder for one tool.
func (g *Gate) Withheld(ctx context.Context, s *tenant.Store, name, kind string) string {
	return g.Withholder(ctx, s)(name, kind)
}

// Scheduled is the view whose absence holds a person's schedules, and
// Memory the one whose absence stops the memory pass.
const (
	Scheduled = "scheduled"
	Memory    = "memory"
)

// HoldSchedules reports whether the person's schedules are held because
// they do not have the scheduled view. The schedules are kept, none starts
// a run, and the due times that pass are not made up when the view
// returns. A view that cannot be read holds them, and the error is
// returned.
func (g *Gate) HoldSchedules(ctx context.Context, s *tenant.Store) (bool, error) {
	return g.Off(ctx, s, Scheduled)
}

// SkipMemory reports whether the person's turns run no memory pass because
// they do not have the memory view: nothing new is remembered that they
// could not see, correct or forget. A view that cannot be read skips it.
func (g *Gate) SkipMemory(ctx context.Context, s *tenant.Store) bool {
	off, err := g.Off(ctx, s, Memory)
	return off || err != nil
}
