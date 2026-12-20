package schedules

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"keystone/internal/jobs"
	"keystone/internal/tenant"
)

// Options.Hold holds a person's schedules for a reason that is neither of
// their switches (P15-04: they do not have the scheduled view). While it
// answers true the schedules are kept and none starts a run; the due times
// that pass are not made up when it answers false again; and from then on
// a schedule runs when it is next due. A Hold that cannot answer holds.
func TestHoldKeepsEveryScheduleAndNothingIsMadeUp(t *testing.T) {
	g := newRig(t, utc(t, "2026-11-24T09:00:00Z"))
	g.set(g.test.ID, KeyTimeZone, "Europe/Lisbon")
	lisbon := zone(t, "Europe/Lisbon")
	sv := g.serve(harbourScripts(t))
	made := sv.make(g.test.ID, daily("Harbour note", harbourPrompt, "07:00"))

	var held, broken atomic.Bool
	var asked atomic.Int32
	hold := func(_ context.Context, s *tenant.Store) (bool, error) {
		asked.Add(1)
		if broken.Load() {
			return false, errors.New("an invented failure")
		}
		return held.Load() && s.TenantID() == g.test.ID, nil
	}
	// The scheduler reads its options while it looks for due schedules,
	// under this lock.
	sv.sched.firing.Lock()
	sv.sched.o.Hold = hold
	sv.sched.firing.Unlock()

	// Two mornings pass, held.
	held.Store(true)
	g.clock.set(utc(t, "2026-11-26T10:10:00Z"))
	sv.ticks(3)
	got := sv.read(g.test.ID, made.ID)
	if len(got.Runs) != 0 || got.Schedule.ID != made.ID || !got.Schedule.Enabled {
		t.Fatalf("a held schedule ran %d times, or was not kept: %+v", len(got.Runs), got.Schedule)
	}
	if asked.Load() == 0 {
		t.Fatal("the scheduler never asked")
	}

	// A morning passes while the answer cannot be read: held too.
	held.Store(false)
	broken.Store(true)
	g.clock.set(utc(t, "2026-11-27T10:10:00Z"))
	sv.ticks(3)
	if runs := sv.read(g.test.ID, made.ID).Runs; len(runs) != 0 {
		t.Fatalf("a schedule ran %d times while the hold could not be read", len(runs))
	}

	// No longer held: nothing that passed is made up, and the next due
	// time is the next morning.
	broken.Store(false)
	sv.ticks(3)
	got = sv.read(g.test.ID, made.ID)
	if len(got.Runs) != 0 {
		t.Fatalf("a time that passed while held was made up: %d runs", len(got.Runs))
	}
	if got.Schedule.Next == nil || !got.Schedule.Next.Equal(at(t, lisbon, "2026-11-28 07:00")) {
		t.Fatalf("after the hold the schedule is next due at %v", got.Schedule.Next)
	}

	// And then it runs when it is due.
	g.clock.set(utc(t, "2026-11-28T07:01:00Z"))
	after := sv.settle(g.test.ID, made.ID, 1)
	if run := after.Runs[0]; run.Trigger != CauseSchedule || run.Status != jobs.StatusDone || !run.Due.Equal(at(t, lisbon, "2026-11-28 07:00")) {
		t.Errorf("the run after the hold is %+v", run)
	}
}
