// Package problems is the list of what went wrong while Keystone worked by
// itself for a person (P22-08): a calendar that did not answer, a notice
// that could not be sent. A thing that happens again raises its count and
// not a second row, and one that works again leaves the list by itself.
//
// The rows are in the person's second file, watch.db.
// docs/architecture/brief.md describes it.
package problems

import (
	"context"
	"errors"
	"strings"
	"time"

	"keystone/internal/audit"
	"keystone/internal/tenant"
)

const (
	stamp   = "2006-01-02T15:04:05.000Z"
	maxWhat = 400
)

// ErrNotFound says the person's list has no such problem.
var ErrNotFound = errors.New("there is no such problem")

// Problem is one thing that went wrong.
type Problem struct {
	// Key names the thing, such as brief.calendar.
	Key string `json:"key"`
	// What says it for the person, in a sentence.
	What string `json:"what"`
	// Link is the screen that helps, such as /settings/connectors.
	Link string `json:"link,omitempty"`
	// Times is how often it happened since First.
	Times int       `json:"times"`
	First time.Time `json:"first"`
	Last  time.Time `json:"last"`
}

// Raise puts a problem on the list, or counts one that is there. One that
// had ended begins again at one. The words are searched for keys first.
func Raise(ctx context.Context, s *tenant.Store, key, what, link string, now time.Time) error {
	what = strings.Join(strings.Fields(audit.Scrub(what)), " ")
	if r := []rune(what); len(r) > maxWhat {
		what = string(r[:maxWhat])
	}
	if key == "" || what == "" {
		return errors.New("a problem has a key and says what went wrong")
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	at := now.UTC().Format(stamp)
	_, err = db.ExecContext(ctx, `INSERT INTO problems(key, what, link, first_at, last_at) VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET what = excluded.what, link = excluded.link, last_at = excluded.last_at,
			times = CASE WHEN ended_at = '' THEN times + 1 ELSE 1 END,
			first_at = CASE WHEN ended_at = '' THEN first_at ELSE excluded.first_at END, ended_at = ''`, key, what, link, at, at)
	return err
}

// End takes a problem off the list: it worked again, or the person has seen
// it. ended is false when it was not on it. A person with no second file has
// no problems, and none is made for this.
func End(ctx context.Context, s *tenant.Store, key string, now time.Time) (ended bool, err error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return false, err
	}
	db, err := s.Watch()
	if err != nil {
		return false, err
	}
	res, err := db.ExecContext(ctx, "UPDATE problems SET ended_at = ? WHERE key = ? AND ended_at = ''", now.UTC().Format(stamp), key)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// List returns what is on the person's list, the newest first.
func List(ctx context.Context, s *tenant.Store) ([]Problem, error) {
	out := []Problem{}
	if has, err := s.HasWatch(); err != nil || !has {
		return out, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT key, what, link, times, first_at, last_at FROM problems WHERE ended_at = '' ORDER BY last_at DESC, key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Problem
		var first, last string
		if err := rows.Scan(&p.Key, &p.What, &p.Link, &p.Times, &first, &last); err != nil {
			return nil, err
		}
		p.First, _ = time.Parse(stamp, first)
		p.Last, _ = time.Parse(stamp, last)
		out = append(out, p)
	}
	return out, rows.Err()
}
