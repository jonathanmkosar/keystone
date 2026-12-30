package state

import (
	"context"
	"errors"
	"testing"
	"time"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

var ctx = context.Background()

// said is a Wednesday.
var said = time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)

func newStore(t *testing.T) *tenant.Store {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	p, err := in.Create("Test Person One")
	if err != nil {
		t.Fatal(err)
	}
	s, err := in.Store(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestTheDayIsWorkedOutFromTheWords(t *testing.T) {
	for words, want := range map[string]string{
		"Friday": "2026-12-04", "by Friday": "2026-12-04", "next Friday": "2026-12-11", "Wednesday": "2026-12-09", "this wednesday": "2026-12-02",
		"tomorrow morning": "2026-12-03", "tonight": "2026-12-02", "the day after tomorrow": "2026-12-04", "in 3 days": "2026-12-05", "in two weeks": "2026-12-16", "in a month": "2027-01-02",
		"end of the week": "2026-12-04", "next week": "2026-12-11", "this weekend": "2026-12-06", "by the end of the month": "2026-12-31", "next month": "2027-01-31",
		"December 12": "2026-12-12", "Dec 1st": "2027-12-01", "12 December 2027": "2027-12-12", "the 5th": "2026-12-05", "the 1st": "2027-01-01", "2026-12-20": "2026-12-20", "a week from Friday": "2026-12-11",
	} {
		if got, ok := DayOf(words, said); !ok || got != want {
			t.Errorf("%q said on a Wednesday is %q (%v), want %s", words, got, ok, want)
		}
	}
	for _, words := range []string{"", "soon", "when the boat is back", "February 30", "2026-13-40", "the 45th", "monthly", "may be later"} {
		if got, ok := DayOf(words, said); ok {
			t.Errorf("%q was given the day %s", words, got)
		}
	}
	// On a Saturday the end of the week is the week to come's.
	if got, _ := DayOf("end of the week", time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)); got != "2026-12-11" {
		t.Errorf("the end of the week said on a Saturday is %s", got)
	}
	if got, _ := DayOf("in a month", time.Date(2027, 1, 31, 9, 0, 0, 0, time.UTC)); got != "2027-02-28" {
		t.Errorf("a month from January 31 is %s", got)
	}
}

func TestWhatWasHeardIsReadOneThingAtATime(t *testing.T) {
	got := Heard("```json\n"+`{"facts":["x"],"goals":["Learn to sail",{"text":"Paint the shed","by":"this weekend"},7],
		"promises":[{"owes":"ME","who":"Robin","what":"send the lease","by":"Friday"},{"owes":"nobody","what":"x"},{"owes":"them","who":"Sam","what":"return the ladder","by":"soon","stated":false},"no"]}`+"\n```",
		Where{Source: FromChat, ID: "c1/t1", Said: said, Sensitive: true})
	if len(got) != 4 {
		t.Fatalf("%d were read, want 4: %+v", len(got), got)
	}
	if got[1].Due != "2026-12-06" || got[2].Owes != OwesMe || got[2].Due != "2026-12-04" || !got[2].Stated || !got[2].Sensitive {
		t.Errorf("read as %+v", got)
	}
	if got[3].Due != "" || got[3].DueWords != "soon" || got[3].Stated {
		t.Errorf("a day that cannot be worked out: %+v", got[3])
	}
	for _, answer := range []string{"", "none", `{"facts":[]}`, `{"promises":"none"}`, `{broken`} {
		if got := Heard(answer, Where{Source: FromChat, Said: said}); len(got) != 0 {
			t.Errorf("%q was read as %+v", answer, got)
		}
	}
}

func TestAPromiseIsRaisedOnceAndADroppedOneStaysDropped(t *testing.T) {
	s := newStore(t)
	p := New{Kind: KindPromise, Words: "send the lease to Robin", Who: "Robin", Owes: OwesMe, Due: "2026-12-04", Source: FromChat, SourceID: "c1/t1", Stated: true}
	it, added, err := Add(ctx, s, p, said)
	if err != nil || !added || it.ChatID != "c1" || it.Confirmed {
		t.Fatalf("Add gave %+v, %v, %v", it, added, err)
	}
	again := p
	again.Words, again.Who = "Send Robin the lease", "Robin Test"
	if _, added, _ = Add(ctx, s, again, said); added {
		t.Error("the same promise in other words was kept twice")
	}
	for name, other := range map[string]New{
		"another thing": {Kind: KindPromise, Words: "send the deposit back", Who: "Robin", Owes: OwesMe, Source: FromChat},
		"the other way": {Kind: KindPromise, Words: p.Words, Who: "Robin", Owes: OwesThem, Source: FromChat},
		"another day":   {Kind: KindPromise, Words: p.Words, Who: "Robin", Owes: OwesMe, Due: "2026-12-30", Source: FromChat},
	} {
		if _, added, err := Add(ctx, s, other, said); !added || err != nil {
			t.Errorf("%s was not kept (%v)", name, err)
		}
	}
	dropped := Dropped
	if it, err = Update(ctx, s, it.ID, Change{Status: &dropped}, said); err != nil || it.Closed == nil {
		t.Fatalf("dropping it gave %+v, %v", it, err)
	}
	if _, added, _ = Add(ctx, s, again, said); added {
		t.Error("a dropped promise was raised again")
	}
	again.Source = FromHand
	if _, added, _ = Add(ctx, s, again, said); !added {
		t.Error("the person could not add one they had dropped")
	}
	open, err := List(ctx, s, true, 10)
	if err != nil || len(open) != 4 || open[0].Due == "" || open[len(open)-1].Due != "" {
		t.Errorf("the open ones are %+v (%v)", open, err)
	}
	if closed, _ := List(ctx, s, false, 10); len(closed) != 1 {
		t.Errorf("%d are closed", len(closed))
	}
}

func TestACorrectionConfirmsAndABadOneIsRefused(t *testing.T) {
	s := newStore(t)
	it, _, err := Add(ctx, s, New{Kind: KindPromise, Words: "call the harbour", Owes: OwesMe, Due: "2026-12-04", DueWords: "Friday", Source: FromChat}, said)
	if err != nil {
		t.Fatal(err)
	}
	words, none := "Call the harbour office", ""
	it, err = Update(ctx, s, it.ID, Change{Words: &words, Due: &none}, said)
	if err != nil || it.Words != words || it.Due != "" || it.DueWords != "" || !it.Confirmed {
		t.Errorf("the correction gave %+v, %v", it, err)
	}
	bad, day := "", "Friday"
	for _, c := range []Change{{Words: &bad}, {Due: &day}, {Status: &day}, {Owes: &day}} {
		if _, err := Update(ctx, s, it.ID, c, said); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v gave %v", c, err)
		}
	}
	if _, err := Update(ctx, s, "no-such", Change{}, said); !errors.Is(err, ErrNotFound) {
		t.Errorf("a row that is not there gave %v", err)
	}
	if _, _, err := Add(ctx, s, New{Kind: "wish", Words: "x", Source: FromHand}, said); !errors.Is(err, ErrInvalid) {
		t.Errorf("a wish gave %v", err)
	}
}
