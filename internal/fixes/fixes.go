// Package fixes is how Keystone learns from what went wrong (phase 27,
// decision 1122): the list of it, what a model is asked about one thing on
// it, and how its answer is held to a check before anybody is shown it.
//
// Something goes on the list when a person says a reply was not right, takes
// back what was done or says no to a step, when a run goes round in circles,
// and when a tool keeps failing (Notice). It is looked at in a quiet moment
// (look.go). What comes of it depends on where the fault was: a wrong fact is
// corrected and said so; a skill or a setting is a proposal that waits for
// the person's yes; a tool's failure is said; a fault of Keystone's own is
// written up by code, with none of the person's words (WriteUp).
//
// Nothing here changes a rule of the approval policy, and no fix may name a
// setting that does (MayPropose). The package makes no model call and
// applies nothing: internal/turn/fixes.go does.
// docs/architecture/fixes.md describes it.
package fixes

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"keystone/internal/audit"
	"keystone/internal/tenant"
)

const (
	stamp    = "2006-01-02T15:04:05.000Z"
	maxLine  = 300
	maxNote  = 2000
	maxInput = 4000
)

// What noticed a thing.
const (
	Wrong    = "wrong"    // the person said a reply was not right
	Undone   = "undone"   // the person took back what was done
	Declined = "declined" // the person said no to a step
	Loop     = "loop"     // a run went round in circles
	Tool     = "tool"     // a tool failed
	CaseHow  = "case"     // a case that passed fails
)

// Where a thing stands.
const (
	New      = "new"
	Looked   = "looked"
	Proposed = "proposed"
	Fixed    = "fixed"
	No       = "declined"
)

// Where the fault was.
const (
	Memory  = "memory"
	Outside = "outside"
	Skill   = "skill"
	Setting = "setting"
	Bug     = "bug"
	None    = "none"
)

// The errors of an answer. Test with errors.Is.
var (
	ErrNotFound = errors.New("there is no such thing on the list")
	ErrNotAsked = errors.New("it does not wait for an answer")
)

// Words are a skill's words.
type Words struct {
	Name         string `json:"name"`
	When         string `json:"when"`
	Instructions string `json:"instructions"`
}

// Must is what a check asks of a try: code reads the reply and the tools it
// called, and no model judges it.
type Must struct {
	// Has and Lacks are words the reply must hold and must not, without case.
	Has   []string `json:"has,omitempty"`
	Lacks []string `json:"lacks,omitempty"`
	// Calls and NeverCalls name a tool the reply must call, and must not.
	Calls      string `json:"calls,omitempty"`
	NeverCalls string `json:"never_calls,omitempty"`
}

// FactFix is a fact of the person's memory, as it was and as it should read.
type FactFix struct {
	SourceID string `json:"source_id"`
	Was      string `json:"was"`
	Is       string `json:"is"`
}

// SettingFix is a setting's new value, and the one it had.
type SettingFix struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Value string `json:"value"`
	Was   string `json:"was"`
}

// Fix is one change. One of Fact, Skill and Setting is set, or none.
type Fix struct {
	// Fact is a fact of the person's memory as it was and as it should read.
	Fact *FactFix `json:"fact,omitempty"`
	// Skill is a skill's words as they should be, and SkillWas as they were:
	// absent for a new skill.
	Skill    *Words `json:"skill,omitempty"`
	SkillWas *Words `json:"skill_was,omitempty"`
	// Setting is a setting's new value and the one it had.
	Setting *SettingFix `json:"setting,omitempty"`
	// Said is the request the fix is tried with, and Must what the try is
	// held to: it failed without the fix and passed with it.
	Said string `json:"said,omitempty"`
	Must *Must  `json:"must,omitempty"`
	// Checks is Must in words.
	Checks string `json:"checks,omitempty"`
	// WriteUp is what is said of a fault of Keystone's own, written by code.
	WriteUp string `json:"write_up,omitempty"`
}

// Thing is one thing on the list.
type Thing struct {
	ID        string `json:"id"`
	How       string `json:"how"`
	ChatID    string `json:"chat_id"`
	ChatTitle string `json:"chat_title"`
	TurnID    string `json:"turn_id"`
	Tool      string `json:"tool,omitempty"`
	// What says what happened, and Note is what the person wrote about it.
	What  string `json:"what"`
	Note  string `json:"note,omitempty"`
	Times int    `json:"times"`
	State string `json:"state"`
	Cause string `json:"cause,omitempty"`
	// Says is what was found or proposed, in a line.
	Says    string    `json:"says,omitempty"`
	Fix     Fix       `json:"fix"`
	Created time.Time `json:"created"`
	Last    time.Time `json:"last"`

	Input string `json:"-"`
	Tries int    `json:"-"`
	key   string
}

// Noticed is a thing as it is noticed.
type Noticed struct {
	// Key names it: the same key again is the same thing once more.
	Key, How, ChatID, TurnID, Tool, Input, What, Note string
}

func line(s string, most int) string {
	s = strings.Join(strings.Fields(audit.Scrub(s)), " ")
	if r := []rune(s); len(r) > most {
		s = string(r[:most-1]) + "…"
	}
	return s
}

func newID() (string, error) {
	var raw [8]byte
	_, err := rand.Read(raw[:])
	return hex.EncodeToString(raw[:]), err
}

// Notice puts a thing on the list, or counts one that is there. One that was
// looked at, fixed or declined is new again; one that waits for a yes stays.
func Notice(ctx context.Context, s *tenant.Store, n Noticed, now time.Time) error {
	id, err := newID()
	if err != nil {
		return err
	}
	at := now.UTC().Format(stamp)
	_, err = s.DB().ExecContext(ctx, `INSERT INTO fixes(id, key, how, chat_id, turn_id, tool, input, what, note, created_at, last_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET chat_id = excluded.chat_id, turn_id = excluded.turn_id, input = excluded.input, what = excluded.what,
			note = CASE WHEN excluded.note = '' THEN note ELSE excluded.note END, times = times + 1, last_at = excluded.last_at, tries = 0,
			cause = CASE WHEN state = 'proposed' THEN cause ELSE '' END, says = CASE WHEN state = 'proposed' THEN says ELSE '' END,
			fix = CASE WHEN state = 'proposed' THEN fix ELSE '{}' END, state = CASE WHEN state = 'proposed' THEN state ELSE 'new' END`,
		id, n.Key, n.How, n.ChatID, n.TurnID, n.Tool, line(n.Input, maxInput), line(n.What, maxLine), line(n.Note, maxNote), at, at)
	return err
}

// Worked takes a tool's failures off the list: it works again.
func Worked(ctx context.Context, s *tenant.Store, tool string) error {
	_, err := s.DB().ExecContext(ctx, "DELETE FROM fixes WHERE key = ?", ToolKey(tool))
	return err
}

// ToolKey is the key of a tool's failures.
func ToolKey(tool string) string { return "tool:" + tool }

const columns = `f.id, f.key, f.how, f.chat_id, c.title, f.turn_id, f.tool, f.input, f.what, f.note, f.times, f.state, f.cause, f.says, f.fix, f.tries, f.created_at, f.last_at
	FROM fixes f JOIN chats c ON c.id = f.chat_id `

func read(ctx context.Context, s *tenant.Store, where string, args ...any) ([]Thing, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT "+columns+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Thing{}
	for rows.Next() {
		var t Thing
		var fix, created, last string
		if err := rows.Scan(&t.ID, &t.key, &t.How, &t.ChatID, &t.ChatTitle, &t.TurnID, &t.Tool, &t.Input, &t.What, &t.Note, &t.Times, &t.State, &t.Cause, &t.Says, &fix, &t.Tries, &created, &last); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(fix), &t.Fix); err != nil {
			return nil, err
		}
		t.Created, _ = time.Parse(stamp, created)
		t.Last, _ = time.Parse(stamp, last)
		out = append(out, t)
	}
	return out, rows.Err()
}

// List returns what a person is shown, newest first: a tool's failures only
// once there are toolFails of them, a step they undid or said no to only once
// something came of it, and nothing they said no to here.
func List(ctx context.Context, s *tenant.Store, toolFails, most int) ([]Thing, error) {
	return read(ctx, s, `WHERE f.state != 'declined' AND (f.how != 'tool' OR f.times >= ?)
		AND (f.how NOT IN ('undone', 'declined') OR f.state IN ('proposed', 'fixed') OR f.cause NOT IN ('', 'none')) ORDER BY f.last_at DESC, f.seq DESC LIMIT ?`, toolFails, most)
}

// Get returns one thing.
func Get(ctx context.Context, s *tenant.Store, id string) (Thing, error) {
	th, err := Find(ctx, s, id)
	if err == nil && th.ID != id {
		err = ErrNotFound
	}
	return th, err
}

// Find returns one thing by its key or its id.
func Find(ctx context.Context, s *tenant.Store, key string) (Thing, error) {
	list, err := read(ctx, s, "WHERE f.key = ?1 OR f.id = ?1", key)
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Thing{}, err
	}
	return list[0], nil
}

// Waiting returns what is to be looked at, the oldest first: what has rested
// since before. A tool's failures wait until there are toolFails of them.
func Waiting(ctx context.Context, s *tenant.Store, before time.Time, toolFails, most int) ([]Thing, error) {
	return read(ctx, s, "WHERE f.state = 'new' AND f.last_at <= ? AND (f.how != 'tool' OR f.times >= ?) ORDER BY f.last_at, f.seq LIMIT ?", before.UTC().Format(stamp), toolFails, most)
}

// Found keeps what a look came to. A thing that happened again meanwhile is
// left to be looked at again.
func Found(ctx context.Context, s *tenant.Store, t Thing, state, cause, says string, fix Fix) error {
	raw, err := json.Marshal(fix)
	if err != nil {
		return err
	}
	_, err = s.DB().ExecContext(ctx, "UPDATE fixes SET state = ?, cause = ?, says = ?, fix = ? WHERE id = ? AND state = 'new' AND times = ?", state, cause, line(says, maxLine), string(raw), t.ID, t.Times)
	return err
}

// Tried counts a look that came to nothing, and ends it after most of them.
func Tried(ctx context.Context, s *tenant.Store, t Thing, most int, says string) error {
	_, err := s.DB().ExecContext(ctx, `UPDATE fixes SET tries = tries + 1, state = CASE WHEN tries + 1 >= ? THEN 'looked' ELSE state END,
		cause = CASE WHEN tries + 1 >= ? THEN 'none' ELSE cause END, says = CASE WHEN tries + 1 >= ? THEN ? ELSE says END WHERE id = ? AND state = 'new'`, most, most, most, says, t.ID)
	return err
}

// Again has a thing looked at once more. One that waits for an answer, or is
// fixed, is left.
func Again(ctx context.Context, s *tenant.Store, id string) error {
	res, err := s.DB().ExecContext(ctx, "UPDATE fixes SET state = 'new', tries = 0 WHERE id = ? AND state IN ('new', 'looked')", id)
	return one(res, err, ErrNotAsked)
}

// Proposals counts what waits for a yes.
func Proposals(ctx context.Context, s *tenant.Store) (n int, err error) {
	err = s.DB().QueryRowContext(ctx, "SELECT count(*) FROM fixes WHERE state = 'proposed'").Scan(&n)
	return n, err
}

// Answered ends a proposal with the person's answer. Only one that waits for
// it is ended.
func Answered(ctx context.Context, s *tenant.Store, id, state string, now time.Time) error {
	res, err := s.DB().ExecContext(ctx, "UPDATE fixes SET state = ?, answered_at = ? WHERE id = ? AND state = 'proposed'", state, now.UTC().Format(stamp), id)
	return one(res, err, ErrNotAsked)
}

// Reopen puts a fix back to waiting for its answer: applying it failed.
func Reopen(ctx context.Context, s *tenant.Store, id string) error {
	_, err := s.DB().ExecContext(ctx, "UPDATE fixes SET state = 'proposed', answered_at = '' WHERE id = ? AND state = 'fixed'", id)
	return err
}

// Remove takes a thing off the list, and its case with it.
func Remove(ctx context.Context, s *tenant.Store, id string) error {
	res, err := s.DB().ExecContext(ctx, "DELETE FROM fixes WHERE id = ?", id)
	return one(res, err, ErrNotFound)
}

func one(res sql.Result, err, none error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, none)
	}
	return nil
}

// Case is a saved situation with what must happen in it.
type Case struct {
	ID    string `json:"id"`
	FixID string `json:"fix_id"`
	// Skill names the skill it holds.
	Skill string `json:"skill"`
	Said  string `json:"said"`
	Must  Must   `json:"must"`
	// Says is Must in words.
	Says string `json:"says"`
	// OK says it passed when it last ran, at Ran.
	OK  bool       `json:"ok"`
	Ran *time.Time `json:"ran,omitempty"`

	RanWith string `json:"-"`
	ChatID  string `json:"-"`
	TurnID  string `json:"-"`
}

// Keep adds the case of a fix that was said yes to. It passed with the words
// ranWith names.
func Keep(ctx context.Context, s *tenant.Store, fixID, skill, said string, must Must, ranWith string, now time.Time) error {
	id, err := newID()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(must)
	if err != nil {
		return err
	}
	at := now.UTC().Format(stamp)
	_, err = s.DB().ExecContext(ctx, "INSERT INTO fix_cases(id, fix_id, skill, said, must, ran_with, created_at, ran_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)", id, fixID, skill, said, string(raw), ranWith, at, at)
	return err
}

// Cases returns the cases, the newest first; those of one skill when it is
// named.
func Cases(ctx context.Context, s *tenant.Store, skill string) ([]Case, error) {
	rows, err := s.DB().QueryContext(ctx, `SELECT k.id, k.fix_id, k.skill, k.said, k.must, k.ok, k.ran_at, k.ran_with, f.chat_id, f.turn_id FROM fix_cases k JOIN fixes f ON f.id = k.fix_id
		WHERE ?1 = '' OR k.skill = ?1 ORDER BY k.seq DESC`, skill)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Case{}
	for rows.Next() {
		var c Case
		var must, ran string
		if err := rows.Scan(&c.ID, &c.FixID, &c.Skill, &c.Said, &must, &c.OK, &ran, &c.RanWith, &c.ChatID, &c.TurnID); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(must), &c.Must); err != nil {
			return nil, err
		}
		c.Says = c.Must.Words()
		if at, err := time.Parse(stamp, ran); err == nil {
			c.Ran = &at
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Ran keeps how a case came out.
func Ran(ctx context.Context, s *tenant.Store, id string, ok bool, with string, now time.Time) error {
	_, err := s.DB().ExecContext(ctx, "UPDATE fix_cases SET ok = ?, ran_with = ?, ran_at = ? WHERE id = ?", ok, with, now.UTC().Format(stamp), id)
	return err
}
