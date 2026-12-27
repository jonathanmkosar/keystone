package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"keystone/internal/tenant"
	"keystone/internal/tools"
)

// The tools a model makes and reads schedules with (decision 1084). A
// schedule made by a model is the one the Scheduled screen makes: the same
// checks, the same limits, the same record. create_schedule changes
// something, so it runs under the normal approval rule: a card unless the
// person sets it to always. list_schedules only reads.
const (
	CreateToolName = "create_schedule"
	ListToolName   = "list_schedules"
	// ChangeToolName is decision 1090's: a model changes, pauses, resumes,
	// runs or deletes a schedule when the person asks for it.
	ChangeToolName = "change_schedule"
)

// ToolNames are the tools' names.
var ToolNames = []string{CreateToolName, ListToolName, ChangeToolName}

const createDescription = "Make a scheduled task: a prompt Keystone sends by itself at a set time, or again and again, in the person's time zone. " +
	"Each run is a chat of its own, with the same tools, and its result is in that chat. " +
	"Use it for anything the person wants done at a time or on a repeat: every morning at 8, weekdays at 7:30, every Monday, the 1st of each month, every hour, or once on a later date. " +
	"Do not use start_background_task for that: a background task runs once, now. " +
	"Call list_schedules first, so you do not make one that already exists. " +
	"Write the prompt so it stands alone, with everything a run needs, because a run does not see this conversation; it can read this chat's artifacts with read_artifact. " +
	"Times are on a 24-hour clock in the person's time zone; the result says the first run's time in words."

const listDescription = "List the person's scheduled tasks: each one's name, id, when it runs, its next run, whether it is paused, and its prompt. " +
	"Use it before create_schedule, so you do not make one that already exists, and when the person asks what is scheduled."

const createSchema = `{"type":"object","properties":{` +
	`"name":{"type":"string","description":"The schedule's name, a few words on one line. Each run's chat is titled with it and the date."},` +
	`"prompt":{"type":"string","description":"The message each run sends, in full. It must stand alone: a run does not see this conversation."},` +
	`"recurrence":{"type":"object","description":"When it runs, in the person's time zone.","properties":{` +
	`"kind":{"type":"string","enum":["hourly","daily","weekdays","weekly","monthly","once"],"description":"hourly: every hour at minute. daily: every day at time. weekdays: Monday to Friday at time. weekly: on days at time. monthly: on day at time. once: on date at time."},` +
	`"time":{"type":"string","description":"The time of day, HH:MM on a 24-hour clock, such as 08:00. For every kind but hourly."},` +
	`"minute":{"type":"integer","minimum":0,"maximum":59,"description":"For hourly: the minute past each hour."},` +
	`"days":{"type":"array","items":{"type":"string","enum":["mon","tue","wed","thu","fri","sat","sun"]},"description":"For weekly: the days it runs."},` +
	`"day":{"type":"integer","minimum":1,"maximum":31,"description":"For monthly: the day of the month. In a shorter month it runs on the last day."},` +
	`"date":{"type":"string","description":"For once: the day, YYYY-MM-DD."}},"required":["kind"]},` +
	`"model":{"type":"string","description":"Optional: the name of a model in the person's registry for its runs. Leave it out for a new chat's own."}},` +
	`"required":["name","prompt","recurrence"]}`

// createArgs is what a model sends create_schedule.
type createArgs struct {
	Name       string     `json:"name"`
	Prompt     string     `json:"prompt"`
	Recurrence Recurrence `json:"recurrence"`
	Model      string     `json:"model"`
}

// Tools returns create_schedule, list_schedules and change_schedule, served
// by sc.
func (sc *Scheduler) Tools() []tools.Tool {
	return []tools.Tool{sc.createTool(), sc.listTool(), sc.changeTool()}
}

// AddTools adds the tools to a registry.
func (sc *Scheduler) AddTools(reg *tools.Registry) error {
	for _, t := range sc.Tools() {
		if err := reg.Add(t); err != nil {
			return err
		}
	}
	return nil
}

func (sc *Scheduler) createTool() tools.Tool {
	return tools.Tool{
		Name:        CreateToolName,
		Description: createDescription,
		InputSchema: json.RawMessage(createSchema),
		// It changes something: it makes work that runs later without the
		// person. Its result is Keystone's own words.
		Inside: true,
		Describe: func(input json.RawMessage) string {
			var args createArgs
			json.Unmarshal(input, &args)
			name := strings.TrimSpace(args.Name)
			when := Says(args.Recurrence)
			switch {
			case name == "":
				return "Make a scheduled task."
			case when == "":
				return fmt.Sprintf("Make a scheduled task: “%s”.", name)
			}
			return fmt.Sprintf("Make a scheduled task: “%s”, %s, in your time zone. Each run sends its prompt in a chat of its own and spends up to its budget.",
				name, lowerFirst(when))
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			var args createArgs
			if err := json.Unmarshal(in.Args, &args); err != nil {
				return "", errors.New("the input does not read: give name, prompt and recurrence, with model if you like")
			}
			got, err := sc.createFrom(ctx, in.Store, ScheduleBody{Name: args.Name, Prompt: args.Prompt, Recurrence: args.Recurrence, Model: args.Model}, in.ChatID)
			if err != nil {
				return "", toolError("the schedule was not made", err)
			}
			z := sc.zone(ctx, in.Store)
			var next string
			switch {
			case got.Held:
				next = "Every schedule of the person's is held just now, so it starts no run until they release them on the Scheduled screen."
			case got.Next != nil:
				next = "Its first run is " + inWords(*got.Next, sc.now()) + "."
			default:
				next = "It has no run to come."
			}
			return fmt.Sprintf("The scheduled task “%s” is made, as schedule %s: %s, in %s. %s "+
				"Each run sends its prompt in a chat of its own, and the result is in that chat. "+
				"The person can change, pause or delete it on the Scheduled screen, or ask you to. Tell them it is made, and when it first runs.",
				got.Name, got.ID, lowerFirst(got.Says), z.Label, next), nil
		},
	}
}

func (sc *Scheduler) listTool() tools.Tool {
	return tools.Tool{
		Name:        ListToolName,
		Description: listDescription,
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
		ReadOnly:    true,
		Inside:      true, // the person's own schedules
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			reply, err := sc.List(ctx, in.Store)
			if err != nil {
				return "", errors.New("the scheduled tasks could not be read: Keystone could not read its record")
			}
			return listText(reply, sc.now()), nil
		},
	}
}

// listText is list_schedules' answer.
func listText(reply SchedulesReply, now time.Time) string {
	if len(reply.Schedules) == 0 {
		return fmt.Sprintf("The person has no scheduled tasks. Times are in %s. They may have up to %d.", reply.Zone.Label, reply.Max)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The person's %d scheduled tasks, the oldest first. Times are in %s.", len(reply.Schedules), reply.Zone.Label)
	if reply.Paused {
		b.WriteString(" Every schedule is held just now: none starts a run until the person releases them.")
	}
	for _, s := range reply.Schedules {
		fmt.Fprintf(&b, "\n\n- “%s”, schedule %s: %s.", s.Name, s.ID, lowerFirst(s.Says))
		switch {
		case !s.Enabled:
			b.WriteString(" Paused.")
		case s.Next != nil:
			fmt.Fprintf(&b, " Next run %s.", inWords(*s.Next, now))
		default:
			b.WriteString(" No run to come.")
		}
		if s.Model != "" {
			fmt.Fprintf(&b, " Model: %s.", s.Model)
		}
		if s.LastRun != nil {
			fmt.Fprintf(&b, " Last run: %s.", s.LastRun.Status)
		}
		fmt.Fprintf(&b, "\n  Prompt: %s", clipRunes(strings.Join(strings.Fields(s.Prompt), " "), 300))
	}
	return b.String()
}

// inWords says a time for a person: the day and the time, and how far off.
func inWords(at, now time.Time) string {
	day := at.Format("Monday 2 January 2006")
	switch y, m, d := at.Date(); {
	case sameDay(at, now):
		day = "today, " + day
	case sameDay(time.Date(y, m, d-1, 12, 0, 0, 0, at.Location()), now.In(at.Location())):
		day = "tomorrow, " + day
	}
	return fmt.Sprintf("%s at %s (in %s)", day, at.Format("15:04"), aboutHowLong(at.Sub(now)))
}

func sameDay(a, b time.Time) bool {
	b = b.In(a.Location())
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// aboutHowLong says a wait in a few words.
func aboutHowLong(d time.Duration) string {
	if d < time.Minute {
		return "less than a minute"
	}
	plural := func(n int, one string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %ss", n, one)
	}
	hours := int(d / time.Hour)
	minutes := int((d % time.Hour) / time.Minute)
	switch {
	case d < time.Hour:
		return plural(minutes, "minute")
	case d < 48*time.Hour:
		if minutes == 0 {
			return plural(hours, "hour")
		}
		return plural(hours, "hour") + " " + plural(minutes, "minute")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

// toolError is an error of the schedule functions as a model reads it.
func toolError(what string, err error) error {
	switch {
	case errors.Is(err, errInvalid):
		return fmt.Errorf("%s: %s", what, strings.TrimPrefix(err.Error(), errInvalid.Error()+": "))
	case errors.Is(err, errTooMany):
		return fmt.Errorf("%s: %s. Ask the person which one to delete on the Scheduled screen", what, strings.TrimPrefix(err.Error(), errTooMany.Error()+": "))
	}
	return fmt.Errorf("%s: Keystone could not keep it", what)
}

// lowerFirst is Says' words inside a sentence: "Every day at 08:00"
// becomes "every day at 08:00", and a day's name keeps its capital.
func lowerFirst(s string) string {
	for _, w := range []string{"Every ", "Weekdays ", "Once"} {
		if strings.HasPrefix(s, w) {
			return strings.ToLower(s[:1]) + s[1:]
		}
	}
	return s
}

func clipRunes(s string, most int) string {
	r := []rune(s)
	if len(r) <= most {
		return s
	}
	return strings.TrimSpace(string(r[:most-1])) + "…"
}

// MadeIn returns, for a scheduled run's chat, the chat its schedule was
// made in by create_schedule, or "" when the chat is no run's, or its
// schedule was made on the screen (decision 1084). It reads the store it is
// given, one person's, and nothing else. A row that cannot be read gives
// "".
func MadeIn(ctx context.Context, s *tenant.Store, chatID string) string {
	if chatID == "" {
		return ""
	}
	var from string
	err := s.DB().QueryRowContext(ctx, `SELECT sc.from_chat_id FROM schedule_runs r JOIN schedules sc ON sc.id = r.schedule_id
		WHERE r.chat_id = ? AND sc.from_chat_id <> '' AND sc.from_chat_id <> r.chat_id ORDER BY r.seq DESC LIMIT 1`, chatID).Scan(&from)
	if err != nil {
		return ""
	}
	return from
}
