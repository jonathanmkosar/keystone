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

const changeDescription = "Change one of the person's scheduled tasks: edit it, pause it, resume it, run it now, or delete it. " +
	"Use it when the person asks for that. Call list_schedules first for its id. " +
	"For edit, give only what changes: name, prompt, recurrence or model; the rest stays. " +
	"A new prompt replaces the old one whole, so write it in full, standing alone. " +
	"run starts a run now, in a chat of its own, and changes no time. delete is for good; the chats of its past runs stay."

const changeSchema = `{"type":"object","properties":{` +
	`"id":{"type":"string","description":"The schedule's id, from list_schedules."},` +
	`"action":{"type":"string","enum":["edit","pause","resume","run","delete"]},` +
	`"name":{"type":"string","description":"For edit: its new name."},` +
	`"prompt":{"type":"string","description":"For edit: the whole new message each run sends."},` +
	`"recurrence":{"type":"object","description":"For edit: when it runs from now on, in the person's time zone, whole, as in create_schedule.","properties":{` +
	`"kind":{"type":"string","enum":["hourly","daily","weekdays","weekly","once"]},` +
	`"time":{"type":"string","description":"HH:MM on a 24-hour clock."},"minute":{"type":"integer","minimum":0,"maximum":59},` +
	`"days":{"type":"array","items":{"type":"string","enum":["mon","tue","wed","thu","fri","sat","sun"]}},` +
	`"date":{"type":"string","description":"YYYY-MM-DD."}},"required":["kind"]},` +
	`"model":{"type":"string","description":"For edit: the name of a model in the person's registry."}},` +
	`"required":["id","action"]}`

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
		return fmt.Sprintf("A run of “%s” has started, in a chat of its own (%s). Tell the person; do not wait for it.", r.name, run.ChatID), nil
	case actionDelete:
		if err := sc.Delete(ctx, s, r.id); err != nil {
			return "", toolError("it was not deleted", err)
		}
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
	body := ScheduleBody{Name: was.Name, Prompt: was.Prompt, Recurrence: was.Recurrence, Model: was.Model, Incognito: was.Incognito, BudgetUSD: was.BudgetUSD}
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
