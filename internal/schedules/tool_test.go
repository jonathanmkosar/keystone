package schedules

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/chat"
	"keystone/internal/jobs"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/turn"
)

// runTool runs one of the scheduler's tools for a person, as a turn's tool
// call does once it is approved, and returns what the model reads.
func runTool(t *testing.T, g *rig, sc *Scheduler, tenantID, name string, args any) (string, error) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return runToolIn(t, g, sc, tenantID, context.Background(), name, raw)
}

func runToolIn(t *testing.T, g *rig, sc *Scheduler, tenantID string, ctx context.Context, name string, raw json.RawMessage) (string, error) {
	t.Helper()
	var tool tools.Tool
	for _, tl := range sc.Tools() {
		if tl.Name == name {
			tool = tl
		}
	}
	if tool.Run == nil {
		t.Fatalf("the scheduler has no tool %s", name)
	}
	var text string
	var err error
	g.with(tenantID, func(s *tenant.Store) {
		text, err = tool.Run(ctx, tools.Input{Store: s, Args: raw, ChatID: ""})
	})
	return text, err
}

// A model makes a schedule with create_schedule, and it is the schedule
// the screen would have made: listed, due at its first time after now, in
// the person's zone, and said back in words.
func TestAModelMakesASchedule(t *testing.T) {
	g := newRig(t, utc(t, "2026-12-21T03:19:00Z")) // Sunday evening in Winnipeg
	g.set(g.test.ID, KeyTimeZone, "America/Winnipeg")
	winnipeg := zone(t, "America/Winnipeg")
	sv := g.serve(harbourScripts(t))

	text, err := runTool(t, g, sv.sched, g.test.ID, ListToolName, map[string]any{})
	if err != nil || !strings.Contains(text, "no scheduled tasks") {
		t.Fatalf("list_schedules with none says %q, %v", text, err)
	}

	text, err = runTool(t, g, sv.sched, g.test.ID, CreateToolName, map[string]any{
		"name": "Harbour briefing", "prompt": harbourPrompt,
		"recurrence": map[string]any{"kind": "daily", "time": "08:00"},
	})
	if err != nil {
		t.Fatalf("create_schedule failed: %v", err)
	}
	for _, want := range []string{"“Harbour briefing” is made", "every day at 08:00", "America/Winnipeg",
		"tomorrow, Monday 21 December 2026 at 08:00", "in 9 hours 41 minutes", "Scheduled screen"} {
		if !strings.Contains(text, want) {
			t.Errorf("create_schedule says %q, without %q", text, want)
		}
	}

	var list SchedulesReply
	sv.call(g.test.ID, "GET", "schedules", nil, 200, &list)
	if len(list.Schedules) != 1 {
		t.Fatalf("the person has %d schedules after one was made", len(list.Schedules))
	}
	made := list.Schedules[0]
	switch {
	case made.Name != "Harbour briefing" || made.Prompt != harbourPrompt || !made.Enabled:
		t.Errorf("the schedule made is %+v", made)
	case made.Next == nil || !made.Next.Equal(at(t, winnipeg, "2026-12-21 08:00")):
		t.Errorf("the schedule made is next due at %v", made.Next)
	case !strings.Contains(text, "schedule "+made.ID):
		t.Errorf("create_schedule does not name the schedule's id %s: %q", made.ID, text)
	}

	text, err = runTool(t, g, sv.sched, g.test.ID, ListToolName, map[string]any{})
	for _, want := range []string{"1 scheduled tasks", "“Harbour briefing”, schedule " + made.ID, "every day at 08:00", "Next run tomorrow", "Prompt: " + harbourPrompt} {
		if err != nil || !strings.Contains(text, want) {
			t.Errorf("list_schedules says %q (%v), without %q", text, err, want)
		}
	}

	// It runs at its time, as any schedule does: a run is a background
	// task in a chat of its own.
	g.clock.set(utc(t, "2026-12-21T13:00:30Z"))
	sv.sched.Wake()
	got := sv.settle(g.test.ID, made.ID, 1)
	if r := got.Runs[0]; r.Status != jobs.StatusDone || r.ChatID == "" {
		t.Fatalf("the model's schedule ran as %s in chat %q", r.Status, r.ChatID)
	}
}

// Every kind a person can make on the screen, a model can make; and what
// the screen refuses, the tool refuses, in words the model can act on.
func TestCreateScheduleTakesEveryKindAndRefusesWhatTheScreenRefuses(t *testing.T) {
	g := newRig(t, utc(t, "2026-12-21T03:19:00Z"))
	g.set(g.test.ID, KeyTimeZone, "America/Winnipeg")
	sv := g.serve(harbourScripts(t))
	for _, rec := range []map[string]any{
		{"kind": "hourly", "minute": 15},
		{"kind": "weekdays", "time": "07:30"},
		{"kind": "weekly", "time": "08:00", "days": []string{"mon", "thu"}},
		{"kind": "monthly", "time": "09:00", "day": 1},
		{"kind": "once", "time": "09:00", "date": "2026-12-24"},
	} {
		text, err := runTool(t, g, sv.sched, g.test.ID, CreateToolName, map[string]any{"name": "Note " + rec["kind"].(string), "prompt": harbourPrompt, "recurrence": rec})
		if err != nil || !strings.Contains(text, "Its first run is") {
			t.Errorf("create_schedule with %v says %q, %v", rec, text, err)
		}
	}
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"name": "No days", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "weekly", "time": "08:00"}}, "a weekly schedule names one or more days"},
		{map[string]any{"name": "Past", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "once", "time": "08:00", "date": "2026-12-01"}}, "that time has passed"},
		{map[string]any{"name": "No prompt", "recurrence": map[string]any{"kind": "daily", "time": "08:00"}}, "a schedule needs a prompt"},
		{map[string]any{"name": "Odd time", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "daily", "time": "8am"}}, "HH:MM"},
		{map[string]any{"name": "Unknown model", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "daily", "time": "08:00"}, "model": "no-such-model"}, "no model named"},
	} {
		text, err := runTool(t, g, sv.sched, g.test.ID, CreateToolName, c.args)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.HasPrefix(err.Error(), "the schedule was not made: ") {
			t.Errorf("create_schedule with %v answered %q, %v; want an error with %q", c.args, text, err, c.want)
		}
	}
	var list SchedulesReply
	sv.call(g.test.ID, "GET", "schedules", nil, 200, &list)
	if len(list.Schedules) != 5 {
		t.Fatalf("the person has %d schedules, want the 5 that were not refused", len(list.Schedules))
	}
	// A monthly one is read back from the record as it was made, and is due
	// again the month after.
	monthly := list.Schedules[3]
	if monthly.Recurrence.Kind != KindMonthly || monthly.Recurrence.Day != 1 || monthly.Recurrence.Date != "" || len(monthly.Recurrence.Days) != 0 ||
		monthly.Says != "Every month on the 1st at 09:00" || monthly.Next == nil || !monthly.Next.Equal(inZone(t, "America/Winnipeg", "2027-01-01T09:00")) {
		t.Errorf("the monthly schedule reads back as %+v", monthly)
	}
	g.clock.set(inZone(t, "America/Winnipeg", "2027-01-01T09:01"))
	sv.sched.Wake()
	if got := sv.settle(g.test.ID, monthly.ID, 1); got.Schedule.Next == nil || !got.Schedule.Next.Equal(inZone(t, "America/Winnipeg", "2027-02-01T09:00")) {
		t.Errorf("after its run the monthly schedule is next due at %v", got.Schedule.Next)
	}
}

// create_schedule changes something, so the registry runs it only with an
// approval, as every such tool: a call with none makes nothing. A schedule
// one person's model makes is theirs alone.
func TestCreateScheduleNeedsAnApprovalAndStaysWithItsPerson(t *testing.T) {
	g := newRig(t, utc(t, "2026-12-21T03:19:00Z"))
	sv := g.serve(harbourScripts(t))
	reg := tools.New()
	if err := sv.sched.AddTools(reg); err != nil {
		t.Fatal(err)
	}
	create, _ := reg.Get(CreateToolName)
	list, _ := reg.Get(ListToolName)
	if create.ReadOnly || !create.Inside || !list.ReadOnly || !list.Inside {
		t.Fatalf("create_schedule read-only %v, list_schedules read-only %v: one changes something and one only reads, both in Keystone's own words", create.ReadOnly, list.ReadOnly)
	}
	input := json.RawMessage(`{"name":"Harbour briefing","prompt":"` + harbourPrompt + `","recurrence":{"kind":"daily","time":"08:00"}}`)
	if card := tools.Summary(create, input); !strings.Contains(card, "“Harbour briefing”, every day at 08:00") {
		t.Errorf("the approval card says %q", card)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		res := reg.Run(context.Background(), tools.Call{Store: s, RequestID: "req-one", Actor: "person", ID: "call-one", Name: CreateToolName, Input: input})
		if res.Ran || !res.Block.IsError {
			t.Errorf("create_schedule with no approval ran: %+v", res)
		}
	})
	var got SchedulesReply
	sv.call(g.test.ID, "GET", "schedules", nil, 200, &got)
	if len(got.Schedules) != 0 {
		t.Fatalf("a call with no approval made %d schedules", len(got.Schedules))
	}

	if _, err := runTool(t, g, sv.sched, g.ordinary.ID, CreateToolName, map[string]any{"name": "Theirs", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "daily", "time": "08:00"}}); err != nil {
		t.Fatal(err)
	}
	text, _ := runTool(t, g, sv.sched, g.test.ID, ListToolName, map[string]any{})
	if strings.Contains(text, "Theirs") {
		t.Errorf("one person's list_schedules shows another's schedule: %q", text)
	}
	sv.call(g.ordinary.ID, "GET", "schedules", nil, 200, &got)
	if len(got.Schedules) != 1 || got.Schedules[0].Name != "Theirs" {
		t.Errorf("the ordinary person's schedules are %+v", got.Schedules)
	}
}

// The model is told plainly which tool is for what: a schedule for a time
// or a repeat, a background task for work to do now.
func TestTheToolsSayWhichIsForATimeAndWhichForNow(t *testing.T) {
	sc := New(Options{})
	var create tools.Tool
	for _, tl := range sc.Tools() {
		if tl.Name == CreateToolName {
			create = tl
		}
	}
	for _, want := range []string{"at a time or on a repeat", "Do not use start_background_task for that", "list_schedules first"} {
		if !strings.Contains(create.Description, want) {
			t.Errorf("create_schedule's description has no %q", want)
		}
	}
	task := (&jobs.Runner{}).Tool()
	for _, want := range []string{"It runs once, starting now", "make it with create_schedule"} {
		if !strings.Contains(task.Description, want) {
			t.Errorf("start_background_task's description has no %q", want)
		}
	}
	var schema map[string]any
	if err := json.Unmarshal(create.InputSchema, &schema); err != nil {
		t.Fatalf("create_schedule's schema does not read: %v", err)
	}
}

// A schedule a model made keeps the chat it was made in: each run's chat
// knows it, for read_artifact, and carries its marks, as a background task
// carries those of the chat it was started from. A schedule made on the
// screen has none (decision 1084).
func TestARunOfAModelsScheduleKnowsAndCarriesTheChatItWasMadeIn(t *testing.T) {
	g := newRig(t, utc(t, "2026-12-21T03:19:00Z"))
	sv := g.serve(harbourScripts(t))
	ctx := context.Background()
	var made string
	g.with(g.test.ID, func(s *tenant.Store) {
		c, err := chat.Create(s)
		if err != nil {
			t.Fatal(err)
		}
		made = c.ID
		// The chat read a web page before the schedule was made in it.
		if _, err := s.DB().Exec("INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('turn-read', ?, 'done', 'req', 'person', '{}', '2026-12-21T03:00:00.000Z')", made); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB().Exec("INSERT INTO tool_outside(turn_id, chat_id, tool, why, at) VALUES('turn-read', ?, 'web_fetch', 'this chat read outside content, from web_fetch', '2026-12-21T03:00:00.000Z')", made); err != nil {
			t.Fatal(err)
		}
		tool := sv.sched.createTool()
		raw, _ := json.Marshal(map[string]any{"name": "Harbour briefing", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "daily", "time": "08:00"}})
		if _, err := tool.Run(ctx, tools.Input{Store: s, Args: raw, ChatID: made}); err != nil {
			t.Fatal(err)
		}
	})
	onScreen := sv.make(g.test.ID, daily("Screen note", harbourPrompt, "09:00"))
	var list SchedulesReply
	sv.call(g.test.ID, "GET", "schedules", nil, 200, &list)
	var byModel Schedule
	for _, sch := range list.Schedules {
		if sch.Name == "Harbour briefing" {
			byModel = sch
		}
	}
	var runs [2]Run
	for i, id := range []string{byModel.ID, onScreen.ID} {
		sv.call(g.test.ID, "POST", "schedules/"+id+"/run", nil, 201, nil)
		runs[i] = sv.settle(g.test.ID, id, 1).Runs[0]
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		switch {
		case MadeIn(ctx, s, runs[0].ChatID) != made:
			t.Errorf("the run of the model's schedule was made in %q, want %q", MadeIn(ctx, s, runs[0].ChatID), made)
		case MadeIn(ctx, s, runs[1].ChatID) != "":
			t.Errorf("the run of a schedule made on the screen was made in %q", MadeIn(ctx, s, runs[1].ChatID))
		case MadeIn(ctx, s, made) != "":
			t.Error("the chat a schedule was made in is taken for a run's chat")
		case !turn.ChatReadOutside(ctx, s, runs[0].ChatID):
			t.Error("the run of a schedule made in a chat that read outside content does not carry the mark")
		case turn.ChatReadOutside(ctx, s, runs[1].ChatID):
			t.Error("the run of a schedule made on the screen is marked as having read outside content")
		}
	})
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		if got := MadeIn(ctx, s, runs[0].ChatID); got != "" {
			t.Errorf("another person's store says the run's chat was made in %q", got)
		}
	})
}

// A person asks in a chat, and change_schedule does what the Scheduled
// screen does: an edit keeps what it does not name, and a schedule is
// paused, resumed, run and deleted.
func TestAModelChangesASchedule(t *testing.T) {
	g := newRig(t, utc(t, "2026-12-21T03:19:00Z"))
	g.set(g.test.ID, KeyTimeZone, "America/Winnipeg")
	sv := g.serve(harbourScripts(t))
	if _, err := runTool(t, g, sv.sched, g.test.ID, CreateToolName, map[string]any{
		"name": "Harbour briefing", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "daily", "time": "08:00"}}); err != nil {
		t.Fatal(err)
	}
	one := func() Schedule {
		var list SchedulesReply
		sv.call(g.test.ID, "GET", "schedules", nil, 200, &list)
		if len(list.Schedules) != 1 {
			t.Fatalf("the person has %d schedules", len(list.Schedules))
		}
		return list.Schedules[0]
	}
	id := one().ID
	change := func(args map[string]any) string {
		t.Helper()
		args["id"] = id
		text, err := runTool(t, g, sv.sched, g.test.ID, ChangeToolName, args)
		if err != nil {
			t.Fatalf("change_schedule with %v failed: %v", args, err)
		}
		return text
	}
	if text := change(map[string]any{"action": "edit", "recurrence": map[string]any{"kind": "weekdays", "time": "07:00"}}); !strings.Contains(text, "07:00") || !strings.Contains(text, "Its next run is") {
		t.Errorf("an edit says %q", text)
	}
	if now := one(); now.Name != "Harbour briefing" || now.Prompt != harbourPrompt || now.Recurrence.Time != "07:00" || now.Recurrence.Kind != KindWeekdays {
		t.Errorf("after the edit the schedule is %+v", now)
	}
	change(map[string]any{"action": "pause"})
	if one().Enabled {
		t.Error("a paused schedule is on")
	}
	change(map[string]any{"action": "resume"})
	if !one().Enabled {
		t.Error("a resumed schedule is paused")
	}
	if text := change(map[string]any{"action": "run"}); !strings.Contains(text, "has started") {
		t.Errorf("a run says %q", text)
	}
	sv.settle(g.test.ID, id, 1)
	for name, args := range map[string]map[string]any{
		"no such schedule":       {"id": "none", "action": "pause"},
		"no such action":         {"id": id, "action": "polish"},
		"an empty edit":          {"id": id, "action": "edit"},
		"a time that is not one": {"id": id, "action": "edit", "recurrence": map[string]any{"kind": "daily", "time": "noon"}},
	} {
		if text, err := runTool(t, g, sv.sched, g.test.ID, ChangeToolName, args); err == nil {
			t.Errorf("%s was taken: %q", name, text)
		}
	}
	change(map[string]any{"action": "delete"})
	var list SchedulesReply
	sv.call(g.test.ID, "GET", "schedules", nil, 200, &list)
	if len(list.Schedules) != 0 {
		t.Errorf("%d schedules are left after it was deleted", len(list.Schedules))
	}
}
