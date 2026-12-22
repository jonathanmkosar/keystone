// Package skills keeps a person's skills (phase 26, decision 1096):
// instructions for a kind of work the agent does for them, each a name, a
// line that says when it is used, and how the work is done. Every call
// names the skills that are on; the agent loads the one whose work comes
// up, and only then are its instructions sent.
//
// A skill is words. Nothing in one is run, and it changes no rule: what a
// tool needs to run is decided by code a skill never reaches. One the agent
// writes is saved only on the person's answer to its card, when it is new
// and at every change.
//
// The package gives fixed rule 1 its answer for skills: every function
// takes one tenant's store and has no way to name another. It reads no
// setting; the caller passes plain values in.
// docs/architecture/skills.md describes it.
package skills

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"keystone/internal/tenant"
)

// Who wrote a skill.
const (
	ByPerson = "person"
	// ByAgent is a skill the agent wrote and the person approved.
	ByAgent = "agent"
)

var (
	// ErrNotFound says the person has no such skill.
	ErrNotFound = errors.New("no such skill")
	// ErrInvalid says a skill cannot be kept as it was given. The error's
	// words say why, for a person.
	ErrInvalid = errors.New("the skill was not saved")
	// ErrFull says the person has as many skills as they may.
	ErrFull = errors.New("there are as many skills as there may be")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// Skill is one skill.
type Skill struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// When says in a line what work it is for. Every call carries it.
	When string `json:"when"`
	// Instructions are how the work is done. A call carries them once the
	// agent has loaded the skill.
	Instructions string `json:"instructions"`
	On           bool   `json:"on"`
	// Model is the registry name of the model the person wants the work
	// done on, or empty for the chat's own. Only they set it.
	Model string `json:"model,omitempty"`
	// MadeBy is person, or agent for one the agent wrote and the person
	// approved.
	MadeBy  string    `json:"made_by"`
	Created time.Time `json:"created"`
	Changed time.Time `json:"changed"`
	// Loads is how many times it was loaded, and LastLoaded when last.
	Loads      int        `json:"loads"`
	LastLoaded *time.Time `json:"last_loaded,omitempty"`
	// Before is how many earlier versions are kept: Back puts the newest
	// of them back.
	Before int `json:"before"`
}

// Draft is a skill as it is written.
type Draft struct {
	Name         string
	When         string
	Instructions string
}

// Limits are how much a person may keep. The caller reads them from
// settings.
type Limits struct {
	Most                 int `json:"most"`
	NameMaxChars         int `json:"name_max_chars"`
	WhenMaxChars         int `json:"when_max_chars"`
	InstructionsMaxChars int `json:"instructions_max_chars"`
}

// Check says why limits cannot be used.
func (l Limits) Check() error {
	if l.Most < 0 || l.NameMaxChars < 1 || l.WhenMaxChars < 1 || l.InstructionsMaxChars < 1 {
		return errors.New("skills: a limit is less than it may be")
	}
	return nil
}

const timeLayout = "2006-01-02T15:04:05.000Z"

func stamp() string { return time.Now().UTC().Format(timeLayout) }

// line is text on one line, with the characters no one can see taken out.
func line(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Clean makes a draft one that can be kept, or says why it cannot.
func Clean(d Draft, l Limits) (Draft, error) {
	d.Name, d.When = line(d.Name), line(d.When)
	d.Instructions = strings.TrimSpace(strings.ReplaceAll(d.Instructions, "\r\n", "\n"))
	for _, x := range []struct {
		what, text string
		most       int
	}{{"name", d.Name, l.NameMaxChars}, {"line that says when it is used", d.When, l.WhenMaxChars}, {"instructions", d.Instructions, l.InstructionsMaxChars}} {
		n := len([]rune(x.text))
		if n == 0 {
			return d, invalid("a skill needs its %s", x.what)
		}
		if n > x.most {
			return d, invalid("its %s may be %d characters, and this is %d", x.what, x.most, n)
		}
	}
	return d, nil
}

// FromMarkdown reads a SKILL.md: name and description between two lines of
// dashes, and the instructions under them.
func FromMarkdown(text string) (Draft, error) {
	text = strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff"))
	bad := invalid("it does not read as a SKILL.md: it starts with ---, a name: line, a description: line and ---, with the instructions under them")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return Draft{}, bad
	}
	head, body, ok := strings.Cut(rest, "\n---")
	if !ok {
		return Draft{}, bad
	}
	var d Draft
	var into *string
	for _, l := range strings.Split(head, "\n") {
		if strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") {
			if into != nil { // a value that goes on under its key
				*into = strings.TrimSpace(*into + " " + strings.TrimSpace(l))
			}
			continue
		}
		key, value, _ := strings.Cut(l, ":")
		value = strings.TrimSpace(value)
		if value == ">" || value == "|" || value == ">-" || value == "|-" {
			value = ""
		}
		if n := len(value); n > 1 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		into = nil
		switch strings.TrimSpace(key) {
		case "name":
			d.Name, into = value, &d.Name
		case "description":
			d.When, into = value, &d.When
		}
	}
	_, d.Instructions, _ = strings.Cut(body, "\n")
	d.Instructions = strings.TrimSpace(d.Instructions)
	if d.Name == "" || d.When == "" || d.Instructions == "" {
		return Draft{}, bad
	}
	return d, nil
}

const columns = `id, name, used_when, instructions, enabled, model, made_by, created_at, updated_at,
	(SELECT count(*) FROM skill_loads l WHERE l.skill_id = skills.id),
	coalesce((SELECT max(at) FROM skill_loads l WHERE l.skill_id = skills.id), ''),
	(SELECT count(*) FROM skill_versions v WHERE v.skill_id = skills.id)`

func scan(row interface{ Scan(...any) error }) (Skill, error) {
	var k Skill
	var created, changed, loaded string
	err := row.Scan(&k.ID, &k.Name, &k.When, &k.Instructions, &k.On, &k.Model, &k.MadeBy, &created, &changed, &k.Loads, &loaded, &k.Before)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrNotFound
	}
	if err != nil {
		return k, err
	}
	if k.Created, err = time.Parse(timeLayout, created); err != nil {
		return k, err
	}
	if k.Changed, err = time.Parse(timeLayout, changed); err != nil {
		return k, err
	}
	if loaded != "" {
		at, err := time.Parse(timeLayout, loaded)
		if err != nil {
			return k, err
		}
		k.LastLoaded = &at
	}
	return k, nil
}

// List returns the person's skills, by name.
func List(ctx context.Context, s *tenant.Store) ([]Skill, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT "+columns+" FROM skills ORDER BY name, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Skill{}
	for rows.Next() {
		k, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Get returns one skill by its id.
func Get(ctx context.Context, s *tenant.Store, id string) (Skill, error) {
	return scan(s.DB().QueryRowContext(ctx, "SELECT "+columns+" FROM skills WHERE id = ?", id))
}

// Named returns one skill by its name, in any letter case.
func Named(ctx context.Context, s *tenant.Store, name string) (Skill, error) {
	return scan(s.DB().QueryRowContext(ctx, "SELECT "+columns+" FROM skills WHERE name = ?", line(name)))
}

// Add keeps a new skill, on.
func Add(ctx context.Context, s *tenant.Store, l Limits, d Draft, by string) (Skill, error) {
	d, err := Clean(d, l)
	if err != nil {
		return Skill{}, err
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Skill{}, err
	}
	id, at := hex.EncodeToString(raw[:]), stamp()
	err = inTx(ctx, s, func(tx *sql.Tx) error {
		var n, same int
		if err := tx.QueryRowContext(ctx, "SELECT count(*), coalesce(sum(name = ?), 0) FROM skills", d.Name).Scan(&n, &same); err != nil {
			return err
		}
		if same > 0 {
			return invalid("there is a skill called “%s” already", d.Name)
		}
		if n >= l.Most {
			return fmt.Errorf("%w: %d. Remove one first", ErrFull, l.Most)
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO skills(id, name, used_when, instructions, made_by, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?)",
			id, d.Name, d.When, d.Instructions, by, at, at)
		return err
	})
	if err != nil {
		return Skill{}, err
	}
	return Get(ctx, s, id)
}

// Change gives a skill new words, and keeps the ones it had.
func Change(ctx context.Context, s *tenant.Store, l Limits, id string, d Draft) (Skill, error) {
	d, err := Clean(d, l)
	if err != nil {
		return Skill{}, err
	}
	err = inTx(ctx, s, func(tx *sql.Tx) error {
		var other int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM skills WHERE name = ? AND id <> ?", d.Name, id).Scan(&other); err != nil {
			return err
		}
		if other > 0 {
			return invalid("there is a skill called “%s” already", d.Name)
		}
		var old Draft
		if err := tx.QueryRowContext(ctx, "SELECT name, used_when, instructions FROM skills WHERE id = ?", id).Scan(&old.Name, &old.When, &old.Instructions); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if old == d {
			return nil
		}
		return replace(ctx, tx, id, old, d)
	})
	if err != nil {
		return Skill{}, err
	}
	return Get(ctx, s, id)
}

// kept is how many earlier versions of a skill are kept.
const kept = 20

func replace(ctx context.Context, tx *sql.Tx, id string, old, d Draft) error {
	at := stamp()
	if _, err := tx.ExecContext(ctx, "INSERT INTO skill_versions(skill_id, name, used_when, instructions, replaced_at) VALUES(?, ?, ?, ?, ?)", id, old.Name, old.When, old.Instructions, at); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM skill_versions WHERE skill_id = ?1 AND seq NOT IN (SELECT seq FROM skill_versions WHERE skill_id = ?1 ORDER BY seq DESC LIMIT ?2)", id, kept); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE skills SET name = ?, used_when = ?, instructions = ?, updated_at = ? WHERE id = ?", d.Name, d.When, d.Instructions, at, id)
	return err
}

// Back puts back the words a skill had before its last change, and lets go
// of the ones it has now.
func Back(ctx context.Context, s *tenant.Store, id string) (Skill, error) {
	err := inTx(ctx, s, func(tx *sql.Tx) error {
		var seq int64
		var d Draft
		err := tx.QueryRowContext(ctx, "SELECT seq, name, used_when, instructions FROM skill_versions WHERE skill_id = ? ORDER BY seq DESC LIMIT 1", id).Scan(&seq, &d.Name, &d.When, &d.Instructions)
		if errors.Is(err, sql.ErrNoRows) {
			var n int
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM skills WHERE id = ?", id).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return ErrNotFound
			}
			return invalid("it has no earlier version")
		}
		if err != nil {
			return err
		}
		var other int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM skills WHERE name = ? AND id <> ?", d.Name, id).Scan(&other); err != nil {
			return err
		}
		if other > 0 {
			return invalid("there is a skill called “%s” now", d.Name)
		}
		if _, err := tx.ExecContext(ctx, "UPDATE skills SET name = ?, used_when = ?, instructions = ?, updated_at = ? WHERE id = ?", d.Name, d.When, d.Instructions, stamp(), id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM skill_versions WHERE seq = ?", seq)
		return err
	})
	if err != nil {
		return Skill{}, err
	}
	return Get(ctx, s, id)
}

// Switch turns a skill on or off.
func Switch(ctx context.Context, s *tenant.Store, id string, on bool) (Skill, error) {
	if _, err := s.DB().ExecContext(ctx, "UPDATE skills SET enabled = ? WHERE id = ?", on, id); err != nil {
		return Skill{}, err
	}
	return Get(ctx, s, id)
}

// SetModel keeps which model a skill's work is done on, by its registry
// name, or the chat's own when it is empty. The caller knows the registry.
func SetModel(ctx context.Context, s *tenant.Store, id, model string) (Skill, error) {
	if _, err := s.DB().ExecContext(ctx, "UPDATE skills SET model = ? WHERE id = ?", strings.TrimSpace(model), id); err != nil {
		return Skill{}, err
	}
	return Get(ctx, s, id)
}

// ModelFor is the model a turn's work is wanted on: that of the newest
// skill it loaded that names one, and empty when none does.
func ModelFor(ctx context.Context, s *tenant.Store, turnID string) (string, error) {
	var model string
	err := s.DB().QueryRowContext(ctx, `SELECT k.model FROM skill_loads l JOIN skills k ON k.id = l.skill_id
		WHERE l.turn_id = ? AND k.model <> '' ORDER BY l.seq DESC LIMIT 1`, turnID).Scan(&model)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return model, err
}

// Remove deletes a skill and its earlier versions.
func Remove(ctx context.Context, s *tenant.Store, id string) error {
	res, err := s.DB().ExecContext(ctx, "DELETE FROM skills WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Loaded is a skill as a turn loaded it.
type Loaded struct {
	Name         string    `json:"name"`
	Instructions string    `json:"-"`
	TurnID       string    `json:"turn_id"`
	At           time.Time `json:"at"`
}

// NoteLoad keeps that a turn loaded a skill, with its words as they are.
func NoteLoad(ctx context.Context, s *tenant.Store, k Skill, turnID, chatID string) error {
	_, err := s.DB().ExecContext(ctx, "INSERT INTO skill_loads(skill_id, name, instructions, turn_id, chat_id, at) VALUES(?, ?, ?, ?, ?, ?)", k.ID, k.Name, k.Instructions, turnID, chatID, stamp())
	return err
}

// LoadedIn returns the skills a chat's turns loaded, each once with its
// newest words, or one turn's when turnID is not empty.
func LoadedIn(ctx context.Context, s *tenant.Store, chatID, turnID string) ([]Loaded, error) {
	rows, err := s.DB().QueryContext(ctx, `SELECT name, instructions, turn_id, at FROM skill_loads
		WHERE seq IN (SELECT max(seq) FROM skill_loads WHERE chat_id = ?1 AND (?2 = '' OR turn_id = ?2) GROUP BY skill_id) ORDER BY seq`, chatID, turnID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Loaded
	for rows.Next() {
		var l Loaded
		var at string
		if err := rows.Scan(&l.Name, &l.Instructions, &l.TurnID, &at); err != nil {
			return nil, err
		}
		if l.At, err = time.Parse(timeLayout, at); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func inTx(ctx context.Context, s *tenant.Store, f func(tx *sql.Tx) error) error {
	tx, err := s.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
