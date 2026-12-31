package skills

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"keystone/internal/seam"
	"keystone/internal/tenant"
)

// A job the person asks for again becomes a skill they are offered (P26-03,
// decision 1128). Code finds requests that are alike, a private model says
// whether they are one job and writes it up, and nothing is kept until the
// person says yes.
//
// What the model is given is what the person typed and the names of the
// tools that were used. It is never given what a tool returned or what the
// assistant wrote: a skill is followed as the person's own words, so none of
// it may come from a page or a mail.

// How an offer stands.
const (
	OfferNone     = "none"
	OfferWaits    = "offered"
	OfferSaved    = "saved"
	OfferDeclined = "declined"
)

// ErrAnswered says an offer no longer waits for an answer.
var ErrAnswered = errors.New("that skill was answered already")

// Asked is one time the person asked for a job.
type Asked struct {
	ChatID string    `json:"chat_id"`
	TurnID string    `json:"turn_id"`
	Said   string    `json:"said"`
	At     time.Time `json:"at"`
	// Tools are the names of those used for it, in order, and After is what
	// the person wrote next in the chat: often what they wanted changed.
	Tools []string `json:"-"`
	After []string `json:"-"`
}

// Offer is a skill written from a job the person asked for more than once.
type Offer struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	When         string    `json:"when"`
	Instructions string    `json:"instructions"`
	Asked        []Asked   `json:"asked"`
	State        string    `json:"state"`
	Created      time.Time `json:"created"`
}

// small are words that say nothing of what a job is.
var small = strings.Fields(`a about all also an and any are as at be been but by can could do does did for from get give go had has have hello help
	her here hey hi him his how i if in into is it its just let like make may me more my need now of on one or our out over please put
	she should so some tell than thank thanks that the their them then there these they this those to today tomorrow up us want was we
	week were what when where which who will with would yesterday you your monday tuesday wednesday thursday friday saturday sunday`)

// content returns the words that say what a request is about, each once and
// cut to its stem. Numbers and days are what changes from one time to the
// next, so they are left out.
func content(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if len([]rune(w)) < 2 || slices.Contains(small, w) {
			continue
		}
		for _, end := range []string{"ing", "ies", "ed", "es", "s", "ly", "y"} {
			if cut := strings.TrimSuffix(w, end); cut != w && len([]rune(cut)) >= 3 {
				w = cut
				break
			}
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// shared is the part of the shorter list that the two have in common.
func shared(a, b []string) (n int, part float64) {
	for _, w := range a {
		if slices.Contains(b, w) {
			n++
		}
	}
	if least := min(len(a), len(b)); least > 0 {
		part = float64(n) / float64(least)
	}
	return n, part
}

// apart is how long two requests in one chat must be from each other to be
// two times a job was asked for, and not one.
const apart = 12 * time.Hour

// Alike says whether two requests may be the same job, for a model to judge:
// they share much of their words, or a word and the tools they were done
// with. It is wide on purpose, since nothing is offered on its answer alone.
func Alike(a, b Asked) bool {
	if a.TurnID == b.TurnID || a.ChatID == b.ChatID && a.At.Sub(b.At).Abs() < apart {
		return false
	}
	n, part := shared(content(a.Said), content(b.Said))
	if n >= 2 && part >= 0.4 || n == 1 && part == 1 {
		return true
	}
	uniq := func(list []string) []string {
		list = slices.Clone(list)
		slices.Sort(list)
		return slices.Compact(list)
	}
	t, tools := shared(uniq(a.Tools), uniq(b.Tools))
	return n >= 1 && t >= 2 && tools >= 0.75
}

// IsJob says whether a request is work that could be written down: something
// was done for it, or it says more than a word or two of what is wanted.
func IsJob(a Asked) bool {
	n := len(content(a.Said))
	return n >= 1 && len(a.Tools) > 0 || n >= 3
}

const maxSaid = 4000

func cut(s string) string {
	if r := []rune(s); len(r) > maxSaid {
		return string(r[:maxSaid]) + "…"
	}
	return s
}

// OfferRequest is the one call that judges requests that look alike, the
// newest first. have are the skills there are.
func OfferRequest(instruction string, maxOutput int, asked []Asked, have []Skill) (seam.Request, error) {
	type one struct {
		N     int      `json:"n"`
		On    string   `json:"on"`
		Said  string   `json:"person_asked"`
		After []string `json:"person_wrote_next,omitempty"`
		Tools []string `json:"tools_used,omitempty"`
	}
	type known struct {
		Name string `json:"name"`
		When string `json:"when"`
	}
	in := struct {
		Requests []one   `json:"requests"`
		Skills   []known `json:"skills_there_are,omitempty"`
	}{}
	for i, a := range asked {
		x := one{N: i + 1, On: a.At.Format("2006-01-02"), Said: cut(a.Said), Tools: a.Tools}
		for _, s := range a.After {
			x.After = append(x.After, cut(s))
		}
		in.Requests = append(in.Requests, x)
	}
	for _, k := range have {
		in.Skills = append(in.Skills, known{k.Name, k.When})
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return seam.Request{}, err
	}
	return seam.Request{
		System:          []seam.Block{{Type: seam.BlockText, Text: instruction}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: string(raw)}}}},
		MaxOutputTokens: maxOutput, NoThinking: true,
	}, nil
}

// ReadOffer reads the answer: which of the requests are the newest one's
// job, and the skill. It returns nothing when they are not one job, or fewer
// than least of them are.
func ReadOffer(text string, asked []Asked, least int) (Draft, []Asked, error) {
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if from < 0 || to < from {
		return Draft{}, nil, errors.New("the answer does not read")
	}
	var a struct {
		Same         []int  `json:"same"`
		Name         string `json:"name"`
		When         string `json:"when"`
		Instructions string `json:"instructions"`
	}
	if err := json.Unmarshal([]byte(text[from:to+1]), &a); err != nil {
		return Draft{}, nil, fmt.Errorf("the answer does not read: %w", err)
	}
	var out []Asked
	for i, x := range asked {
		if i == 0 || slices.Contains(a.Same, i+1) { // the first is the one asked about
			out = append(out, x)
		}
	}
	if len(a.Same) == 0 || len(out) < least {
		return Draft{}, nil, nil
	}
	return Draft{Name: a.Name, When: a.When, Instructions: a.Instructions}, out, nil
}

// NoteLooked keeps what came of looking at a turn: a skill to offer, or with
// no requests nothing. A turn that was looked at already is left as it is.
func NoteLooked(ctx context.Context, s *tenant.Store, newest Asked, d Draft, asked []Asked) error {
	state := OfferWaits
	if len(asked) == 0 {
		state, d, asked = OfferNone, Draft{}, []Asked{}
	}
	raw, err := json.Marshal(asked)
	if err != nil {
		return err
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	_, err = s.DB().ExecContext(ctx, `INSERT INTO skill_offers(id, chat_id, turn_id, state, asked, name, when_used, instructions, created_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(turn_id) DO NOTHING`,
		hex.EncodeToString(id[:]), newest.ChatID, newest.TurnID, state, string(raw), d.Name, d.When, d.Instructions, stamp())
	return err
}

// Offers returns the offers in a state, newest first, or with none given
// every one there was.
func Offers(ctx context.Context, s *tenant.Store, state string) ([]Offer, error) {
	rows, err := s.DB().QueryContext(ctx, `SELECT id, name, when_used, instructions, asked, state, created_at FROM skill_offers
		WHERE state <> 'none' AND (?1 = '' OR state = ?1) ORDER BY seq DESC`, state)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Offer{}
	for rows.Next() {
		o, err := scanOffer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func scanOffer(row interface{ Scan(...any) error }) (Offer, error) {
	var o Offer
	var asked, created string
	if err := row.Scan(&o.ID, &o.Name, &o.When, &o.Instructions, &asked, &o.State, &created); err != nil {
		return o, err
	}
	if err := json.Unmarshal([]byte(asked), &o.Asked); err != nil {
		return o, fmt.Errorf("skill offer %s: %w", o.ID, err)
	}
	var err error
	o.Created, err = time.Parse(timeLayout, created)
	return o, err
}

// GetOffer returns one offer.
func GetOffer(ctx context.Context, s *tenant.Store, id string) (Offer, error) {
	o, err := scanOffer(s.DB().QueryRowContext(ctx, "SELECT id, name, when_used, instructions, asked, state, created_at FROM skill_offers WHERE id = ? AND state <> 'none'", id))
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// AnswerOffer moves an offer from one state to another, once.
func AnswerOffer(ctx context.Context, s *tenant.Store, id, from, to string) error {
	res, err := s.DB().ExecContext(ctx, "UPDATE skill_offers SET state = ?, answered_at = ? WHERE id = ? AND state = ?", to, stamp(), id, from)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	return ErrAnswered
}
