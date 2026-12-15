package sharedservice

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var rules = Rules{ReservePercent: 20, CoolingFor: time.Minute, CoolingMax: 10 * time.Minute, FailAfter: 3,
	FailCooldown: 15 * time.Minute, TestFirst: 30 * time.Minute, TestMax: 2 * time.Hour}

func ledger(t *testing.T) *Ledger {
	t.Helper()
	return Open(filepath.Join(t.TempDir(), "admin"))
}

func admit(t *testing.T, l *Ledger, c Call) *Ticket {
	t.Helper()
	tk, err := l.Admit(context.Background(), c)
	if err != nil {
		t.Fatalf("a call at %s was refused: %v", c.Now.Format(time.RFC3339), err)
	}
	return tk
}

func refused(t *testing.T, l *Ledger, c Call) *Closed {
	t.Helper()
	tk, err := l.Admit(context.Background(), c)
	var cl *Closed
	if !errors.As(err, &cl) {
		if tk != nil {
			tk.Done(context.Background(), Outcome{Why: Neutral}, c.Now)
		}
		t.Fatalf("a call at %s was let through, want it refused (err %v)", c.Now.Format(time.RFC3339), err)
	}
	return cl
}

func TestTheReserveHoldsAndALimitEndsWithItsWindow(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := Call{Service: "connector:notes", Limits: Limits{PerDay: 10}, Rules: rules, Now: now}
	// Ten a day less 20% is eight: two people spend them between them.
	for i := 0; i < 8; i++ {
		c.Person = []string{"aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"}[i%2]
		c.Now = now.Add(time.Duration(i) * time.Minute)
		admit(t, l, c).Done(context.Background(), Outcome{Why: Answered}, c.Now)
	}
	c.Now = now.Add(9 * time.Minute)
	cl := refused(t, l, c)
	if cl.State != StateOut || !cl.Back.Equal(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("the ninth call: %s until %s, want out until midnight", cl.State, cl.Back)
	}
	if want := "expected back at 00:00 UTC on 29 November 2026"; !contains(cl.Error(), want) {
		t.Fatalf("the refusal says %q, want it to say %q", cl.Error(), want)
	}
	st, err := l.Stand(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if st.Day != 8 || st.Month != 8 || st.Caps.PerDay != 8 || st.State.Name() != StateOut {
		t.Fatalf("standing: %+v", st)
	}
	if len(st.Use) != 2 || st.Use[0].Calls != 4 || st.Use[1].Calls != 4 {
		t.Fatalf("use for each person: %+v", st.Use)
	}
	// Not a second before midnight; at midnight, back.
	c.Now = time.Date(2026, 11, 28, 23, 59, 59, 0, time.UTC)
	refused(t, l, c)
	c.Now = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	admit(t, l, c).Done(context.Background(), Outcome{Why: Answered}, c.Now)
	if st, _ := l.Stand(context.Background(), c); st.Day != 1 || st.Month != 9 {
		t.Fatalf("after midnight the day counts %d and the month %d, want 1 and 9", st.Day, st.Month)
	}
}

func TestEachWindowIsCounted(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 30, 0, time.UTC)
	c := Call{Service: "s", Limits: Limits{PerMinute: 2, PerHour: 100, PerMonth: 1000}, Rules: Rules{ReservePercent: 0, CoolingFor: time.Minute, CoolingMax: time.Hour, FailAfter: 1, FailCooldown: time.Minute, TestFirst: time.Minute, TestMax: time.Hour}, Now: now}
	admit(t, l, c).Done(context.Background(), Outcome{}, now)
	admit(t, l, c).Done(context.Background(), Outcome{}, now)
	if cl := refused(t, l, c); !cl.Back.Equal(time.Date(2026, 11, 28, 10, 1, 0, 0, time.UTC)) {
		t.Fatalf("a minute's limit is back at %s", cl.Back)
	}
	c.Now = time.Date(2026, 11, 28, 10, 1, 0, 0, time.UTC)
	admit(t, l, c).Done(context.Background(), Outcome{}, c.Now)
	if st, _ := l.Stand(context.Background(), c); st.Minute != 1 || st.Hour != 3 || st.Month != 3 {
		t.Fatalf("counts %+v", st)
	}
	// A cap is never below one call, whatever the reserve.
	if (Rules{ReservePercent: 90}).Cap(1) != 1 || (Rules{ReservePercent: 20}).Cap(0) != 0 {
		t.Fatal("caps")
	}
}

func TestARateLimitCoolsAndALongOneIsOut(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := Call{Service: "s", Rules: rules, Now: now}
	admit(t, l, c).Done(context.Background(), Outcome{Why: RateLimited, Wait: 2 * time.Minute}, now)
	if cl := refused(t, l, c); cl.State != StateCooling || !cl.Back.Equal(now.Add(2*time.Minute)) {
		t.Fatalf("cooling: %+v", cl)
	}
	c.Now = now.Add(2 * time.Minute)
	admit(t, l, c).Done(context.Background(), Outcome{Why: RateLimited}, c.Now)
	if cl := refused(t, l, c); !cl.Back.Equal(c.Now.Add(rules.CoolingFor)) {
		t.Fatalf("with no wait it cools for CoolingFor: %+v", cl)
	}
	c.Now = c.Now.Add(rules.CoolingFor)
	admit(t, l, c).Done(context.Background(), Outcome{Why: RateLimited, Wait: time.Hour}, c.Now)
	if cl := refused(t, l, c); cl.State != StateOut || !cl.Back.Equal(c.Now.Add(time.Hour)) {
		t.Fatalf("a wait past the cooling limit is out: %+v", cl)
	}
}

func TestFailuresMakeItFailingAndSoftTestsDouble(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := Call{Service: "s", Rules: rules, Now: now}
	for i := 0; i < 2; i++ {
		admit(t, l, c).Done(context.Background(), Outcome{Why: Unavailable}, now)
	}
	// Two failures: still ready. A success starts the count again.
	admit(t, l, c).Done(context.Background(), Outcome{Why: Answered}, now)
	for i := 0; i < 3; i++ {
		admit(t, l, c).Done(context.Background(), Outcome{Why: Unavailable}, now)
	}
	cl := refused(t, l, c)
	if cl.State != StateFailing || !cl.Back.Equal(now.Add(rules.FailCooldown)) {
		t.Fatalf("three failures: %+v", cl)
	}
	// At the cooldown one call is let through alone, as a test; a second
	// at the same moment is refused.
	c.Now = now.Add(rules.FailCooldown)
	test := admit(t, l, c)
	if !test.Test {
		t.Fatal("the call at the cooldown is not a test")
	}
	refused(t, l, c)
	test.Done(context.Background(), Outcome{Why: Unavailable}, c.Now)
	// The waits double, 30m, 1h, 2h, 2h (the cap).
	at := c.Now
	for _, wait := range []time.Duration{30 * time.Minute, time.Hour, 2 * time.Hour, 2 * time.Hour} {
		c.Now = at.Add(wait - time.Second)
		refused(t, l, c)
		c.Now = at.Add(wait)
		tk := admit(t, l, c)
		if !tk.Test {
			t.Fatal("not a test")
		}
		tk.Done(context.Background(), Outcome{Why: Unavailable}, c.Now)
		at = c.Now
	}
	// A test that is answered brings it back.
	c.Now = at.Add(2 * time.Hour)
	admit(t, l, c).Done(context.Background(), Outcome{Why: Answered}, c.Now)
	tk := admit(t, l, c)
	if tk.Test {
		t.Fatal("a ready service's call is a test")
	}
	tk.Done(context.Background(), Outcome{Why: Answered}, c.Now)
}

func TestAStoppedTestLetsTheNextOneThrough(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := Call{Service: "s", Rules: rules, Now: now}
	admit(t, l, c).Done(context.Background(), Outcome{Why: Spent}, now)
	c.Now = now.Add(rules.TestFirst)
	tk := admit(t, l, c)
	if !tk.Test {
		t.Fatal("not a test")
	}
	tk.Done(context.Background(), Outcome{Why: Neutral}, c.Now)
	if !admit(t, l, c).Test {
		t.Fatal("after a stopped test the next call is not a test")
	}
}

func TestARefusedTokenWaitsForANewOne(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := Call{Service: "s", Rules: rules, Now: now, KeyPrint: "one"}
	admit(t, l, c).Done(context.Background(), Outcome{Why: Refused}, now)
	for _, later := range []time.Duration{time.Hour, 24 * time.Hour, 30 * 24 * time.Hour} {
		c.Now = now.Add(later)
		if cl := refused(t, l, c); cl.State != StateRefused || !cl.Back.IsZero() {
			t.Fatalf("refused: %+v", cl)
		}
	}
	// No probe runs by itself for a refused token.
	ran, err := l.Probe(context.Background(), c, false, func(context.Context) Outcome { t.Fatal("probed"); return Outcome{} })
	if err != nil || ran {
		t.Fatalf("a probe of a refused token ran: %v %v", ran, err)
	}
	c.KeyPrint = "two"
	admit(t, l, c).Done(context.Background(), Outcome{Why: Answered}, c.Now)
}

func TestAProbeIsATestThatCostsNoCall(t *testing.T) {
	l := ledger(t)
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	c := Call{Service: "s", Rules: rules, Now: now}
	for i := 0; i < 3; i++ {
		admit(t, l, c).Done(context.Background(), Outcome{Why: Unavailable}, now)
	}
	ran, _ := l.Probe(context.Background(), c, false, func(context.Context) Outcome { return Outcome{Why: Answered} })
	if ran {
		t.Fatal("a probe ran before its test was due")
	}
	c.Now = now.Add(rules.FailCooldown)
	ran, err := l.Probe(context.Background(), c, false, func(context.Context) Outcome { return Outcome{Why: Answered} })
	if !ran || err != nil {
		t.Fatalf("the due probe did not run: %v", err)
	}
	st, _ := l.Stand(context.Background(), c)
	if st.State.Name() != StateReady || st.Day != 3 {
		t.Fatalf("after a good probe: %+v (a probe counts no call)", st)
	}
	// Forced, it runs whatever the state.
	ran, _ = l.Probe(context.Background(), c, true, func(context.Context) Outcome { return Outcome{Why: Answered} })
	if !ran {
		t.Fatal("a forced probe did not run")
	}
}

func TestNothingIsWrittenUntilACallIsCounted(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "admin")
	l := Open(folder)
	if _, err := l.Stand(context.Background(), Call{Service: "s", Rules: rules}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatal("reading made the folder")
	}
	if Open(folder) != l {
		t.Fatal("two ledgers for one folder")
	}
	admit(t, l, Call{Service: "s", Rules: rules})
	if err := l.Forget(context.Background(), "s"); err != nil {
		t.Fatal(err)
	}
	if st, _ := l.Stand(context.Background(), Call{Service: "s", Rules: rules}); st.Day != 0 {
		t.Fatal("forgotten counts remain")
	}
}

func TestRulesAndLimitsAreChecked(t *testing.T) {
	if rules.Check() != nil {
		t.Fatal(rules.Check())
	}
	bad := rules
	bad.ReservePercent = 95
	if bad.Check() == nil {
		t.Fatal("a 95% reserve passed")
	}
	if (Limits{PerDay: -1}).Check() == nil {
		t.Fatal("a negative limit passed")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
