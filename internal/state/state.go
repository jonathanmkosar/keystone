// Package state is what Keystone thinks a person is doing (P22-07, step 1d
// of docs/plan/SPEC-version-five.md): their goals, and the promises they
// made or were made. Each is a row the person can see, correct, confirm,
// mark done or drop. A model finds them in chats, and later in mail; the
// person adds them by hand. Nothing here is put into a chat.
//
// The rows are in the person's second file, watch.db. The package reads no
// setting and asks no model. docs/architecture/brief.md describes it.
package state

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
	"unicode/utf8"

	"keystone/internal/tenant"
)

// The kinds of row.
const (
	KindGoal    = "goal"
	KindPromise = "promise"
)

// Who owes a promise.
const (
	OwesMe   = "me"
	OwesThem = "them"
)

// How a row stands.
const (
	Open    = "open"
	Done    = "done"
	Dropped = "dropped"
)

// Where a row came from.
const (
	FromHand     = "hand"
	FromChat     = "chat"
	FromMail     = "mail"
	FromCalendar = "calendar"
)

const (
	maxWords = 400
	maxWho   = 120
	day      = "2006-01-02"
	stamp    = "2006-01-02T15:04:05.000Z"
)

var (
	// ErrNotFound says the person has no such row.
	ErrNotFound = errors.New("there is no such goal or promise")
	// ErrInvalid says a row cannot be kept as it was given. The words after
	// it are for the person.
	ErrInvalid = errors.New("it was not saved")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// Item is one goal or promise.
type Item struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Words string `json:"words"`
	// Who is the other person of a promise, when known.
	Who string `json:"who,omitempty"`
	// Owes is me when the person owes it, and them when it is owed to them.
	Owes string `json:"owes,omitempty"`
	// Due is the day, YYYY-MM-DD, and DueWords the words it was worked out
	// from, which may name a day Keystone could not work out.
	Due      string `json:"due,omitempty"`
	DueWords string `json:"due_words,omitempty"`
	Status   string `json:"status"`
	// Source is hand, chat, mail or calendar, and SourceID what in it.
	Source   string `json:"source"`
	SourceID string `json:"source_id,omitempty"`
	// ChatID is the chat a row from a chat was heard in.
	ChatID string `json:"chat_id,omitempty"`
	// Stated is false for one a model worked out and nobody said outright.
	Stated bool `json:"stated"`
	// Confirmed says the person has said it is right.
	Confirmed bool `json:"confirmed"`
	// Sensitive says it came from content only the person's own or trusted
	// models may read.
	Sensitive bool       `json:"sensitive"`
	Created   time.Time  `json:"created"`
	Changed   time.Time  `json:"changed"`
	Closed    *time.Time `json:"closed,omitempty"`
}

// New is a row to be kept.
type New struct {
	Kind, Words, Who, Owes string
	Due, DueWords          string
	Source, SourceID       string
	Stated, Confirmed      bool
	Sensitive              bool
}

// Change is what a person changes of a row. A nil field stays.
type Change struct {
	Words     *string `json:"words,omitempty"`
	Who       *string `json:"who,omitempty"`
	Owes      *string `json:"owes,omitempty"`
	Due       *string `json:"due,omitempty"`
	Status    *string `json:"status,omitempty"`
	Confirmed *bool   `json:"confirmed,omitempty"`
}

func plain(s string) string { return strings.Join(strings.Fields(s), " ") }

func (n *New) clean() error {
	n.Words, n.Who, n.DueWords = plain(n.Words), plain(n.Who), plain(n.DueWords)
	switch {
	case n.Kind != KindGoal && n.Kind != KindPromise:
		return invalid("it is a goal or a promise")
	case n.Words == "":
		return invalid("say what it is")
	case utf8.RuneCountInString(n.Words) > maxWords:
		return invalid("it is longer than %d characters", maxWords)
	case utf8.RuneCountInString(n.Who) > maxWho || utf8.RuneCountInString(n.DueWords) > maxWho:
		return invalid("a name or a time is longer than %d characters", maxWho)
	}
	if n.Kind == KindGoal {
		n.Who, n.Owes = "", ""
	} else if n.Owes != OwesMe && n.Owes != OwesThem {
		return invalid("say whether you owe it or it is owed to you")
	}
	return checkDay(n.Due)
}

func checkDay(d string) error {
	if d == "" {
		return nil
	}
	if _, err := time.Parse(day, d); err != nil {
		return invalid("%q is not a day", d)
	}
	return nil
}

// Add keeps a new row, unless the person has one that says the same, open or
// closed: a promise that was dropped or done is not raised again by a model.
// A row the person types is always kept, unless the same is open. added is
// false when nothing was kept, and the row is then the one that was there.
func Add(ctx context.Context, s *tenant.Store, n New, now time.Time) (it Item, added bool, err error) {
	if err := n.clean(); err != nil {
		return Item{}, false, err
	}
	db, err := s.Watch()
	if err != nil {
		return Item{}, false, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, false, err
	}
	defer tx.Rollback()
	have, err := read(ctx, tx, "WHERE kind = ?", n.Kind)
	if err != nil {
		return Item{}, false, err
	}
	for _, h := range have {
		if n.Source == FromHand && h.Status != Open {
			continue
		}
		if same(h, n) {
			return h, false, nil
		}
	}
	var raw [8]byte
	rand.Read(raw[:])
	at := now.UTC().Format(stamp)
	id := hex.EncodeToString(raw[:])
	if _, err := tx.ExecContext(ctx, `INSERT INTO state_items(id, kind, words, who, owes, due, due_words, source, source_id, stated, confirmed, sensitive, created_at, changed_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, n.Kind, n.Words, n.Who, n.Owes, n.Due, n.DueWords, n.Source, n.SourceID, n.Stated, n.Confirmed, n.Sensitive, at, at); err != nil {
		return Item{}, false, err
	}
	got, err := read(ctx, tx, "WHERE id = ?", id)
	if err != nil {
		return Item{}, false, err
	}
	return got[0], true, tx.Commit()
}

// same reports whether a row says what a new one does. Two that are owed
// the other way about, are to other people, or fall on other days are not.
// Otherwise most of their words must be the same, since a model rarely puts
// one promise the same way twice.
func same(h Item, n New) bool {
	if h.Owes != n.Owes || h.Who != "" && n.Who != "" && !sameName(h.Who, n.Who) || h.Due != "" && n.Due != "" && h.Due != n.Due {
		return false
	}
	a, b := wordsOf(h.Words), wordsOf(n.Words)
	both := 0
	for w := range a {
		if b[w] {
			both++
		}
	}
	all := len(a) + len(b) - both
	return all == 0 || float64(both)/float64(all) >= 0.6
}

func sameName(a, b string) bool {
	x, y := wordsOf(a), wordsOf(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	for w := range x {
		if !y[w] {
			return false
		}
	}
	return true
}

// small are the words that say nothing about which promise it is.
var small = map[string]bool{"a": true, "an": true, "the": true, "to": true, "of": true, "for": true, "by": true, "on": true, "in": true, "my": true, "your": true, "their": true, "his": true, "her": true, "i": true, "will": true, "and": true}

func wordsOf(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if !small[w] {
			out[w] = true
		}
	}
	return out
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

func read(ctx context.Context, q querier, where string, args ...any) ([]Item, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, kind, words, who, owes, due, due_words, status, source, source_id, stated, confirmed, sensitive, created_at, changed_at, closed_at
		FROM state_items `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var created, changed, closed string
		if err := rows.Scan(&it.ID, &it.Kind, &it.Words, &it.Who, &it.Owes, &it.Due, &it.DueWords, &it.Status, &it.Source, &it.SourceID,
			&it.Stated, &it.Confirmed, &it.Sensitive, &created, &changed, &closed); err != nil {
			return nil, err
		}
		it.ChatID = ChatOf(it.Source, it.SourceID)
		it.Created, _ = time.Parse(stamp, created)
		it.Changed, _ = time.Parse(stamp, changed)
		if t, err := time.Parse(stamp, closed); err == nil {
			it.Closed = &t
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ChatOf is the chat a row was heard in, or empty for one from elsewhere.
func ChatOf(source, sourceID string) string {
	if source != FromChat {
		return ""
	}
	chatID, _, _ := strings.Cut(sourceID, "/")
	return chatID
}

// List returns the person's rows: the open ones by day, those with none
// last, or the closed ones, the newest closed first, up to most of them.
func List(ctx context.Context, s *tenant.Store, open bool, most int) ([]Item, error) {
	db, err := s.Watch()
	if err != nil {
		return nil, err
	}
	if open {
		return read(ctx, db, "WHERE status = 'open' ORDER BY due = '', due, created_at DESC, id LIMIT ?", most)
	}
	return read(ctx, db, "WHERE status <> 'open' ORDER BY closed_at DESC, id LIMIT ?", most)
}

// Get returns one of the person's rows.
func Get(ctx context.Context, s *tenant.Store, id string) (Item, error) {
	db, err := s.Watch()
	if err != nil {
		return Item{}, err
	}
	got, err := read(ctx, db, "WHERE id = ?", id)
	if err == nil && len(got) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Item{}, err
	}
	return got[0], nil
}

// Update changes a row as the person says, and returns it as it is then. A
// person who corrects a row has confirmed it.
func Update(ctx context.Context, s *tenant.Store, id string, c Change, now time.Time) (Item, error) {
	db, err := s.Watch()
	if err != nil {
		return Item{}, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	got, err := read(ctx, tx, "WHERE id = ?", id)
	if err != nil {
		return Item{}, err
	}
	if len(got) == 0 {
		return Item{}, ErrNotFound
	}
	it := got[0]
	n := New{Kind: it.Kind, Words: it.Words, Who: it.Who, Owes: it.Owes, Due: it.Due, DueWords: it.DueWords}
	for from, to := range map[*string]*string{c.Words: &n.Words, c.Who: &n.Who, c.Owes: &n.Owes} {
		if from != nil {
			*to = *from
			it.Confirmed = true
		}
	}
	if c.Due != nil {
		n.Due, n.DueWords, it.Confirmed = strings.TrimSpace(*c.Due), "", true
	}
	if c.Confirmed != nil {
		it.Confirmed = *c.Confirmed
	}
	if err := n.clean(); err != nil {
		return Item{}, err
	}
	at := now.UTC().Format(stamp)
	closed := ""
	if it.Closed != nil {
		closed = it.Closed.Format(stamp)
	}
	if c.Status != nil && *c.Status != it.Status {
		switch *c.Status {
		case Open:
			closed = ""
		case Done, Dropped:
			closed = at
		default:
			return Item{}, invalid("it is open, done or dropped")
		}
		it.Status = *c.Status
	}
	if _, err := tx.ExecContext(ctx, `UPDATE state_items SET words = ?, who = ?, owes = ?, due = ?, due_words = ?, status = ?, confirmed = ?, changed_at = ?, closed_at = ? WHERE id = ?`,
		n.Words, n.Who, n.Owes, n.Due, n.DueWords, it.Status, it.Confirmed, at, closed, id); err != nil {
		return Item{}, err
	}
	if got, err = read(ctx, tx, "WHERE id = ?", id); err != nil {
		return Item{}, err
	}
	return got[0], tx.Commit()
}
