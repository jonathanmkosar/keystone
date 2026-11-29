// Package sharedservice is what keeps a service the whole install shares
// in bounds (P7-10): one server address serves every person, so a free
// service's limits are the install's, not each person's. It generalizes
// the five states and the soft tests of the search providers (P7-06,
// internal/tools/web/state.go) from search to any shared service: an admin
// connector now, and the weather sources next (P7-11).
//
// A service has limits a minute, an hour, a day and a month, counted for the
// whole install, and a reserve held back from each, so no one person can
// spend the last of a window's calls. It is in one of five states:
//
//	ready    in use
//	cooling  rate limited for a short while, until a known time
//	out      its limit is reached, until the window ends, or a soft test
//	failing  Rules.FailAfter failures of its own in a row, until a soft test
//	refused  its token was refused, until the token changes
//
// A soft test is one call let through alone, never two at a time in the
// server, when the test is due; each failed test doubles the wait, up to
// Rules.TestMax. A Ledger keeps the states and the counts in
// data/admin/services.db. The package reads no setting: its caller gives
// the limits and the rules. docs/architecture/shared-services.md is the
// whole of it.
package sharedservice

import (
	"errors"
	"fmt"
	"time"
)

// StateName says whether a service takes calls, and why not.
type StateName string

const (
	StateReady   StateName = "ready"
	StateCooling StateName = "cooling"
	StateOut     StateName = "out"
	StateFailing StateName = "failing"
	StateRefused StateName = "refused"
)

// State is one service's state. The zero State is ready.
type State struct {
	State StateName `json:"state,omitempty"`
	// Since is when it entered this state.
	Since time.Time `json:"since,omitzero"`
	// Until is when cooling ends, or when an out service is expected back.
	// Zero when that is not known.
	Until time.Time `json:"until,omitzero"`
	// Failures counts the service's own failures in a row.
	Failures int `json:"failures,omitempty"`
	// TestDue is when the next soft test of an out or failing service may
	// run, and TestWait the wait that set it, which doubles after each
	// failed test.
	TestDue  time.Time     `json:"test_due,omitzero"`
	TestWait time.Duration `json:"test_wait,omitempty"`
	// KeyPrint is a fingerprint of the token that was refused, so a changed
	// token is seen. It is not the token.
	KeyPrint string `json:"key_print,omitempty"`
	// Why is a short reason, for the screens.
	Why string `json:"why,omitempty"`
}

// Name is the state's name, with the zero value ready.
func (s State) Name() StateName {
	if s.State == "" {
		return StateReady
	}
	return s.State
}

// Limits are the most calls a service takes in each window, for the whole
// install. Zero is no limit of that length.
type Limits struct {
	PerMinute int `json:"per_minute"`
	PerHour   int `json:"per_hour"`
	PerDay    int `json:"per_day"`
	PerMonth  int `json:"per_month"`
}

// Check says what is wrong with the limits.
func (l Limits) Check() error {
	for _, n := range []int{l.PerMinute, l.PerHour, l.PerDay, l.PerMonth} {
		if n < 0 || n > 1_000_000_000 {
			return errors.New("each limit is a number of calls from 0 (none) to 1000000000")
		}
	}
	return nil
}

// Of is the limit of one window.
func (l Limits) Of(w Window) int {
	switch w {
	case Minute:
		return l.PerMinute
	case Hour:
		return l.PerHour
	case Day:
		return l.PerDay
	case Month:
		return l.PerMonth
	}
	return 0
}

// Rules are how states move: the caller's settings, such as the
// connectors.* settings for an admin connector.
type Rules struct {
	// ReservePercent of each limit is held back: a window is spent when
	// what is used reaches the limit less the reserve.
	ReservePercent int
	// CoolingFor is how long a rate limit cools a service that gave no
	// wait; a wait of CoolingMax or more is a spent limit.
	CoolingFor, CoolingMax time.Duration
	// FailAfter failures in a row of its own make a service failing, and
	// FailCooldown later its first soft test is due.
	FailAfter    int
	FailCooldown time.Duration
	// TestFirst is when the first soft test of an out service with no known
	// return is due, and TestMax the longest wait between tests.
	TestFirst, TestMax time.Duration
}

// Check says what is wrong with the rules.
func (r Rules) Check() error {
	switch {
	case r.ReservePercent < 0 || r.ReservePercent > 90:
		return errors.New("the reserve must be from 0 to 90 percent")
	case r.FailAfter < 1:
		return errors.New("the failures before a service is failing must be 1 or more")
	case r.CoolingFor <= 0 || r.CoolingMax <= 0 || r.FailCooldown <= 0 || r.TestFirst <= 0 || r.TestMax <= 0:
		return errors.New("the cooling, cooldown and test waits must each be longer than nothing")
	case r.TestMax < r.TestFirst:
		return errors.New("the longest wait between tests cannot be shorter than the first")
	}
	return nil
}

// Cap is the most calls let through in a window whose limit is limit: the
// limit less the reserve, and at least one. Zero is no limit.
func (r Rules) Cap(limit int) int {
	if limit <= 0 {
		return 0
	}
	return max(1, limit-limit*r.ReservePercent/100)
}

// Window is one length of time calls are counted over, in UTC.
type Window string

const (
	Minute Window = "minute"
	Hour   Window = "hour"
	Day    Window = "day"
	Month  Window = "month"
)

// Windows are the four, shortest first.
var Windows = []Window{Minute, Hour, Day, Month}

// Start is when the window of this length that holds t began.
func (w Window) Start(t time.Time) time.Time {
	t = t.UTC()
	switch w {
	case Minute:
		return t.Truncate(time.Minute)
	case Hour:
		return t.Truncate(time.Hour)
	case Day:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// End is when the window that began at start ends.
func (w Window) End(start time.Time) time.Time {
	switch w {
	case Minute:
		return start.Add(time.Minute)
	case Hour:
		return start.Add(time.Hour)
	case Day:
		return start.AddDate(0, 0, 1)
	}
	return start.AddDate(0, 1, 0)
}

// Why is how a call went, as Ticket.Done is told it.
type Why int

const (
	// Answered: the service took the call. A tool that failed on its own
	// terms was still answered.
	Answered Why = iota
	// Neutral: the call was stopped before the service could answer, so it
	// says nothing about the service.
	Neutral
	// RateLimited: a rate limit; Outcome.Wait is the wait it gave.
	RateLimited
	// Spent: the service says its own limit is spent; Outcome.Reset is when
	// it said it starts again.
	Spent
	// Unavailable: unreachable, timed out, or an answer it should not give.
	Unavailable
	// Refused: the token was refused.
	Refused
)

// Outcome is how one call, or one check, went.
type Outcome struct {
	Why   Why
	Wait  time.Duration
	Reset time.Time
}

// become moves s into a state at now.
func become(s State, name StateName, why string, now time.Time) State {
	if s.Name() != name {
		s.Since = now
	}
	s.State, s.Why = name, why
	if name == StateReady {
		s.Until, s.TestDue, s.TestWait, s.Failures, s.KeyPrint, s.Why = time.Time{}, time.Time{}, 0, 0, "", ""
	}
	return s
}

// settle applies what time and a changed token do by themselves: cooling
// ends; an out service whose return is known comes back at it; a refused
// service whose token changed comes back.
func settle(s State, now time.Time, keyPrint string) State {
	switch s.Name() {
	case StateCooling:
		if !now.Before(s.Until) {
			s = become(s, StateReady, "", now)
		}
	case StateOut:
		if !s.Until.IsZero() && !now.Before(s.Until) {
			s = become(s, StateReady, "", now)
		}
	case StateRefused:
		if keyPrint != s.KeyPrint {
			s = become(s, StateReady, "", now)
		}
	}
	return s
}

// out moves s out for a spent limit. A known return needs no test: the
// service comes back at it. With none known, the first test is
// Rules.TestFirst away.
func (r Rules) out(s State, why string, until, now time.Time) State {
	s = become(s, StateOut, why, now)
	s.Until, s.Failures = until, 0
	if until.IsZero() {
		s.TestWait, s.TestDue = r.TestFirst, now.Add(r.TestFirst)
	} else {
		s.TestWait, s.TestDue = 0, until
	}
	return s
}

// after is the state a call or a check leaves. test says it was a soft
// test, keyPrint is the token's fingerprint.
func (r Rules) after(s State, o Outcome, test bool, keyPrint string, now time.Time) State {
	switch o.Why {
	case Neutral:
		return s
	case Answered:
		return become(s, StateReady, "", now)
	case RateLimited:
		wait := o.Wait
		if wait <= 0 {
			wait = r.CoolingFor
		}
		if wait >= r.CoolingMax {
			return r.out(s, "rate limited for longer than the cooling limit", now.Add(wait), now)
		}
		s = become(s, StateCooling, "rate limited", now)
		s.Until = now.Add(wait)
		return s
	case Spent:
		if test && o.Reset.IsZero() && s.Name() == StateOut {
			return r.testFailed(s, now)
		}
		return r.out(s, "the service says its limit is spent", o.Reset, now)
	case Refused:
		s = become(s, StateRefused, "the token was refused", now)
		s.KeyPrint = keyPrint
		return s
	}
	// Unavailable.
	if test && (s.Name() == StateFailing || s.Name() == StateOut) {
		return r.testFailed(s, now)
	}
	s.Failures++
	if s.Failures >= r.FailAfter && s.Name() != StateFailing {
		failures := s.Failures
		s = become(s, StateFailing, "unavailable", now)
		s.Failures = failures
		s.TestWait, s.TestDue = r.FailCooldown, now.Add(r.FailCooldown)
	}
	return s
}

// testFailed is a soft test that did not bring the service back: the wait
// before the next one doubles, up to Rules.TestMax.
func (r Rules) testFailed(s State, now time.Time) State {
	if s.TestWait <= 0 {
		s.TestWait = r.TestFirst
	} else {
		s.TestWait = min(2*s.TestWait, r.TestMax)
	}
	s.TestDue = now.Add(s.TestWait)
	return s
}

// testDue says an out or failing service's next soft test may run.
func testDue(s State, now time.Time) bool {
	n := s.Name()
	return (n == StateOut || n == StateFailing) && !now.Before(s.TestDue)
}

// Closed is a call the service does not take now, and when it is expected
// back. Its words name no token and no address.
type Closed struct {
	Service string
	State   StateName
	Why     string
	// Back is when the service is expected back: the end of a cooling, a
	// window or a known reset, or the next soft test. Zero for a refused
	// token, which comes back only when it is changed.
	Back time.Time
}

func (c *Closed) Error() string {
	switch {
	case c.State == StateRefused:
		return "its token was refused, so it takes no calls until the token is changed"
	case c.Back.IsZero():
		return fmt.Sprintf("it is %s (%s), and when it is back is not known", c.State, c.Why)
	}
	return fmt.Sprintf("it is %s (%s), and is expected back at %s", c.State, c.Why, c.Back.UTC().Format("15:04 UTC on 2 January 2006"))
}

// closed is s as a Closed for the service name.
func closed(name string, s State) *Closed {
	c := &Closed{Service: name, State: s.Name(), Why: s.Why}
	switch s.Name() {
	case StateCooling:
		c.Back = s.Until
	case StateOut:
		c.Back = s.Until
		if c.Back.IsZero() {
			c.Back = s.TestDue
		}
	case StateFailing:
		c.Back = s.TestDue
	}
	return c
}
