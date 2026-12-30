package tenant

import (
	"context"
	"errors"
	"fmt"
)

// One way to walk the people of an install (P22-02, decision 1109). Work
// that Keystone does by itself for every person goes through Each, so the
// things a loop over people must get right are in one place: one person's
// store is open at a time, the switch that pauses every agent is asked, and
// one person's trouble never keeps the work from the next. `verify` counts
// the loops written before it, and refuses a new one.

// Walk says how a loop over people goes about it.
type Walk struct {
	// What names the work in the log: "signals".
	What string
	// Held says whether the person's work waits: unattended.Paused, or
	// NeverHeld for work a pause does not stop. There is no default, so
	// whoever writes a loop answers the question. An error counts as held.
	Held func(context.Context, *Store) (bool, error)
	// Logf is told of each person whose work failed. It may be nil.
	Logf func(format string, args ...any)
}

// NeverHeld is Held for work that goes on while a person has paused their
// agents: it does nothing in their name.
func NeverHeld(context.Context, *Store) (bool, error) { return false, nil }

// Walked counts the people a walk came to.
type Walked struct{ Worked, Held, Failed int }

// Each opens each person's store in turn, gives it to work, and closes it
// before the next. A person whose store does not open, or whose work fails
// or panics, is in the log and the walk goes on. It ends early only when ctx
// does.
func (in *Install) Each(ctx context.Context, w Walk, work func(context.Context, Tenant, *Store) error) (Walked, error) {
	if w.What == "" || w.Held == nil {
		return Walked{}, errors.New("a walk over people says what it is and whether a pause holds it")
	}
	var n Walked
	for _, t := range in.Tenants() {
		if ctx.Err() != nil {
			return n, ctx.Err()
		}
		held, err := in.one(ctx, t, w, work)
		switch {
		case err != nil && ctx.Err() != nil:
			return n, ctx.Err()
		case err != nil:
			n.Failed++
			if w.Logf != nil {
				w.Logf("%s: tenant %s: %v", w.What, t.ID, err)
			}
		case held:
			n.Held++
		default:
			n.Worked++
		}
	}
	return n, nil
}

func (in *Install) one(ctx context.Context, t Tenant, w Walk, work func(context.Context, Tenant, *Store) error) (held bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the work stopped short: %v", p)
		}
	}()
	s, err := in.Store(t.ID)
	if err != nil {
		return false, err
	}
	defer s.Close()
	if held, err = w.Held(ctx, s); err != nil {
		return true, fmt.Errorf("whether their agents are paused does not read, so nothing was done: %w", err)
	} else if held {
		return true, nil
	}
	return false, work(ctx, t, s)
}
