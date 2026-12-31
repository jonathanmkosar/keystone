package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/undo"
)

// change_schedule (decision 1090): what the Scheduled screen does to a
// schedule, for a person who asks for it in a chat. It changes something,
// so it runs under the normal approval rule, and its card says what will be
// changed.

// What change_schedule may do.
const (
	actionEdit   = "edit"
	actionPause  = "pause"
	actionResume = "resume"
	actionRun    = "run"
	actionDelete = "delete"
)

// Both are kept short: they go with every request, and a small local model
// has little room.
const changeDescription = "Edit, pause, resume, run now or delete a scheduled task, when the person asks. Take its id from list_schedules. " +
	"For edit give only what changes; a new prompt replaces the old one whole."

const changeSchema = `{"type":"object","properties":{"id":{"type":"string"},` +
	`"action":{"type":"string","enum":["edit","pause","resume","run","delete"]},` +
	`"name":{"type":"string"},"prompt":{"type":"string"},` +
	`"recurrence":{"type":"object","description":"Whole, as in create_schedule."},"model":{"type":"string"}},"required":["id","action"]}`

// changeArgs is what a model sends change_schedule.
type changeArgs struct {
	ID         string      `json:"id"`
	Action     string      `json:"action"`
	Name       *string     `json:"name"`
	Prompt     *string     `json:"prompt"`
	Recurrence *Recurrence `json:"recurrence"`
	Model      *string     `json:"model"`
}

func (sc *Scheduler) changeTool() tools.Tool {
	return tools.Tool{
		Name:        ChangeToolName,
		AsksLater:   true,
		Description: changeDescription,
		InputSchema: json.RawMessage(changeSchema),
		Inside:      true, // its result is Keystone's own words
		Describe: func(input json.RawMessage) string {
			var args changeArgs
			json.Unmarshal(input, &args)
			switch args.Action {
			case actionPause:
				return "Pause a scheduled task. It starts no run until it is resumed."
			case actionResume:
				return "Resume a scheduled task."
			case actionRun:
				return "Run a scheduled task now, in a chat of its own. It spends up to its budget."
			case actionDelete:
				return "Delete a scheduled task for good. The chats of its past runs stay."
			}
			var what []string
			if args.Name != nil {
				what = append(what, fmt.Sprintf("name it “%s”", strings.TrimSpace(*args.Name)))
			}
			if args.Recurrence != nil {
				if when := Says(*args.Recurrence); when != "" {
					what = append(what, "run it "+lowerFirst(when))
				}
			}
			if args.Prompt != nil {
				what = append(what, "replace what it is told to do")
			}
			if args.Model != nil {
				what = append(what, "change its model")
			}
			if len(what) == 0 {
				return "Change a scheduled task."
			}
			return "Change a scheduled task: " + strings.Join(what, ", ") + "."
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			var args changeArgs
			if err := json.Unmarshal(in.Args, &args); err != nil || strings.TrimSpace(args.ID) == "" {
				return "", errors.New("the input does not read: give id and action, and for edit what changes")
			}
			return sc.change(ctx, in.Store, in.ChatID, args)
		},
	}
}

// change does what change_schedule was asked, and says what was done.
func (sc *Scheduler) change(ctx context.Context, s *tenant.Store, chatID string, args changeArgs) (string, error) {
	r, err := getSchedule(ctx, s.DB(), strings.TrimSpace(args.ID))
	if err != nil {
		if errors.Is(err, errNoSchedule) {
			return "", errors.New("there is no scheduled task with that id: call list_schedules for the ids")
		}
		return "", toolError("nothing was changed", err)
	}
	switch args.Action {
	case actionPause, actionResume:
		got, err := sc.SetEnabled(ctx, s, r.id, args.Action == actionResume)
		if err != nil {
			return "", toolError("nothing was changed", err)
		}
		if r.enabled != got.Enabled {
			did, says := "Paused “"+got.Name+"”", "Turns the scheduled task on again."
			if got.Enabled {
				did, says = "Turned “"+got.Name+"” on again", "Pauses the scheduled task."
			}
			undo.Can(ctx, did, undoSwitched, says, undoSchedule{ID: r.id, On: r.enabled})
		}
		if args.Action == actionPause {
			return fmt.Sprintf("“%s” is paused. It starts no run until it is resumed.", got.Name), nil
		}
		return fmt.Sprintf("“%s” is on again.%s", got.Name, sc.nextWords(got)), nil
	case actionRun:
		run, err := sc.RunNow(ctx, s, r.id, audit.RequestID(ctx), api.ActorPerson)
		if err != nil {
			if errors.Is(err, errRunOpen) {
				return "", errors.New("it was not started: a run of it is under way, and only one runs at a time")
			}
			return "", toolError("it was not started", err)
		}
		undo.Cannot(ctx, "Started a run of “"+r.name+"”", "A run that has started cannot be taken back. You can stop it in its chat.")
		return fmt.Sprintf("A run of “%s” has started, in a chat of its own (%s). Tell the person; do not wait for it.", r.name, run.ChatID), nil
	case actionDelete:
		was, err := sc.one(ctx, s, r.id)
		if err != nil {
			return "", toolError("it was not deleted", err)
		}
		if err := sc.Delete(ctx, s, r.id); err != nil {
			return "", toolError("it was not deleted", err)
		}
		undo.Can(ctx, "Deleted the scheduled task “"+r.name+"”", undoDeleted, "Makes the scheduled task again, without the record of its past runs.", undoSchedule{Was: bodyOf(was), From: r.fromChat})
		return fmt.Sprintf("“%s” is deleted. The chats of its past runs stay.", r.name), nil
	case actionEdit:
	default:
		return "", errors.New("action is edit, pause, resume, run or delete")
	}
	if args.Name == nil && args.Prompt == nil && args.Recurrence == nil && args.Model == nil {
		return "", errors.New("nothing was changed: give name, prompt, recurrence or model")
	}
	was, err := sc.one(ctx, s, r.id)
	if err != nil {
		return "", toolError("nothing was changed", err)
	}
	body := bodyOf(was)
	body.Enabled = nil
	if args.Name != nil {
		body.Name = *args.Name
	}
	if args.Prompt != nil {
		body.Prompt = *args.Prompt
	}
	if args.Recurrence != nil {
		body.Recurrence = *args.Recurrence
	}
	if args.Model != nil {
		body.Model = *args.Model
	}
	got, err := sc.Update(ctx, s, r.id, body)
	if err != nil {
		return "", toolError("nothing was changed", err)
	}
	if args.Prompt != nil {
		// Its runs carry the marks of the chat its words were written in, as
		// one create_schedule made does (decision 1084).
		if _, err := s.DB().ExecContext(ctx, "UPDATE schedules SET from_chat_id = ? WHERE id = ?", chatID, r.id); err != nil {
			return "", toolError("its new prompt was kept, and where it was written was not", err)
		}
	}
	undo.Can(ctx, "Changed the scheduled task “"+got.Name+"”", undoChanged, "Puts the scheduled task back as it was.", undoSchedule{ID: r.id, Was: bodyOf(was), Now: bodyOf(got), From: r.fromChat})
	return fmt.Sprintf("“%s” is changed: %s.%s", got.Name, lowerFirst(got.Says), sc.nextWords(got)), nil
}

// nextWords is a sentence on a schedule's next run.
func (sc *Scheduler) nextWords(s Schedule) string {
	switch {
	case !s.Enabled:
		return " It is paused."
	case s.Held:
		return " Every schedule is held just now, so it starts no run until the person releases them."
	case s.Next != nil:
		return " Its next run is " + inWords(*s.Next, sc.now()) + "."
	}
	return " It has no run to come."
}
