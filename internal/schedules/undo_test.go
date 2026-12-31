package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"keystone/internal/tenant"
	"keystone/internal/undo"
)

// Each thing the schedule tools do is taken back, and a task that changed
// since is left as it is.
func TestWhatAnAgentDidToAScheduleIsTakenBack(t *testing.T) {
	g := newRig(t, utc(t, "2026-12-21T03:19:00Z"))
	g.set(g.test.ID, KeyTimeZone, "America/Winnipeg")
	sv := g.serve(harbourScripts(t))
	do := func(name string, args map[string]any) undo.Note {
		t.Helper()
		raw, _ := json.Marshal(args)
		ctx, noted := undo.Listen(context.Background())
		if _, err := runToolIn(t, g, sv.sched, g.test.ID, ctx, name, raw); err != nil {
			t.Fatal(err)
		}
		n, ok := noted()
		if !ok || n.Did == "" || n.Says == "" {
			t.Fatalf("%s with %v says it did %+v", name, args, n)
		}
		return n
	}
	back := func(n undo.Note) (err error) {
		raw, _ := json.Marshal(n.Data)
		g.with(g.test.ID, func(s *tenant.Store) { _, err = sv.sched.Undo()[n.Kind](context.Background(), s, raw) })
		return err
	}
	list := func() []Schedule {
		var l SchedulesReply
		sv.call(g.test.ID, "GET", "schedules", nil, 200, &l)
		return l.Schedules
	}
	make := map[string]any{"name": "Harbour briefing", "prompt": harbourPrompt, "recurrence": map[string]any{"kind": "daily", "time": "08:00"}}

	made := do(CreateToolName, make)
	if err := back(made); err != nil || len(list()) != 0 {
		t.Fatalf("a made task taken back gives %v and leaves %d", err, len(list()))
	}
	var no undo.Refused
	if err := back(made); !errors.As(err, &no) {
		t.Errorf("a task that is gone gives %v", err)
	}

	do(CreateToolName, make)
	id := list()[0].ID
	edited := do(ChangeToolName, map[string]any{"id": id, "action": "edit", "name": "Tides", "recurrence": map[string]any{"kind": "weekdays", "time": "07:00"}})
	paused := do(ChangeToolName, map[string]any{"id": id, "action": "pause"})
	if err := back(edited); err != nil {
		t.Fatal(err)
	}
	if now := list()[0]; now.Name != "Harbour briefing" || now.Recurrence.Kind != KindDaily || now.Recurrence.Time != "08:00" || now.Enabled {
		t.Errorf("the edit taken back leaves %+v", now)
	}
	if err := back(edited); !errors.As(err, &no) || list()[0].Name != "Harbour briefing" {
		t.Errorf("a task that changed since gives %v", err)
	}
	if err := back(paused); err != nil || !list()[0].Enabled {
		t.Errorf("a pause taken back gives %v", err)
	}
	gone := do(ChangeToolName, map[string]any{"id": id, "action": "delete"})
	if err := back(gone); err != nil {
		t.Fatal(err)
	}
	if l := list(); len(l) != 1 || l[0].Name != "Harbour briefing" || l[0].Prompt != harbourPrompt || !l[0].Enabled || l[0].Next == nil {
		t.Errorf("a deleted task taken back is %+v", l)
	}
	if ran := do(ChangeToolName, map[string]any{"id": list()[0].ID, "action": "run"}); ran.Kind != "" {
		t.Errorf("a run says it can be taken back: %+v", ran)
	}
	sv.settle(g.test.ID, list()[0].ID, 1)
}
