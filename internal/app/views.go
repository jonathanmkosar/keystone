package app

import (
	"context"

	"keystone/internal/api"
	"keystone/internal/tenant"
	"keystone/internal/views"
)

// Views (P15-04). internal/views says what a view is and who has which;
// this is where the rest of the server is told, so the door, the turn and
// the scheduler read no setting and know no view:
//
//   - every route is marked with the view it is the own route of, and the
//     door is given the function that says whether a view is off for a
//     person (Handler);
//   - the turn is given the function that says whether a tool is withheld
//     from a person, and the memory pass the one that says it does not run
//     (turnOptions);
//   - the scheduler is given the function that holds a person's schedules
//     (newSchedules).

// markViews marks each route with its view, in place.
func markViews(all []api.Route) []api.Route {
	for i := range all {
		if !all[i].Door && !all[i].Admin {
			all[i].View = views.OfRoute(all[i].Method, all[i].Path)
		}
	}
	return all
}

// viewOff is the door's question (api.Options.ViewOff).
func (c Config) viewOff() func(ctx context.Context, s *tenant.Store, view string) (bool, error) {
	return views.NewGate(c.Install).Off
}

// toolKind says which kind of tool a turn's tool is, as the views know
// kinds.
func toolKind(lookup, connector bool) string {
	switch {
	case lookup:
		return views.KindLookup
	case connector:
		return views.KindConnector
	}
	return ""
}

// withheld is the turn's question (turn.Options.Withheld).
func (c Config) withheld() func(ctx context.Context, s *tenant.Store) func(name string, lookup, connector bool) string {
	g := views.NewGate(c.Install)
	return func(ctx context.Context, s *tenant.Store) func(name string, lookup, connector bool) string {
		ask := g.Withholder(ctx, s)
		return func(name string, lookup, connector bool) string { return ask(name, toolKind(lookup, connector)) }
	}
}

// skipMemoryWithoutTheView is the memory pass's question, asked after the
// one it already had (turn.Options.SkipMemory).
func (c Config) skipMemoryWithoutTheView(next func(ctx context.Context, s *tenant.Store, chatID string) bool) func(ctx context.Context, s *tenant.Store, chatID string) bool {
	g := views.NewGate(c.Install)
	return func(ctx context.Context, s *tenant.Store, chatID string) bool {
		if next != nil && next(ctx, s, chatID) {
			return true
		}
		return g.SkipMemory(ctx, s)
	}
}

// holdSchedules is the scheduler's question (schedules.Options.Hold).
func (c Config) holdSchedules() func(ctx context.Context, s *tenant.Store) (bool, error) {
	return views.NewGate(c.Install).HoldSchedules
}
