package app

import (
	"context"

	"github.com/jonathanmkosar/keystone/internal/suggestions"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// suggestionSources is what the new chat screen's suggestions (P10-21) read
// beside a person's store: their schedules as the Scheduled screen lists
// them, and whether a research task could start now, which is while the
// switch that pauses every agent is off and they have room for one more.
func (c Config) suggestionSources() suggestions.Sources {
	return suggestions.Sources{
		Schedules: c.schedules.List,
		Research: func(ctx context.Context, s *tenant.Store) (bool, error) {
			t, err := c.research.Terms(ctx, s)
			if err != nil {
				return false, err
			}
			return !t.Paused && t.Open < t.OpenMax, nil
		},
	}
}
