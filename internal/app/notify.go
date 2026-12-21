package app

import (
	"keystone/internal/api"
	"keystone/internal/notify"
)

// newNotifier is what notices on the phone are sent with (P22-04): the
// install's settings, and Apple's push service reached over the network,
// or the stand-in a check gives in NotifyReach.
func (c Config) newNotifier(log *api.Log) *notify.Notifier {
	return notify.New(notify.Options{Install: c.Install, Log: log, Config: c.Notify, Now: c.Clock, Reach: c.NotifyReach})
}
