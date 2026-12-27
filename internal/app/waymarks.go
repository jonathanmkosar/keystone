package app

import (
	"context"
	"errors"

	"keystone/internal/api"
	"keystone/internal/knowledge/waymarks/keeper"
	"keystone/internal/tenant"
)

// keepWaymarks runs a Waymarks for each person who has none, when the
// install's knowledge.waymarks_for_everyone is on (P12-06). They stop with
// the turn runner.
func (c Config) keepWaymarks(log *api.Log) {
	if !c.Waymarks.On {
		return
	}
	k := keeper.New(keeper.Options{Install: c.Install, Config: c.Waymarks, Logf: log.Printf,
		Connect: func(ctx context.Context, s *tenant.Store, address, token string) error {
			out, err := c.wiki.Connect(ctx, s, "waymarks", address, token, false)
			if err == nil && !out.Store.Answers {
				err = errors.New(out.Store.Problem)
			}
			return err
		}})
	c.runner.Go(k.Run)
}
