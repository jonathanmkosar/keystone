package api

import (
	"errors"
	"slices"
	"strings"

	"keystone/internal/audit"
	"keystone/internal/seam"
)

// The server's log carries no person's content (P15-05, decision 1058). A
// provider that refuses a call may repeat what it was sent, so its words are
// a person's words. They are kept in that person's own audit log, and no
// line of the server's log repeats them: a line says which kind of failure
// it was instead. The log itself holds this, so a part that prints an error
// does not have to know where its words came from.

// withheld is one thing a provider said, and what a line says in its place.
type withheld struct{ words, instead string }

const (
	// saidKept is how many of the latest are kept to look for. A failure is
	// logged right after it is made, so a few would do.
	saidKept = 64
	// saidShortest is the fewest characters looked for: fewer hold nothing
	// of a person's and would be cut out of other words.
	saidShortest = 4
)

func oneLine(text string) string { return strings.ReplaceAll(text, "\n", " ") }

// asWithheld is a provider's words as a line would hold them. A refusal of
// Keystone's own, at a spending limit, is nobody's words and is left as it
// is.
func asWithheld(kind seam.ErrorKind, message string) (withheld, bool) {
	words := strings.TrimSpace(audit.Scrub(oneLine(message)))
	if kind == seam.ErrSpendCap || len(words) < saidShortest {
		return withheld{}, false
	}
	return withheld{words: words, instead: "(" + string(kind) + "; what the provider said is in the person's own audit log)"}, true
}

// Withhold tells the log what a provider said when a call failed, so that no
// later line repeats it. The caller passes the message as it will be shown.
func (l *Log) Withhold(kind seam.ErrorKind, message string) {
	if l == nil {
		return
	}
	w, ok := asWithheld(kind, message)
	if !ok {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.said = slices.DeleteFunc(l.said, func(have withheld) bool { return have.words == w.words })
	if l.said = append(l.said, w); len(l.said) > saidKept {
		l.said = l.said[len(l.said)-saidKept:]
	}
}

// cut takes what providers said out of a line: what the log was told of, and
// what an error among the line's own arguments carries.
func (l *Log) cut(text string, args []any) string {
	l.mu.Lock()
	all := slices.Clone(l.said)
	l.mu.Unlock()
	for _, arg := range args {
		var failed *seam.Error
		if err, ok := arg.(error); ok && errors.As(err, &failed) && failed != nil {
			if w, ok := asWithheld(failed.Kind, failed.Message); ok {
				all = append(all, w)
			}
		}
	}
	// Longest first, so one message inside another leaves nothing behind.
	slices.SortStableFunc(all, func(a, b withheld) int { return len(b.words) - len(a.words) })
	for _, w := range all {
		text = strings.ReplaceAll(text, w.words, w.instead)
	}
	return text
}
