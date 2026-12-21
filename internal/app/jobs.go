package app

import (
	"keystone/internal/api"
	"keystone/internal/jobs"
	"keystone/internal/schedules"
)

// newJobs makes the runner of background tasks (P8-01). Its tasks' rounds
// are turns, so it is bound to the turn runner once that is made, its
// goroutines run under the turn runner, and closing the turn runner stops
// them and waits for them.
func (c Config) newJobs(log *api.Log) *jobs.Runner {
	// A scheduled run made by create_schedule carries the marks of the chat
	// it was made in, as a task carries those of its chat (decision 1084).
	return jobs.NewRunner(jobs.Options{Install: c.Install, Log: log, Config: c.Jobs, Turns: c.Turns, Notify: c.notifier.Func(), CarryFrom: schedules.MadeIn})
}
