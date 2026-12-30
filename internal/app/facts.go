package app

import (
	"context"

	"keystone/internal/api"
	"keystone/internal/knowledge/facts"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/tenant"
)

// newFacts is what compares each person's new facts with the ones known
// before them (P22-06), by a model that is local or trusted.
func (c Config) newFacts(log *api.Log) *facts.Keeper {
	return &facts.Keeper{Install: c.Install, Config: c.Facts, Logf: log.Printf, Busy: c.runner.Busy,
		Ask: func(ctx context.Context, s *tenant.Store, req seam.Request) (seam.Response, error) {
			resp, _, err := c.runner.Aside(ctx, s, "facts", routing.KindMemory, req)
			return resp, err
		}}
}
