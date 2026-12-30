package signals

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"keystone/internal/tenant"
)

// ErrNotFound says the person has no such message in the inbox.
var ErrNotFound = errors.New("there is no such message")

// Source is how one source stands: what the brief's page says of it.
type Source struct {
	// Name is gmail or calendar.
	Name string `json:"name"`
	// Read is when it last answered, and Failing says it does not now.
	Read    time.Time `json:"read,omitzero"`
	Failing bool      `json:"failing,omitempty"`
}

// Standing is the sources that were ever asked, and how many messages wait
// to be sorted.
func Standing(ctx context.Context, s *tenant.Store) (list []Source, unread int, err error) {
	list = []Source{}
	if has, err := s.HasWatch(); err != nil || !has {
		return list, 0, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, 0, err
	}
	rows, err := db.QueryContext(ctx, "SELECT source, asked_at, fails FROM signal_sources ORDER BY source DESC")
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var x Source
		var at string
		var fails int
		if err := rows.Scan(&x.Name, &at, &fails); err != nil {
			return nil, 0, err
		}
		x.Read, _ = time.Parse(stamp, at)
		x.Failing = fails > 0
		list = append(list, x)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	err = db.QueryRowContext(ctx, "SELECT count(*) FROM signals WHERE kind = ? AND state IN (?, ?, ?)", MailIn, New, Waiting, Stuck).Scan(&unread)
	return list, unread, err
}

// FiledSince returns the mail since a time that is not in any brief, the newest
// first: what was filed, and what could not be sorted.
func FiledSince(ctx context.Context, s *tenant.Store, since time.Time, most int) ([]Signal, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return []Signal{}, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	return read(ctx, db, "kind = ? AND at >= ? AND told = '' AND state IN (?, ?, ?, ?) ORDER BY at DESC, id DESC LIMIT ?", MailIn, at(since), Filed, New, Waiting, Stuck, most)
}

// Want puts a filed message in the next brief, and keeps every rule from
// filing its sender: the person said it should have been there.
func Want(ctx context.Context, s *tenant.Store, id int64, now time.Time) (Signal, error) {
	db, err := s.Watch()
	if err != nil {
		return Signal{}, err
	}
	got, err := read(ctx, db, "id = ? AND kind = ?", id, MailIn)
	if err == nil && len(got) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Signal{}, err
	}
	g := got[0]
	if g.Line == "" {
		g.Line = plainLine(messageOf(g, "", time.UTC))
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Signal{}, err
	}
	defer tx.Rollback()
	from := Sender(g.Who)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO signal_wanted(sender, added_at) VALUES(?, ?) ON CONFLICT DO NOTHING", []any{from, at(now)}},
		{"DELETE FROM brief_stopped WHERE kind = 'sender' AND ref = ? OR kind = 'thread' AND ref = ?", []any{from, g.Thread}},
		{"UPDATE signals SET told = '' WHERE id = ?", []any{id}},
		{"INSERT INTO signal_marks(signal, said, verdict, marked_at) SELECT id, said, 'brief', ? FROM signals WHERE id = ? AND said != '' ON CONFLICT(signal) DO UPDATE SET verdict = 'brief', marked_at = excluded.marked_at", []any{at(now), id}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return Signal{}, err
		}
	}
	g.State, g.Why = Brief, "You said it belongs in your brief."
	if err := settle(ctx, tx, id, g.State, g.Line, g.Why); err != nil {
		return Signal{}, err
	}
	return g, tx.Commit()
}

// ForBrief returns what is for the brief of a day: what was not told yet,
// and what that day's brief already has.
func ForBrief(ctx context.Context, db *sql.DB, day string) ([]Signal, error) {
	return read(ctx, db, "state IN (?, ?) AND told IN ('', ?) ORDER BY state = ? DESC, at DESC, id DESC", Brief, Today, day, Today)
}
