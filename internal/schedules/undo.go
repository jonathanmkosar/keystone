package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"keystone/internal/tenant"
	"keystone/internal/undo"
)

// How what an agent did to a scheduled task is taken back (P23-02).
const (
	undoMade     = "schedule_made"
	undoSwitched = "schedule_switched"
	undoChanged  = "schedule_changed"
	undoDeleted  = "schedule_deleted"
)

type undoSchedule struct {
	ID string `json:"id,omitempty"`
	// On is whether it was on.
	On bool `json:"on,omitempty"`
	// Was is the task as it was, and Now as the change left it.
	Was ScheduleBody `json:"was,omitzero"`
	Now ScheduleBody `json:"now,omitzero"`
	// From is the chat its words were written in, which its runs carry the
	// marks of (decision 1084).
	From string `json:"from,omitempty"`
}

// bodyOf is a schedule as it would be made again.
func bodyOf(s Schedule) ScheduleBody {
	on := s.Enabled
	return ScheduleBody{Name: s.Name, Prompt: s.Prompt, Recurrence: s.Recurrence, Model: s.Model, Incognito: s.Incognito, Enabled: &on, BudgetUSD: s.BudgetUSD}
}

// Undo are the ways back of the schedule tools.
func (sc *Scheduler) Undo() undo.Ways {
	way := func(f func(ctx context.Context, s *tenant.Store, u undoSchedule) (string, error)) undo.Way {
		return func(ctx context.Context, s *tenant.Store, data json.RawMessage) (string, error) {
			var u undoSchedule
			if json.Unmarshal(data, &u) != nil {
				return "", errors.New("what was kept of the scheduled task does not read")
			}
			did, err := f(ctx, s, u)
			switch {
			case errors.Is(err, errNoSchedule):
				return "", undo.Refused{Why: "The scheduled task is not there any more."}
			case errors.Is(err, errTooMany):
				return "", undo.Refused{Why: "There are as many scheduled tasks as there may be. Delete one first."}
			}
			return did, err
		}
	}
	return undo.Ways{
		undoMade: way(func(ctx context.Context, s *tenant.Store, u undoSchedule) (string, error) {
			return "The scheduled task is deleted.", sc.Delete(ctx, s, u.ID)
		}),
		undoSwitched: way(func(ctx context.Context, s *tenant.Store, u undoSchedule) (string, error) {
			_, err := sc.SetEnabled(ctx, s, u.ID, u.On)
			if u.On {
				return "The scheduled task is on again.", err
			}
			return "The scheduled task is paused.", err
		}),
		undoChanged: way(func(ctx context.Context, s *tenant.Store, u undoSchedule) (string, error) {
			now, err := sc.one(ctx, s, u.ID)
			if err != nil {
				return "", err
			}
			// Whether it is on is its own switch, and is left as it is.
			as := bodyOf(now)
			as.Enabled, u.Now.Enabled, u.Was.Enabled = nil, nil, nil
			if !reflect.DeepEqual(as, u.Now) {
				return "", undo.Refused{Why: "The scheduled task was changed since, so it was left as it is."}
			}
			if _, err := sc.Update(ctx, s, u.ID, u.Was); err != nil {
				return "", err
			}
			_, err = s.DB().ExecContext(ctx, "UPDATE schedules SET from_chat_id = ? WHERE id = ?", u.From, u.ID)
			return "The scheduled task is as it was.", err
		}),
		undoDeleted: way(func(ctx context.Context, s *tenant.Store, u undoSchedule) (string, error) {
			_, err := sc.createFrom(ctx, s, u.Was, u.From)
			return "The scheduled task is there again.", err
		}),
	}
}
