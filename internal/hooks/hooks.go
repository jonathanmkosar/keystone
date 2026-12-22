// Package hooks keeps a person's hooks (phase 26, decision 1097): their own
// checks around a tool call. A hook looks at the tool, the words of the
// call and the time of day. Before a call it can stop it or add a note to
// what the model reads; after one it can add a note. It can never allow a
// call: nothing here gives an approval, and the caller asks it only about a
// call the rules already let run or ask.
//
// A hook is plain values and no code, so it needs no sandbox (decision
// 1097 says why that is enough for now).
//
// The package gives fixed rule 1 its answer for hooks: every function takes
// one tenant's store and has no way to name another. It reads no setting;
// the caller passes plain values in. docs/architecture/hooks.md describes
// it.
package hooks

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"keystone/internal/tenant"
)

// When a hook looks.
const (
	Before = "before"
	After  = "after"
)

// What a hook does.
const (
	Stop = "stop"
	Note = "note"
)

// Who wrote a hook.
const (
	ByPerson = "person"
	// ByAgent is a hook the agent wrote and the person approved.
	ByAgent = "agent"
)

var (
	// ErrNotFound says the person has no such hook.
	ErrNotFound = errors.New("no such hook")
	// ErrInvalid says a hook cannot be kept as it was given. The error's
	// words say why, for a person.
	ErrInvalid = errors.New("the hook was not saved")
	// ErrFull says the person has as many hooks as they may.
	ErrFull = errors.New("there are as many hooks as there may be")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// Rule is what a hook looks for and does.
type Rule struct {
	Name string `json:"name"`
	// Moment is before or after.
	Moment string `json:"moment"`
	// Tool is a tool's name, or a pattern with * in it: gmail_* is every
	// Gmail tool, and * is every tool.
	Tool string `json:"tool"`
	// Words are looked for in the call, and after it in the result too, in
	// any letter case. One of them is enough. None means any call.
	Words []string `json:"words"`
	// From and To are times of day, as 21:00, in the person's time zone.
	// From after To goes past midnight. Both empty means any time.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Does is stop or note. After a call there is only note.
	Does string `json:"does"`
	// Say is the note, or why the call was stopped. The model reads it.
	Say string `json:"say,omitempty"`
}

// Hook is one hook as it is kept.
type Hook struct {
	ID string `json:"id"`
	Rule
	On bool `json:"on"`
	// MadeBy is person, or agent for one the agent wrote and the person
	// approved.
	MadeBy  string    `json:"made_by"`
	Created time.Time `json:"created"`
	Changed time.Time `json:"changed"`
	// Runs is how many calls it stopped or noted, and Last the newest.
	Runs int  `json:"runs"`
	Last *Run `json:"last,omitempty"`
}

// Run is one time a hook stopped a call or noted one.
type Run struct {
	// Did is stop or note.
	Did    string    `json:"did"`
	Tool   string    `json:"tool"`
	ChatID string    `json:"chat_id"`
	At     time.Time `json:"at"`
}

// Limits are how much a person may keep. The caller reads them from
// settings.
type Limits struct {
	Most        int `json:"most"`
	SayMaxChars int `json:"say_max_chars"`
}

const (
	nameMost  = 80
	wordsMost = 50
	wordMost  = 200
)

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

var toolShape = regexp.MustCompile(`^[a-z0-9_*]{1,64}$`)

// clock reads a time of day, as 9:05 or 21:00, in minutes.
func clock(s string) (minutes int, ok bool) {
	at, err := time.Parse("15:04", s)
	if err != nil {
		return 0, false
	}
	return at.Hour()*60 + at.Minute(), true
}

// Clean makes a rule one that can be kept, or says why it cannot.
func Clean(r Rule, l Limits) (Rule, error) {
	r.Name, r.Say = line(r.Name), line(r.Say)
	r.Tool = strings.ToLower(strings.TrimSpace(r.Tool))
	r.From, r.To = strings.TrimSpace(r.From), strings.TrimSpace(r.To)
	var words []string
	for _, w := range r.Words {
		if w = line(w); w != "" {
			words = append(words, w)
		}
	}
	r.Words = words
	switch {
	case r.Name == "":
		return r, invalid("a hook needs a name")
	case len([]rune(r.Name)) > nameMost:
		return r, invalid("its name may be %d characters", nameMost)
	case r.Moment != Before && r.Moment != After:
		return r, invalid("it looks before a call or after it")
	case !toolShape.MatchString(r.Tool):
		return r, invalid("its tool is a tool's name, or a pattern such as gmail_* or *")
	case r.Does != Stop && r.Does != Note:
		return r, invalid("it stops a call or adds a note")
	case r.Does == Stop && r.Moment == After:
		return r, invalid("a call that has run cannot be stopped: a hook after a call adds a note")
	case r.Does == Note && r.Say == "":
		return r, invalid("a note needs its words")
	case len([]rune(r.Say)) > l.SayMaxChars:
		return r, invalid("its words may be %d characters", l.SayMaxChars)
	case len(r.Words) > wordsMost:
		return r, invalid("it may look for %d words or phrases", wordsMost)
	case (r.From == "") != (r.To == ""):
		return r, invalid("give both times, or neither")
	}
	for _, w := range r.Words {
		if len([]rune(w)) > wordMost {
			return r, invalid("a phrase it looks for may be %d characters", wordMost)
		}
	}
	if r.From != "" {
		from, ok1 := clock(r.From)
		to, ok2 := clock(r.To)
		if !ok1 || !ok2 {
			return r, invalid("a time is written as 21:00")
		}
		if from == to {
			return r, invalid("its two times are the same")
		}
		r.From, r.To = fmt.Sprintf("%02d:%02d", from/60, from%60), fmt.Sprintf("%02d:%02d", to/60, to%60)
	}
	return r, nil
}

// Sentence says what a rule does, for a person.
func (r Rule) Sentence() string {
	what := "any tool"
	if r.Tool != "*" {
		what = r.Tool
	}
	var b strings.Builder
	if r.Does == Stop {
		fmt.Fprintf(&b, "Stops %s", what)
	} else {
		fmt.Fprintf(&b, "Adds a note %s %s", r.Moment, what)
	}
	if len(r.Words) > 0 {
		quoted := make([]string, len(r.Words))
		for i, w := range r.Words {
			quoted[i] = "“" + w + "”"
		}
		fmt.Fprintf(&b, " when it holds %s", strings.Join(quoted, " or "))
	}
	if r.From != "" {
		fmt.Fprintf(&b, ", from %s to %s", r.From, r.To)
	}
	return b.String() + "."
}

// Call is one tool call as a hook looks at it.
type Call struct {
	Tool  string
	Input json.RawMessage
	// Result is what came back, for a hook after the call.
	Result string
	// At is now, in the person's time zone.
	At time.Time
}

// Matches says whether a rule is about a call at a moment.
func (r Rule) Matches(moment string, c Call) bool {
	if r.Moment != moment || !glob(r.Tool, c.Tool) || !r.during(c.At) {
		return false
	}
	if len(r.Words) == 0 {
		return true
	}
	hay := []string{fold(plain(c.Input))}
	if moment == After {
		hay = append(hay, fold(c.Result))
	}
	for _, w := range r.Words {
		for _, h := range hay {
			if strings.Contains(h, fold(w)) {
				return true
			}
		}
	}
	return false
}

func (r Rule) during(at time.Time) bool {
	from, ok1 := clock(r.From)
	to, ok2 := clock(r.To)
	if !ok1 || !ok2 {
		return true // no times
	}
	now := at.Hour()*60 + at.Minute()
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}

// fold makes text one that is compared: lower case, with every run of
// spaces and lines one space, and the characters no one can see left out,
// so words broken over a line are still found.
func fold(s string) string { return strings.ToLower(line(s)) }

// plain is every key and value of a call's input as text, so what is
// written \u0040 in the JSON is found as @.
func plain(input json.RawMessage) string {
	var v any
	if json.Unmarshal(input, &v) != nil {
		return string(input)
	}
	var b strings.Builder
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				b.WriteString(k + "\n")
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		case nil:
		default:
			fmt.Fprintf(&b, "%v\n", x)
		}
	}
	walk(v)
	return b.String()
}

// glob matches a name against a pattern whose * is any run of characters.
func glob(pattern, name string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == name
	}
	if !strings.HasPrefix(name, parts[0]) {
		return false
	}
	name = name[len(parts[0]):]
	for _, p := range parts[1 : len(parts)-1] {
		i := strings.Index(name, p)
		if i < 0 {
			return false
		}
		name = name[i+len(p):]
	}
	return strings.HasSuffix(name, parts[len(parts)-1])
}

const columns = `id, name, moment, tool, words, from_time, to_time, does, say, enabled, made_by, created_at, updated_at,
	(SELECT count(*) FROM hook_runs r WHERE r.hook_id = hooks.id)`

func scan(row interface{ Scan(...any) error }) (Hook, error) {
	var h Hook
	var words, created, changed string
	err := row.Scan(&h.ID, &h.Name, &h.Moment, &h.Tool, &words, &h.From, &h.To, &h.Does, &h.Say, &h.On, &h.MadeBy, &created, &changed, &h.Runs)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	h.Words = []string{}
	if words != "" {
		h.Words = strings.Split(words, "\n")
	}
	if h.Created, err = time.Parse(timeLayout, created); err != nil {
		return h, err
	}
	h.Changed, err = time.Parse(timeLayout, changed)
	return h, err
}

// List returns the person's hooks, by name, each with its newest run.
func List(ctx context.Context, s *tenant.Store) ([]Hook, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT "+columns+" FROM hooks ORDER BY name, id")
	if err != nil {
		return nil, err
	}
	out := []Hook{}
	for rows.Next() {
		h, err := scan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := last(ctx, s, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func last(ctx context.Context, s *tenant.Store, h *Hook) error {
	if h.Runs == 0 {
		return nil
	}
	var r Run
	var at string
	err := s.DB().QueryRowContext(ctx, "SELECT did, tool, chat_id, at FROM hook_runs WHERE hook_id = ? ORDER BY seq DESC LIMIT 1", h.ID).Scan(&r.Did, &r.Tool, &r.ChatID, &at)
	if err != nil {
		return err
	}
	if r.At, err = time.Parse(timeLayout, at); err != nil {
		return err
	}
	h.Last = &r
	return nil
}

// On returns the hooks that are on.
func On(ctx context.Context, s *tenant.Store) ([]Hook, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT "+columns+" FROM hooks WHERE enabled = 1 ORDER BY name, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Hook
	for rows.Next() {
		h, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// Get returns one hook.
func Get(ctx context.Context, s *tenant.Store, id string) (Hook, error) {
	h, err := scan(s.DB().QueryRowContext(ctx, "SELECT "+columns+" FROM hooks WHERE id = ?", id))
	if err != nil {
		return h, err
	}
	return h, last(ctx, s, &h)
}

// Named returns one hook by its name, in any letter case.
func Named(ctx context.Context, s *tenant.Store, name string) (Hook, error) {
	return scan(s.DB().QueryRowContext(ctx, "SELECT "+columns+" FROM hooks WHERE name = ?", line(name)))
}

// Add keeps a new hook, on.
func Add(ctx context.Context, s *tenant.Store, l Limits, r Rule, by string) (Hook, error) {
	r, err := Clean(r, l)
	if err != nil {
		return Hook{}, err
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Hook{}, err
	}
	id, at := hex.EncodeToString(raw[:]), stamp()
	tx, err := s.DB().BeginTx(ctx, nil)
	if err != nil {
		return Hook{}, err
	}
	defer tx.Rollback()
	var n, same int
	if err := tx.QueryRowContext(ctx, "SELECT count(*), coalesce(sum(name = ?), 0) FROM hooks", r.Name).Scan(&n, &same); err != nil {
		return Hook{}, err
	}
	if same > 0 {
		return Hook{}, invalid("there is a hook called “%s” already", r.Name)
	}
	if n >= l.Most {
		return Hook{}, fmt.Errorf("%w: %d. Remove one first", ErrFull, l.Most)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO hooks(id, name, moment, tool, words, from_time, to_time, does, say, made_by, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, r.Name, r.Moment, r.Tool, strings.Join(r.Words, "\n"), r.From, r.To, r.Does, r.Say, by, at, at); err != nil {
		return Hook{}, err
	}
	if err := tx.Commit(); err != nil {
		return Hook{}, err
	}
	return Get(ctx, s, id)
}

// Change gives a hook a new rule.
func Change(ctx context.Context, s *tenant.Store, l Limits, id string, r Rule) (Hook, error) {
	r, err := Clean(r, l)
	if err != nil {
		return Hook{}, err
	}
	var other int
	if err := s.DB().QueryRowContext(ctx, "SELECT count(*) FROM hooks WHERE name = ? AND id <> ?", r.Name, id).Scan(&other); err != nil {
		return Hook{}, err
	}
	if other > 0 {
		return Hook{}, invalid("there is a hook called “%s” already", r.Name)
	}
	if _, err := s.DB().ExecContext(ctx, `UPDATE hooks SET name = ?, moment = ?, tool = ?, words = ?, from_time = ?, to_time = ?, does = ?, say = ?, updated_at = ? WHERE id = ?`,
		r.Name, r.Moment, r.Tool, strings.Join(r.Words, "\n"), r.From, r.To, r.Does, r.Say, stamp(), id); err != nil {
		return Hook{}, err
	}
	return Get(ctx, s, id)
}

// Switch turns a hook on or off.
func Switch(ctx context.Context, s *tenant.Store, id string, on bool) (Hook, error) {
	if _, err := s.DB().ExecContext(ctx, "UPDATE hooks SET enabled = ? WHERE id = ?", on, id); err != nil {
		return Hook{}, err
	}
	return Get(ctx, s, id)
}

// Remove deletes a hook. What it did stays in the chats it did it in.
func Remove(ctx context.Context, s *tenant.Store, id string) error {
	res, err := s.DB().ExecContext(ctx, "DELETE FROM hooks WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Noted keeps that a hook stopped a call or noted one.
func Noted(ctx context.Context, s *tenant.Store, h Hook, tool, turnID, chatID, callID string) error {
	_, err := s.DB().ExecContext(ctx, "INSERT INTO hook_runs(hook_id, name, did, tool, turn_id, chat_id, call_id, at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)", h.ID, h.Name, h.Does, tool, turnID, chatID, callID, stamp())
	return err
}
