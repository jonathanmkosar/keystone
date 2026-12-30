package signals

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"keystone/internal/sorting"
	"keystone/internal/tenant"
)

// The check on the person's own mail (P22-12): they say of fifty sorted
// messages whether each went where it should, and the same bar holds that
// the sorting trial has (docs/architecture/sorting.md).

// MarksNeeded is how many messages are marked before the count says
// anything.
const MarksNeeded = 50

// ToMark is one message as the check shows it. Verdicts are file, brief and
// today.
type ToMark struct {
	Signal
	// Said is what Keystone first said of it, and Mark what the person says.
	Said, Mark sorting.Verdict
}

// Marks is what the marks add up to.
type Marks struct {
	// Marked is how many messages were marked, and Right how many of them
	// went where they should.
	Marked int `json:"marked"`
	Right  int `json:"right"`
	// Belongs is the mail that belongs in a brief, and Filed how much of it
	// was left out.
	Belongs int `json:"belongs"`
	Filed   int `json:"filed"`
	// Noise is the mail that does not, and Through how much of it got in.
	Noise   int `json:"noise"`
	Through int `json:"through"`
}

// ReadMarks returns the marks' count, and the messages to show: those
// marked, and the newest others up to MarksNeeded in all. The ones still to
// be marked come first.
func ReadMarks(ctx context.Context, s *tenant.Store) (m Marks, list []ToMark, err error) {
	list = []ToMark{}
	if has, err := s.HasWatch(); err != nil || !has {
		return m, list, err
	}
	db, err := s.Watch()
	if err != nil {
		return m, nil, err
	}
	brief := func(v sorting.Verdict) bool { return v != sorting.File }
	err = each(ctx, db, func(said, verdict sorting.Verdict) {
		m.Marked++
		switch {
		case brief(verdict) && !brief(said):
			m.Filed++
		case !brief(verdict) && brief(said):
			m.Through++
		}
		if brief(verdict) {
			m.Belongs++
		} else {
			m.Noise++
		}
		if said == verdict {
			m.Right++
		}
	})
	if err != nil {
		return m, nil, err
	}
	// The newest as they came, and not some of each: what is counted is how
	// often it goes wrong on this person's mail as it is.
	rows, err := db.QueryContext(ctx, `SELECT g.id, g.ref, g.who, g.subject, g.at, g.line, g.why, g.said, coalesce(m.verdict, '')
		FROM signals g LEFT JOIN signal_marks m ON m.signal = g.id
		WHERE m.signal IS NOT NULL OR g.id IN (SELECT id FROM signals WHERE said != '' AND id NOT IN (SELECT signal FROM signal_marks) ORDER BY at DESC, id DESC LIMIT ?)
		ORDER BY m.signal IS NOT NULL, g.at DESC, g.id DESC`, max(0, MarksNeeded-m.Marked))
	if err != nil {
		return m, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var x ToMark
		var when string
		if err := rows.Scan(&x.ID, &x.Ref, &x.Who, &x.Subject, &when, &x.Line, &x.Why, &x.Said, &x.Mark); err != nil {
			return m, nil, err
		}
		x.At, _ = time.Parse(stamp, when)
		list = append(list, x)
	}
	return m, list, rows.Err()
}

func each(ctx context.Context, db *sql.DB, f func(said, verdict sorting.Verdict)) error {
	rows, err := db.QueryContext(ctx, "SELECT said, verdict FROM signal_marks")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var said, verdict sorting.Verdict
		if err := rows.Scan(&said, &verdict); err != nil {
			return err
		}
		f(said, verdict)
	}
	return rows.Err()
}

// ErrVerdict says a mark is none of the three.
var ErrVerdict = errors.New("a verdict is file, brief, today or empty")

// Mark keeps what the person says of a sorted message, or takes it back
// when the verdict is empty. It changes nothing about the message.
func Mark(ctx context.Context, s *tenant.Store, id int64, verdict sorting.Verdict, now time.Time) error {
	if verdict != "" && !verdict.Known() {
		return ErrVerdict
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	q, args := "DELETE FROM signal_marks WHERE signal = ?", []any{id}
	if verdict != "" {
		q, args = `INSERT INTO signal_marks(signal, said, verdict, marked_at) SELECT id, said, ?, ? FROM signals WHERE id = ? AND said != ''
			ON CONFLICT(signal) DO UPDATE SET verdict = excluded.verdict, marked_at = excluded.marked_at`, []any{verdict, at(now), id}
	}
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearMarks starts the check again, as after a change of the prompt or the
// model.
func ClearMarks(ctx context.Context, s *tenant.Store) error {
	if has, err := s.HasWatch(); err != nil || !has {
		return err
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "DELETE FROM signal_marks")
	return err
}
