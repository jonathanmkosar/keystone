// Package undo is the list of what an agent did that changed something,
// each with how to undo it (P23-02, decision 1120).
//
// A tool says, as it runs, what it did and how that is taken back (Can), or
// why it cannot be (Cannot). The turn that ran the tool keeps it (Keep). The
// person's press on Undo runs the way back, once (Undo). Nothing a model
// writes reaches a way back: what it is given is what the tool's own code
// kept.
//
// The rows are in the person's own store and go with their chat.
// docs/architecture/undo.md describes it.
package undo

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"keystone/internal/audit"
	"keystone/internal/tenant"
)

const (
	stamp   = "2006-01-02T15:04:05.000Z"
	maxWhat = 300
)

// Where a thing stands.
const (
	StateCan    = "can"
	StateCannot = "cannot"
	StateUndone = "undone"
)

// ErrNotFound says the person's list has no such thing.
var ErrNotFound = errors.New("there is no such thing on the list")

// ErrCannot says it is not one that can be undone, or is undone already.
var ErrCannot = errors.New("it cannot be undone")

// Refused is a way back's own reason for leaving a thing as it is, in words
// for the person: it was changed since.
type Refused struct{ Why string }

func (r Refused) Error() string { return r.Why }

// Note is what a tool says of what it did.
type Note struct {
	// Did is what was done, in a few words: "Added “Lunch” to your calendar".
	Did string
	// Kind names the way back and Data is what it is given. An empty Kind
	// cannot be undone.
	Kind string
	Data any
	// Says is what a press on Undo does, or why there is none.
	Says string
	// Tells says taking it back reaches other people, so the person is shown
	// Says and asked once more.
	Tells bool
}

type noting struct {
	mu   sync.Mutex
	note *Note
}

type key struct{}

// Listen returns a context in which a tool's Can and Cannot are heard, and
// what was heard once it has run.
func Listen(ctx context.Context) (context.Context, func() (Note, bool)) {
	n := &noting{}
	return context.WithValue(ctx, key{}, n), func() (Note, bool) {
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.note == nil {
			return Note{}, false
		}
		return *n.note, true
	}
}

// Can says what a tool did and how it is taken back. With nobody listening
// it does nothing.
func Can(ctx context.Context, did, kind, says string, data any) {
	Say(ctx, Note{Did: did, Kind: kind, Says: says, Data: data})
}

// Cannot says what a tool did, and why it cannot be taken back.
func Cannot(ctx context.Context, did, why string) { Say(ctx, Note{Did: did, Says: why}) }

// Say says what a tool did, whole.
func Say(ctx context.Context, note Note) {
	if n, ok := ctx.Value(key{}).(*noting); ok {
		n.mu.Lock()
		n.note = &note
		n.mu.Unlock()
	}
}

// Thing is one thing that was done.
type Thing struct {
	ID string `json:"id"`
	// ChatID and ChatTitle are the chat it was done in, and TurnID the
	// reply.
	ChatID    string `json:"chat_id"`
	ChatTitle string `json:"chat_title"`
	TurnID    string `json:"turn_id"`
	Tool      string `json:"tool"`
	// Did is what was done.
	Did string `json:"did"`
	// Times is how often the reply did it, for a tool that says nothing of
	// what it did.
	Times int `json:"times"`
	// State is can, cannot or undone.
	State string `json:"state"`
	// Says is what a press on Undo does, or why it cannot be undone, or
	// what the undo did.
	Says string `json:"says"`
	// Tells says undoing it reaches other people: ask once more, with Says.
	Tells bool `json:"tells"`
	// Quiet says the tool, a connector's, said nothing of what it did, so
	// the row belongs on the whole list and not under the reply.
	Quiet  bool       `json:"quiet"`
	At     time.Time  `json:"at"`
	Undone *time.Time `json:"undone,omitempty"`
}

// Keep puts what a call did on the list.
func Keep(ctx context.Context, s *tenant.Store, chatID, turnID, callID, tool string, n Note, now time.Time) error {
	did := strings.Join(strings.Fields(audit.Scrub(n.Did)), " ")
	if r := []rune(did); len(r) > maxWhat {
		did = string(r[:maxWhat-1]) + "…"
	}
	if did == "" {
		return errors.New("a thing that was done has words")
	}
	state, data := StateCannot, []byte("{}")
	if n.Kind != "" {
		var err error
		if data, err = json.Marshal(n.Data); err != nil {
			return err
		}
		state = StateCan
	}
	raw := make([]byte, 12)
	rand.Read(raw)
	_, err := s.DB().ExecContext(ctx, `INSERT INTO done_things(id, chat_id, turn_id, call_id, tool, did, state, kind, data, says, tells, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"did_"+hex.EncodeToString(raw), chatID, turnID, callID, tool, did, state, n.Kind, string(data), n.Says, n.Tells, now.UTC().Format(stamp))
	return err
}

// noWay is why a tool that says nothing of what it did has no undo.
const noWay = "Keystone knows no way to undo this."

// KeepOther puts a call of a tool that said nothing on the list: a
// connector's. summary is the call for a person. The calls of one tool in one
// reply are one row, counted, or a reply that worked in a browser would fill
// the list.
func KeepOther(ctx context.Context, s *tenant.Store, chatID, turnID, callID, tool, summary string, now time.Time) error {
	res, err := s.DB().ExecContext(ctx, "UPDATE done_things SET times = times + 1 WHERE turn_id = ? AND tool = ? AND state = ? AND says = ?", turnID, tool, StateCannot, noWay)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	return Keep(ctx, s, chatID, turnID, callID, tool, Note{Did: summary, Says: noWay}, now)
}

// Page is one page of the list, the newest first.
type Page struct {
	Things []Thing `json:"things"`
	// Next is what to send as before for the page after this one, or 0.
	Next int64 `json:"next,omitempty"`
}

const columns = "d.seq, d.id, d.chat_id, coalesce(c.title, ''), d.turn_id, d.tool, d.did, d.times, d.state, d.says, d.tells, d.created_at, d.undone_at FROM done_things d LEFT JOIN chats c ON c.id = d.chat_id"

func scan(sc interface{ Scan(...any) error }) (seq int64, t Thing, err error) {
	var at, undone string
	if err = sc.Scan(&seq, &t.ID, &t.ChatID, &t.ChatTitle, &t.TurnID, &t.Tool, &t.Did, &t.Times, &t.State, &t.Says, &t.Tells, &at, &undone); err != nil {
		return
	}
	t.Quiet = t.State == StateCannot && t.Says == noWay
	t.At, _ = time.Parse(stamp, at)
	if undone != "" {
		u, _ := time.Parse(stamp, undone)
		t.Undone = &u
	}
	return
}

// List returns what was done, the newest first: in one chat when chatID is
// set, and before the row before when it is not 0.
func List(ctx context.Context, s *tenant.Store, chatID string, before int64, limit int) (Page, error) {
	where, args := []string{"1 = 1"}, []any{}
	if chatID != "" {
		where, args = append(where, "d.chat_id = ?"), append(args, chatID)
	}
	if before > 0 {
		where, args = append(where, "d.seq < ?"), append(args, before)
	}
	out := Page{Things: []Thing{}}
	rows, err := s.DB().QueryContext(ctx, "SELECT "+columns+" WHERE "+strings.Join(where, " AND ")+" ORDER BY d.seq DESC LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var last int64
	for rows.Next() {
		seq, t, err := scan(rows)
		if err != nil {
			return out, err
		}
		if len(out.Things) == limit {
			out.Next = last
			break
		}
		last = seq
		out.Things = append(out.Things, t)
	}
	return out, rows.Err()
}

// Get returns one thing.
func Get(ctx context.Context, s *tenant.Store, id string) (Thing, error) {
	_, t, err := scan(s.DB().QueryRowContext(ctx, "SELECT "+columns+" WHERE d.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Thing{}, ErrNotFound
	}
	return t, err
}

// Way takes one kind of thing back, from what the tool kept, and says what
// it did.
type Way func(ctx context.Context, s *tenant.Store, data json.RawMessage) (string, error)

// Ways are the ways back Keystone knows, by kind.
type Ways map[string]Way

// Undo takes a thing back, as the person asked on requestID. It is done at
// most once: of two presses at once, one is refused. One that fails leaves
// the thing as it was, to be tried again. It is in the audit log like any
// call that changes something.
func (w Ways) Undo(ctx context.Context, s *tenant.Store, id, requestID, actor string, now time.Time) (Thing, error) {
	t, err := Get(ctx, s, id)
	if err != nil {
		return Thing{}, err
	}
	var kind, data string
	if err := s.DB().QueryRowContext(ctx, "SELECT kind, data FROM done_things WHERE id = ?", id).Scan(&kind, &data); err != nil {
		return Thing{}, err
	}
	way := w[kind]
	if way == nil || t.State != StateCan {
		return Thing{}, ErrCannot
	}
	at := now.UTC().Format(stamp)
	res, err := s.DB().ExecContext(ctx, "UPDATE done_things SET state = ?, undone_at = ? WHERE id = ? AND state = ?", StateUndone, at, id, StateCan)
	if err != nil {
		return Thing{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Thing{}, ErrCannot
	}
	// From here it is finished whatever the caller does, so the row and the
	// world agree.
	ctx = context.WithoutCancel(ctx)
	put := func(state, says, at string) error {
		_, err := s.DB().ExecContext(ctx, "UPDATE done_things SET state = ?, says = ?, undone_at = ? WHERE id = ?", state, says, at, id)
		return err
	}
	entry := audit.Entry{Kind: audit.KindTool, RequestID: requestID, Actor: actor, Action: "undo " + t.Tool, Outcome: audit.OutcomeStarted, Sent: data}
	if _, err := audit.Append(ctx, s, entry); err != nil {
		return Thing{}, errors.Join(fmt.Errorf("it could not be recorded, so it was not undone: %w", err), put(StateCan, t.Says, ""))
	}
	did, failed := way(ctx, s, json.RawMessage(data))
	entry.Sent, entry.Received, entry.Outcome = "", did, audit.OutcomeOK
	if failed != nil {
		entry.Received, entry.Outcome = failed.Error(), audit.OutcomeError
	}
	_, recorded := audit.Append(ctx, s, entry)
	if failed != nil {
		return Thing{}, errors.Join(failed, put(StateCan, t.Says, ""))
	}
	if err := errors.Join(recorded, put(StateUndone, did, at)); err != nil {
		return Thing{}, err
	}
	return Get(ctx, s, id)
}
