package brief

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"keystone/internal/state"
	"keystone/internal/tenant"
)

// Brief is one day's brief.
type Brief struct {
	// Day is YYYY-MM-DD on the person's own calendar.
	Day     string    `json:"day"`
	Written time.Time `json:"written"`
	// Items are its lines, in the order the page has them.
	Items []Item `json:"items"`
}

// Item is one line of a brief.
type Item struct {
	// Kind is today or tomorrow for an event, overdue or due for a goal or
	// promise, ask for one that waits for the person's word, or problem.
	Kind string `json:"kind"`
	// Ref is the event, the row of the list or the problem it is about. With
	// Kind it names the line.
	Ref string `json:"ref"`
	// At is an event's time of day, HH:MM, empty for all day, or the day
	// something is due, YYYY-MM-DD.
	At     string `json:"at,omitempty"`
	Line   string `json:"line"`
	Detail string `json:"detail,omitempty"`
	// Tap is what the person pressed: done, dismissed or stopped. A line
	// whose goal or promise was closed on its own page is done too.
	Tap string `json:"tap,omitempty"`
	// ChatID is the chat a goal or promise was heard in.
	ChatID string `json:"chat_id,omitempty"`
}

// Stopped is something the person asked not to be told of again.
type Stopped struct {
	// Kind is event or state.
	Kind string    `json:"kind"`
	Ref  string    `json:"ref"`
	Line string    `json:"line"`
	At   time.Time `json:"at"`
}

func written(ctx context.Context, s *tenant.Store, d string) (bool, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return false, err
	}
	db, err := s.Watch()
	if err != nil {
		return false, err
	}
	var n int
	err = db.QueryRowContext(ctx, "SELECT count(*) FROM briefs WHERE day = ?", d).Scan(&n)
	return n > 0, err
}

func keep(ctx context.Context, s *tenant.Store, now time.Time, lines []line) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	d := now.Format(day)
	if _, err := tx.ExecContext(ctx, `INSERT INTO briefs(day, written_at) VALUES(?, ?) ON CONFLICT(day) DO UPDATE SET written_at = excluded.written_at`, d, now.UTC().Format(stamp)); err != nil {
		return err
	}
	// A line that was pressed stays, even when it would not be gathered now:
	// what was done today is part of today.
	if _, err := tx.ExecContext(ctx, "DELETE FROM brief_items WHERE day = ? AND tap = ''", d); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO brief_items(day, place, kind, ref, at, line, detail) VALUES(?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(day, kind, ref) DO UPDATE SET place = excluded.place, at = excluded.at, line = excluded.line, detail = excluded.detail`,
			d, i, l.kind, l.ref, l.at, l.words, l.detail); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Read returns one day's brief, or false when none was written.
func Read(ctx context.Context, s *tenant.Store, d string) (Brief, bool, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return Brief{}, false, err
	}
	db, err := s.Watch()
	if err != nil {
		return Brief{}, false, err
	}
	b := Brief{Day: d, Items: []Item{}}
	var at string
	err = db.QueryRowContext(ctx, "SELECT written_at FROM briefs WHERE day = ?", d).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return Brief{}, false, nil
	}
	if err != nil {
		return Brief{}, false, err
	}
	b.Written, _ = time.Parse(stamp, at)
	rows, err := db.QueryContext(ctx, `SELECT i.kind, i.ref, i.at, i.line, i.detail, i.tap, coalesce(t.status, ''), coalesce(t.source, ''), coalesce(t.source_id, ''), coalesce(t.confirmed, 0)
		FROM brief_items i LEFT JOIN state_items t ON t.id = i.ref AND i.kind IN ('overdue', 'due', 'ask')
		WHERE i.day = ? ORDER BY CASE i.kind WHEN 'today' THEN 0 WHEN 'overdue' THEN 1 WHEN 'due' THEN 2 WHEN 'ask' THEN 3 WHEN 'tomorrow' THEN 4 ELSE 5 END, i.place, i.ref`, d)
	if err != nil {
		return Brief{}, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var it Item
		var status, source, sourceID string
		var confirmed bool
		if err := rows.Scan(&it.Kind, &it.Ref, &it.At, &it.Line, &it.Detail, &it.Tap, &status, &source, &sourceID, &confirmed); err != nil {
			return Brief{}, false, err
		}
		if it.Tap == "" {
			switch {
			case status == state.Done, it.Kind == KindAsk && confirmed:
				it.Tap = TapDone
			case status == state.Dropped:
				it.Tap = TapDismissed
			}
		}
		it.ChatID = state.ChatOf(source, sourceID)
		b.Items = append(b.Items, it)
	}
	return b, true, rows.Err()
}

// Days returns the days that have a brief, the newest first.
func Days(ctx context.Context, s *tenant.Store, most int) ([]string, error) {
	out := []string{}
	if has, err := s.HasWatch(); err != nil || !has {
		return out, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT day FROM briefs ORDER BY day DESC LIMIT ?", most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// What a person presses on a line.
const (
	TapDone      = "done"
	TapDismissed = "dismissed"
	TapStopped   = "stopped"
	// TapUndo takes back what was pressed.
	TapUndo = ""
)

// Tap keeps what the person pressed on a line. Done closes the goal or
// promise behind it, or confirms the one it asks about. Dismissed takes the
// line off this brief, and drops one it asks about: they say it is not so.
// Stopped keeps the thing out of every later brief. Undo takes each of them
// back.
func Tap(ctx context.Context, s *tenant.Store, d, kind, ref, tap string, now time.Time) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	var words, was string
	err = db.QueryRowContext(ctx, "SELECT line, tap FROM brief_items WHERE day = ? AND kind = ? AND ref = ?", d, kind, ref).Scan(&words, &was)
	if errors.Is(err, sql.ErrNoRows) {
		return errNoBrief
	}
	if err != nil {
		return err
	}
	about, id := "state", ref
	switch kind {
	case KindToday, KindTomorrow:
		about, id = "event", series(ref)
	case KindProblem:
		about = "problem"
	}
	if about == "state" {
		var c state.Change
		open, done, dropped, yes := state.Open, state.Done, state.Dropped, true
		switch {
		case tap == TapDone && kind == KindAsk:
			c.Confirmed = &yes
		case tap == TapDone:
			c.Status = &done
		case tap == TapDismissed && kind == KindAsk:
			c.Status = &dropped
		case tap == TapUndo:
			c.Status = &open
			if kind == KindAsk && was != TapDismissed {
				no := false
				c.Confirmed = &no
			}
		}
		if c != (state.Change{}) {
			if _, err := state.Update(ctx, s, id, c, now); err != nil && !errors.Is(err, state.ErrNotFound) {
				return err
			}
		}
	}
	if about != "problem" {
		if tap == TapStopped {
			_, err = db.ExecContext(ctx, `INSERT INTO brief_stopped(kind, ref, line, stopped_at) VALUES(?, ?, ?, ?) ON CONFLICT DO NOTHING`, about, id, words, now.UTC().Format(stamp))
		} else if was == TapStopped {
			err = Resume(ctx, s, about, id)
		}
		if err != nil && !errors.Is(err, errNoBrief) {
			return err
		}
	}
	_, err = db.ExecContext(ctx, "UPDATE brief_items SET tap = ? WHERE day = ? AND kind = ? AND ref = ?", tap, d, kind, ref)
	return err
}

// StoppedList returns what the person asked not to be told of, the newest
// first.
func StoppedList(ctx context.Context, s *tenant.Store) ([]Stopped, error) {
	out := []Stopped{}
	if has, err := s.HasWatch(); err != nil || !has {
		return out, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT kind, ref, line, stopped_at FROM brief_stopped ORDER BY stopped_at DESC, ref")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Stopped
		var at string
		if err := rows.Scan(&x.Kind, &x.Ref, &x.Line, &at); err != nil {
			return nil, err
		}
		x.At, _ = time.Parse(stamp, at)
		out = append(out, x)
	}
	return out, rows.Err()
}

func stoppedRefs(ctx context.Context, s *tenant.Store) (map[string]bool, error) {
	list, err := StoppedList(ctx, s)
	out := map[string]bool{}
	for _, x := range list {
		out[x.Kind+"/"+x.Ref] = true
	}
	return out, err
}

// Resume lets something stopped be in the brief again.
func Resume(ctx context.Context, s *tenant.Store, kind, ref string) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, "DELETE FROM brief_stopped WHERE kind = ? AND ref = ?", kind, ref)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, errNoBrief)
	}
	return nil
}
