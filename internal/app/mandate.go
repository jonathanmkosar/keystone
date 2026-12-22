package app

import (
	"context"

	"keystone/internal/jobs"
	"keystone/internal/schedules"
	"keystone/internal/subagents"
	"keystone/internal/tenant"
	"keystone/internal/turn"
)

// askedFor says what a chat that works by itself was asked to do, for the
// review of its steps (turn.Options.AskedFor, decision 1090): a sub-agent's
// chat by the turn that started it, and a background task's or a scheduled
// run's by its task.
func askedFor(ctx context.Context, s *tenant.Store, chatID string) (turn.AskedFor, bool) {
	if in, parent := subagents.StartedBy(ctx, s, chatID); parent != "" {
		return turn.AskedFor{ParentChat: in, ParentTurn: parent}, true
	}
	a, ok := jobs.AskedFor(ctx, s, chatID)
	if !ok {
		return a, false
	}
	// A schedule's prompt that a model wrote, with create_schedule or
	// change_schedule, counts as the person's when they stood behind that
	// call. One whose words are no call's the person wrote on the screen.
	if a.FromChat == "" {
		for _, tool := range []string{schedules.CreateToolName, schedules.ChangeToolName} {
			if found, agreed := turn.Agreed(ctx, s, "", tool, "prompt", a.Task); found && !agreed {
				a.Task = ""
				break
			}
		}
	}
	return a, true
}
