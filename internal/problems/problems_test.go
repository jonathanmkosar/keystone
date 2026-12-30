package problems

import (
	"context"
	"testing"
	"time"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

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

func TestAProblemIsCountedEndsAndBeginsAgain(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	at := time.Date(2026, 12, 2, 7, 0, 0, 0, time.UTC)
	if ended, err := End(ctx, s, "x", at); ended || err != nil {
		t.Fatalf("ending what is not there gave %v, %v", ended, err)
	}
	if has, _ := s.HasWatch(); has {
		t.Error("asking for problems made the second file")
	}
	for i := range 3 {
		if err := Raise(ctx, s, "brief.calendar", "The calendar\ndid not answer.", "/settings", at.AddDate(0, 0, i)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := List(ctx, s)
	if err != nil || len(got) != 1 || got[0].Times != 3 || !got[0].First.Equal(at) || !got[0].Last.Equal(at.AddDate(0, 0, 2)) || got[0].What != "The calendar did not answer." {
		t.Fatalf("the list is %+v (%v)", got, err)
	}
	if ended, _ := End(ctx, s, "brief.calendar", at); !ended {
		t.Error("it did not end")
	}
	if got, _ := List(ctx, s); len(got) != 0 {
		t.Errorf("an ended problem is still listed: %+v", got)
	}
	Raise(ctx, s, "brief.calendar", "Again.", "", at.AddDate(0, 0, 9))
	if got, _ := List(ctx, s); len(got) != 1 || got[0].Times != 1 || !got[0].First.Equal(at.AddDate(0, 0, 9)) {
		t.Errorf("begun again it is %+v", got)
	}
	if Raise(ctx, s, "", "x", "", at) == nil || Raise(ctx, s, "x", " ", "", at) == nil {
		t.Error("a problem with no key or no words was kept")
	}
}
