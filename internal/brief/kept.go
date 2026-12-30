package brief

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strings"
	"time"

	"keystone/internal/signals"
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
	// ByModel says a model put it in order. Without one it is code's.
	ByModel bool `json:"by_model"`
}

// Item is one line of a brief.
type Item struct {
	// Kind is today or tomorrow for an event, overdue or due for a goal or
	// promise, ask for one that waits for the person's word, news for what
	// came by mail or changed in the calendar, note for a sender Keystone
	// turned down by itself, or problem.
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
	// Link opens the message it came from at Gmail.
	Link string `json:"link,omitempty"`
	// LeftOut says there was no room for it, or a model left it out.
	LeftOut bool `json:"left_out,omitempty"`
	// Can says what "not again" may stop beside the thing itself: thread,
	// sender or kind.
	Can []string `json:"can,omitempty"`
}

// Stopped is something the person asked not to be told of again.
type Stopped struct {
	// Kind is event or state, or thread, sender or kind for all of those.
	Kind string    `json:"kind"`
	Ref  string    `json:"ref"`
	Line string    `json:"line"`
	At   time.Time `json:"at"`
	// ByItself says Keystone did it, after enough dismissals.
	ByItself bool `json:"by_itself,omitempty"`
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

func keep(ctx context.Context, s *tenant.Store, now time.Time, lines []line, byModel bool) error {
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
	if _, err := tx.ExecContext(ctx, `INSERT INTO briefs(day, written_at, by_model) VALUES(?, ?, ?) ON CONFLICT(day) DO UPDATE SET written_at = excluded.written_at, by_model = excluded.by_model`, d, now.UTC().Format(stamp), byModel); err != nil {
		return err
	}
	// A line that was pressed stays, even when it would not be gathered now:
	// what was done today is part of today.
	if _, err := tx.ExecContext(ctx, "DELETE FROM brief_items WHERE day = ? AND tap = ''", d); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO brief_items(day, place, kind, ref, at, line, detail, left_out) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(day, kind, ref) DO UPDATE SET place = excluded.place, at = excluded.at, line = excluded.line, detail = excluded.detail, left_out = excluded.left_out`,
			d, i, l.kind, l.ref, l.at, l.words, l.detail, l.left); err != nil {
			return err
		}
		// What came in is told once, in one day's brief.
		switch l.kind {
		case KindNews:
			_, err = tx.ExecContext(ctx, "UPDATE signals SET told = ? WHERE id = CAST(? AS INTEGER)", d, l.ref)
		case KindNote:
			about, ref, _ := strings.Cut(l.ref, "/")
			_, err = tx.ExecContext(ctx, "UPDATE brief_stopped SET told = ? WHERE kind = ? AND ref = ?", d, about, ref)
		}
		if err != nil {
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
	err = db.QueryRowContext(ctx, "SELECT written_at, by_model FROM briefs WHERE day = ?", d).Scan(&at, &b.ByModel)
	if errors.Is(err, sql.ErrNoRows) {
		return Brief{}, false, nil
	}
	if err != nil {
		return Brief{}, false, err
	}
	b.Written, _ = time.Parse(stamp, at)
	rows, err := db.QueryContext(ctx, `SELECT i.kind, i.ref, i.at, i.line, i.detail, i.tap, coalesce(t.status, ''), coalesce(t.source, ''), coalesce(t.source_id, ''), coalesce(t.confirmed, 0),
			i.left_out, coalesce(g.source, ''), coalesce(g.ref, ''), coalesce(g.why, '')
		FROM brief_items i LEFT JOIN state_items t ON t.id = i.ref AND i.kind IN ('overdue', 'due', 'ask')
			LEFT JOIN signals g ON i.kind = 'news' AND g.id = CAST(i.ref AS INTEGER)
		WHERE i.day = ? ORDER BY CASE i.kind WHEN 'today' THEN 0 WHEN 'overdue' THEN 1 WHEN 'due' THEN 2 WHEN 'news' THEN 3 WHEN 'ask' THEN 4 WHEN 'tomorrow' THEN 5 WHEN 'note' THEN 6 ELSE 7 END, i.place, i.ref`, d)
	if err != nil {
		return Brief{}, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var it Item
		var status, source, sourceID, from, message, why string
		var confirmed bool
		if err := rows.Scan(&it.Kind, &it.Ref, &it.At, &it.Line, &it.Detail, &it.Tap, &status, &source, &sourceID, &confirmed, &it.LeftOut, &from, &message, &why); err != nil {
			return Brief{}, false, err
		}
		if it.Tap == "" {
			switch {
			case status == state.Done, it.Kind == KindAsk && confirmed:
				it.Tap = TapDone
			case it.Kind == KindNews && why == signals.YouReplied:
				it.Tap = TapDone
			case status == state.Dropped:
				it.Tap = TapDismissed
			}
		}
		it.ChatID = state.ChatOf(source, sourceID)
		if source == state.FromMail {
			_, message, _ = strings.Cut(sourceID, "/")
			from = signals.Gmail
		}
		if from == signals.Gmail && message != "" {
			it.Link = mailLink + url.PathEscape(message)
		}
		switch {
		case it.Kind == KindNews && from == signals.Gmail:
			it.Can = []string{"thread", "sender"}
		case it.Kind == KindNews:
			it.Can = []string{"event", "sender"}
		case it.Kind == KindAsk, it.Kind == KindTomorrow:
			it.Can = []string{"kind"}
		}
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
//
// what says what Stopped stops: thread or sender for what came in, kind for
// every line of the kind, and empty for the thing itself.
func Tap(ctx context.Context, s *tenant.Store, d, kind, ref, tap, what string, now time.Time) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	var words, was, wasStopped string
	err = db.QueryRowContext(ctx, "SELECT line, tap, stopped FROM brief_items WHERE day = ? AND kind = ? AND ref = ?", d, kind, ref).Scan(&words, &was, &wasStopped)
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
	case KindProblem, KindNote:
		about = "problem"
	case KindNews:
		if about, id, words, err = newsAbout(ctx, db, ref, words, what); err != nil {
			return err
		}
	}
	stops := about + "/" + id
	if was == TapStopped && wasStopped == "" {
		wasStopped = stops // pressed before what it stopped was kept beside it
	}
	if what == "kind" && about != "problem" && kindWords[kind] != "" {
		stops, words = "kind/"+kind, kindWords[kind]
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
		if was == TapStopped && wasStopped != "" && (tap != TapStopped || wasStopped != stops) {
			k, r, _ := strings.Cut(wasStopped, "/")
			err = Resume(ctx, s, k, r)
		}
		if tap == TapStopped && (err == nil || errors.Is(err, errNoBrief)) {
			k, r, _ := strings.Cut(stops, "/")
			_, err = db.ExecContext(ctx, `INSERT INTO brief_stopped(kind, ref, line, stopped_at) VALUES(?, ?, ?, ?) ON CONFLICT DO NOTHING`, k, r, words, now.UTC().Format(stamp))
		}
		if err != nil && !errors.Is(err, errNoBrief) {
			return err
		}
	}
	if tap != TapStopped {
		stops = ""
	}
	_, err = db.ExecContext(ctx, "UPDATE brief_items SET tap = ?, stopped = ? WHERE day = ? AND kind = ? AND ref = ?", tap, stops, d, kind, ref)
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
	rows, err := db.QueryContext(ctx, "SELECT kind, ref, line, stopped_at, by_itself FROM brief_stopped ORDER BY stopped_at DESC, ref")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Stopped
		var at string
		if err := rows.Scan(&x.Kind, &x.Ref, &x.Line, &at, &x.ByItself); err != nil {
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
