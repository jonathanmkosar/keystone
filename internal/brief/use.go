package brief

import (
	"context"
	"time"

	"keystone/internal/cases"
	"keystone/internal/signals"
	"keystone/internal/tenant"
)

// useDays is how far back the count of what was done with briefs goes: the
// fourteen days of docs/plan/SPEC-version-five.md, step 1.
const useDays = 14

// Use is what the person did with the briefs of the last days.
type Use struct {
	Briefs    int `json:"briefs"`
	Lines     int `json:"lines"`
	Done      int `json:"done"`
	Dismissed int `json:"dismissed"`
	Stopped   int `json:"stopped"`
	// Wanted is how many senders were said to belong in the brief.
	Wanted int `json:"wanted"`
}

// ReadUse counts it.
func ReadUse(ctx context.Context, s *tenant.Store, now time.Time) (u Use, err error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return u, err
	}
	db, err := s.Watch()
	if err != nil {
		return u, err
	}
	from := now.AddDate(0, 0, 1-useDays)
	err = db.QueryRowContext(ctx, `SELECT count(DISTINCT day), count(*), count(*) FILTER (WHERE tap = 'done'), count(*) FILTER (WHERE tap = 'dismissed'), count(*) FILTER (WHERE tap = 'stopped'),
		(SELECT count(*) FROM signal_wanted WHERE added_at >= ?) FROM brief_items WHERE left_out = 0 AND day >= ?`, from.UTC().Format(stamp), from.Format(day)).
		Scan(&u.Briefs, &u.Lines, &u.Done, &u.Dismissed, &u.Stopped, &u.Wanted)
	return u, err
}

// passes holds the marks to the bar of the sorting trial.
func passes(m signals.Marks) bool {
	most := func(part, whole int, share float64) bool { return float64(part) <= share*float64(whole) }
	return m.Marked >= signals.MarksNeeded && most(m.Filed, m.Belongs, cases.PlanBar.BriefMailFiledAtMost) && most(m.Through, m.Noise, cases.PlanBar.NoiseLetThroughAtMost)
}
