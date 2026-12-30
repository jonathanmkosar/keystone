package app

import (
	"keystone/internal/api"
	"keystone/internal/brief"
)

// newBrief is what writes each person's morning brief (P22-09): their own
// calendar through the connector they signed in, and the notifier.
func (c Config) newBrief(log *api.Log) *brief.Keeper {
	o := c.Connectors
	o.Install = c.Install
	return brief.New(brief.Options{Install: c.Install, Config: c.Brief, Logf: log.Printf, Now: c.Clock,
		Agenda: o.Agenda, Notify: c.notifier.Func(), Off: c.viewOff()})
}
