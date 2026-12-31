// Package facts is Keystone's ledger of what it learned (P22-06, section 1e
// of docs/plan/SPEC-version-five.md): each fact, the store and source it
// went to, from when it was so, until when, and what replaced it.
//
// A new fact is compared with the ones already known, by a model that is
// local or trusted. One it replaces is closed with the day and never
// erased, and the person can say it is still so. knowledge.Open reads every
// store through the ledger, so a replaced fact is not given as current by a
// search, a page or recall, whatever the store.
//
// The rows are in the person's second file, watch.db. docs/architecture/facts.md
// describes it.
package facts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"keystone/internal/seam"
	"keystone/internal/tenant"
)

const (
	stamp = "2006-01-02T15:04:05.000Z"
	day   = "2006-01-02"
)

// Where a fact was said.
const (
	InChat = "chat"
	InMail = "mail"
)

// ErrNotFound says the ledger has no such replaced fact.
var ErrNotFound = errors.New("there is no such replaced fact")

// Fact is one row of the ledger.
type Fact struct {
	ID        int64
	Words     string
	Adapter   string
	Space     string
	SourceID  string
	SaidIn    string
	Ref       string
	Stated    bool
	Sensitive bool
	Seen      time.Time
	From      string
	Until     string
	By        int64
	SameAs    int64
}

// Current says the fact is still so, as far as Keystone knows.
func (f Fact) Current() bool { return f.By == 0 && f.SameAs == 0 }

// Learn writes facts into the ledger, once each.
func Learn(ctx context.Context, s *tenant.Store, list ...Fact) error {
	return learn(ctx, s, 0, list...)
}

func learn(ctx context.Context, s *tenant.Store, settled int, list ...Fact) error {
	if len(list) == 0 {
		return nil
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, f := range list {
		if f.Words = strings.Join(strings.Fields(f.Words), " "); f.Words == "" {
			continue
		}
		if f.From == "" {
			f.From = f.Seen.Format(day)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO memory_facts(words, adapter, space, source_id, said_in, ref, stated, sensitive, seen_at, true_from, settled)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(adapter, source_id, ref, words) DO NOTHING`,
			f.Words, f.Adapter, f.Space, f.SourceID, f.SaidIn, f.Ref, f.Stated, f.Sensitive, f.Seen.UTC().Format(stamp), f.From, settled); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const broughtOver = "facts.brought_over"

// BringOver writes the facts the memory pass kept before there was a ledger
// into it, once: with the day each was learned, and taken as compared, since
// nobody can say now which of them was meant to replace which.
func BringOver(ctx context.Context, s *tenant.Store, adapter string) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	var done string
	if err := db.QueryRowContext(ctx, "SELECT value FROM watch_meta WHERE key = ?", broughtOver).Scan(&done); err == nil {
		return nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	rows, err := s.DB().QueryContext(ctx, "SELECT chat_id, turn_id, space, source_id, sensitive, facts, created_at FROM memory_passes WHERE status = 'done' AND source_id != '' ORDER BY seq")
	if err != nil {
		return err
	}
	defer rows.Close()
	var list []Fact
	for rows.Next() {
		var chat, turn, raw, seen string
		f := Fact{Adapter: adapter, SaidIn: InChat, Stated: true}
		if err := rows.Scan(&chat, &turn, &f.Space, &f.SourceID, &f.Sensitive, &raw, &seen); err != nil {
			return err
		}
		f.Ref = chat + "/" + turn
		f.Seen, _ = time.Parse(stamp, seen)
		var words []string
		if err := json.Unmarshal([]byte(raw), &words); err != nil {
			continue // a row that does not read is left where it is
		}
		for _, w := range words {
			f.Words = w
			list = append(list, f)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := learn(ctx, s, 1, list...); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "INSERT INTO watch_meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO NOTHING", broughtOver, fmt.Sprint(len(list)))
	return err
}

// Moved follows a source the person changed: its facts are in another
// source now, or in none. was is the fact that was corrected or forgotten,
// and is what it reads as now, empty when it was forgotten. A forgotten
// fact's row goes, and what it had replaced is so again.
func Moved(ctx context.Context, s *tenant.Store, adapter, from, to, was, is string) error {
	if has, err := s.HasWatch(); err != nil || !has {
		return err
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	was, is = strings.Join(strings.Fields(was), " "), strings.Join(strings.Fields(is), " ")
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if is == "" {
		for _, q := range []string{
			"UPDATE memory_facts SET replaced_by = 0, true_until = '' WHERE replaced_by IN (SELECT id FROM memory_facts WHERE adapter = ? AND source_id = ? AND words = ?)",
			"UPDATE memory_facts SET same_as = 0 WHERE same_as IN (SELECT id FROM memory_facts WHERE adapter = ? AND source_id = ? AND words = ?)",
			"DELETE FROM memory_facts WHERE adapter = ? AND source_id = ? AND words = ?",
		} {
			if _, err := tx.ExecContext(ctx, q, adapter, from, was); err != nil {
				return err
			}
		}
	} else if _, err := tx.ExecContext(ctx, "UPDATE OR REPLACE memory_facts SET words = ?, stated = 1 WHERE adapter = ? AND source_id = ? AND words = ?", is, adapter, from, was); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE OR REPLACE memory_facts SET source_id = ? WHERE adapter = ? AND source_id = ?", to, adapter, from); err != nil {
		return err
	}
	return tx.Commit()
}

// Label follows a space the person marked sensitive or normal, so what is
// said beside an ordinary page never holds a fact of a sensitive space.
func Label(ctx context.Context, s *tenant.Store, adapter, space string, sensitive bool) error {
	if has, err := s.HasWatch(); err != nil || !has {
		return err
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "UPDATE memory_facts SET sensitive = ? WHERE adapter = ? AND space = ? AND source_id != ''", sensitive, adapter, space)
	return err
}

const columns = "id, words, adapter, space, source_id, said_in, ref, stated, sensitive, seen_at, true_from, true_until, replaced_by, same_as"

func read(ctx context.Context, db *sql.DB, where string, args ...any) ([]Fact, error) {
	rows, err := db.QueryContext(ctx, "SELECT "+columns+" FROM memory_facts WHERE "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Fact{}
	for rows.Next() {
		var f Fact
		var seen string
		if err := rows.Scan(&f.ID, &f.Words, &f.Adapter, &f.Space, &f.SourceID, &f.SaidIn, &f.Ref, &f.Stated, &f.Sensitive, &seen, &f.From, &f.Until, &f.By, &f.SameAs); err != nil {
			return nil, err
		}
		f.Seen, _ = time.Parse(stamp, seen)
		out = append(out, f)
	}
	return out, rows.Err()
}

// Unsettled returns facts not yet compared with what was known before
// them, the oldest first.
func Unsettled(ctx context.Context, s *tenant.Store, most int) ([]Fact, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return nil, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	return read(ctx, db, "settled = 0 ORDER BY id LIMIT ?", most)
}

// Near returns the facts known before f that are still so and most likely
// to be about the same thing, at most most of them: the ones that share
// the most words with it first, then the newest. A model sees them, so a
// fact that shares no word can still be found.
func Near(ctx context.Context, s *tenant.Store, f Fact, most int) ([]Fact, error) {
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	// What a letter says never puts out of date what the person said, nor
	// what another sender wrote: only what the same sender wrote before.
	only := ""
	if f.SaidIn == InMail {
		sender, _, _ := strings.Cut(f.Ref, "/")
		if sender == "" {
			return nil, nil
		}
		only = sender + "/"
	}
	list, err := read(ctx, db, `(seen_at < ?1 OR seen_at = ?1 AND id < ?2) AND id != ?2 AND replaced_by = 0 AND same_as = 0 AND NOT (ref = ?3 AND said_in = ?4)
		AND (?5 = '' OR said_in = 'mail' AND substr(ref, 1, length(?5)) = ?5) ORDER BY seen_at DESC, id DESC`, f.Seen.UTC().Format(stamp), f.ID, f.Ref, f.SaidIn, only)
	if err != nil {
		return nil, err
	}
	mine := wordsOf(f.Words)
	shared := map[int64]int{}
	for _, o := range list {
		for w := range wordsOf(o.Words) {
			if mine[w] {
				shared[o.ID]++
			}
		}
	}
	slices.SortStableFunc(list, func(a, b Fact) int { return shared[b.ID] - shared[a.ID] })
	return list[:min(len(list), max(most, 0))], nil
}

// wordsOf are a fact's words that say what it is about.
func wordsOf(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if utf8.RuneCountInString(w) > 2 && !common[w] {
			out[strings.TrimSuffix(w, "s")] = true
		}
	}
	return out
}

var common = map[string]bool{"the": true, "person": true, "their": true, "they": true, "and": true, "has": true, "have": true, "had": true, "was": true,
	"are": true, "for": true, "with": true, "from": true, "that": true, "this": true, "who": true, "his": true, "her": true, "him": true, "she": true, "user": true}

// Request asks a model which of the facts known before a new one says the
// same, and which it puts out of date. It has no tools.
func Request(prompt string, maxOutputTokens int, f Fact, known []Fact) seam.Request {
	var b strings.Builder
	fmt.Fprintf(&b, "The new fact, learned on %s:\n%s\n\nThe facts known before it:\n", f.From, f.Words)
	for i, k := range known {
		fmt.Fprintf(&b, "%d. (%s) %s\n", i+1, k.From, k.Words)
	}
	return seam.Request{
		System:          []seam.Block{{Type: seam.BlockText, Text: prompt}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: b.String()}}}},
		MaxOutputTokens: maxOutputTokens,
		NoThinking:      true,
	}
}

// Verdict is which of the facts shown a new one says again, and which it
// replaces.
type Verdict struct{ Same, Replaces []Fact }

// ErrUnreadable says an answer does not read as a verdict.
var ErrUnreadable = errors.New("the answer does not say which facts are replaced")

// Parse reads a model's answer. A number that is not on the list, one named
// twice, and an answer that replaces more than most facts refuse the whole
// of it: a fact is never closed on an answer that is half wrong.
func Parse(answer string, known []Fact, most int) (Verdict, error) {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return Verdict{}, fmt.Errorf("%w: it holds no JSON object", ErrUnreadable)
	}
	var raw struct {
		Same     *[]int `json:"same"`
		Replaces *[]int `json:"replaces"`
	}
	if err := json.Unmarshal([]byte(answer[start:end+1]), &raw); err != nil || raw.Same == nil || raw.Replaces == nil {
		return Verdict{}, fmt.Errorf("%w: it has no lists named same and replaces", ErrUnreadable)
	}
	if len(*raw.Replaces) > most {
		return Verdict{}, fmt.Errorf("%w: it replaces %d facts at once", ErrUnreadable, len(*raw.Replaces))
	}
	var v Verdict
	seen := map[int]bool{}
	for _, l := range []struct {
		from []int
		into *[]Fact
	}{{*raw.Same, &v.Same}, {*raw.Replaces, &v.Replaces}} {
		for _, n := range l.from {
			if n < 1 || n > len(known) || seen[n] {
				return Verdict{}, fmt.Errorf("%w: it names %d", ErrUnreadable, n)
			}
			seen[n] = true
			*l.into = append(*l.into, known[n-1])
		}
	}
	return v, nil
}

// Settle writes down how a new fact stands to the ones before it. One it
// replaces ends the day the new one began, and so does every fact that said
// the same as that one. A new fact that only says again what is known is
// kept beside it.
func Settle(ctx context.Context, s *tenant.Store, f Fact, v Verdict) error {
	db, err := s.Watch()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, old := range v.Replaces {
		until := max(f.From, old.From)
		if _, err := tx.ExecContext(ctx, "UPDATE memory_facts SET replaced_by = ?, true_until = ? WHERE (id = ? OR same_as = ?) AND id != ? AND replaced_by = 0", f.ID, until, old.ID, old.ID, f.ID); err != nil {
			return err
		}
	}
	same := int64(0)
	if len(v.Same) > 0 && len(v.Replaces) == 0 {
		same = v.Same[0].ID
	}
	if _, err := tx.ExecContext(ctx, "UPDATE memory_facts SET settled = 1, same_as = ? WHERE id = ?", same, f.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// StillTrue takes back a replacement: the fact, and every one that said the
// same, is so again. The one that replaced it stays.
func StillTrue(ctx context.Context, s *tenant.Store, id int64) error {
	if has, err := s.HasWatch(); err != nil || !has {
		return errors.Join(ErrNotFound, err)
	}
	db, err := s.Watch()
	if err != nil {
		return err
	}
	res, err := db.ExecContext(ctx, `UPDATE memory_facts SET replaced_by = 0, true_until = '' WHERE replaced_by != 0 AND (id = ?1 OR same_as = ?1 OR id = (SELECT same_as FROM memory_facts WHERE id = ?1 AND same_as != 0))`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNotFound, err)
	}
	return nil
}

// All returns the whole ledger as it stands for one adapter's sources, and
// what was said in mail, which is in no store: what a copy of a memory
// holds (P28-01).
func All(ctx context.Context, s *tenant.Store, adapter string) ([]Fact, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return nil, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	return read(ctx, db, "adapter = ? OR source_id = '' ORDER BY id", adapter)
}

// Bring puts facts of a copy into the ledger. In each, By and SameAs are
// the place in the list, counted from 1, of the fact that replaced it or
// says the same, and 0 for none. One that is here already is left as it
// is, so what the person said here since the copy was made stands. It
// returns how many were new.
func Bring(ctx context.Context, s *tenant.Store, list []Fact) (int, error) {
	if len(list) == 0 {
		return 0, nil
	}
	db, err := s.Watch()
	if err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	ids, fresh, added := make([]int64, len(list)), make([]bool, len(list)), 0
	for i, f := range list {
		res, err := tx.ExecContext(ctx, `INSERT INTO memory_facts(words, adapter, space, source_id, said_in, ref, stated, sensitive, seen_at, true_from, settled)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1) ON CONFLICT(adapter, source_id, ref, words) DO NOTHING`,
			f.Words, f.Adapter, f.Space, f.SourceID, f.SaidIn, f.Ref, f.Stated, f.Sensitive, f.Seen.UTC().Format(stamp), f.From)
		if err != nil {
			return 0, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return 0, err
		} else if n > 0 {
			fresh[i], added = true, added+1
		}
		if err := tx.QueryRowContext(ctx, "SELECT id FROM memory_facts WHERE adapter = ? AND source_id = ? AND ref = ? AND words = ?", f.Adapter, f.SourceID, f.Ref, f.Words).Scan(&ids[i]); err != nil {
			return 0, err
		}
	}
	at := func(place int64) int64 {
		if place < 1 || place > int64(len(ids)) {
			return 0
		}
		return ids[place-1]
	}
	for i, f := range list {
		by, same := at(f.By), at(f.SameAs)
		if !fresh[i] || by == 0 && same == 0 || by == ids[i] || same == ids[i] {
			continue
		}
		until := f.Until
		if by == 0 {
			until = ""
		}
		if _, err := tx.ExecContext(ctx, "UPDATE memory_facts SET replaced_by = ?, true_until = ?, same_as = ? WHERE id = ?", by, until, same, ids[i]); err != nil {
			return 0, err
		}
	}
	return added, tx.Commit()
}

// Old is a fact that was replaced, and what is so instead.
type Old struct {
	ID       int64  `json:"id"`
	SourceID string `json:"-"`
	Fact     string `json:"fact"`
	Until    string `json:"until"`
	Now      string `json:"now"`
}

// Replaced returns every replaced fact of one adapter's sources, for the
// person's own Memory screen.
func Replaced(ctx context.Context, s *tenant.Store, adapter string) ([]Old, error) {
	if has, err := s.HasWatch(); err != nil || !has {
		return nil, err
	}
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT f.id, f.source_id, f.words, f.true_until, coalesce(n.words, '') FROM memory_facts f LEFT JOIN memory_facts n ON n.id = f.replaced_by
		WHERE f.replaced_by != 0 AND f.adapter = ? AND f.source_id != '' ORDER BY f.id DESC`, adapter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Old
	for rows.Next() {
		var o Old
		if err := rows.Scan(&o.ID, &o.SourceID, &o.Fact, &o.Until, &o.Now); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
