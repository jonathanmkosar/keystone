package app

import (
	"context"

	"keystone/internal/api"
	"keystone/internal/brief"
	"keystone/internal/signals"
	"keystone/internal/tenant"
)

// newSignals is what notes what is new in each person's mail and calendar
// (P22-10): their own Gmail and Calendar through the connectors they signed
// in. A person who does not have the brief is not asked for.
func (c Config) newSignals(log *api.Log) *signals.Keeper {
	o := c.Connectors
	o.Install = c.Install
	off := c.viewOff()
	return signals.NewKeeper(signals.Options{Install: c.Install, Config: c.Signals, Logf: log.Printf, Now: c.Clock, Google: o.GoogleReader,
		Off: func(ctx context.Context, s *tenant.Store) (bool, error) { return off(ctx, s, brief.View) }})
}
