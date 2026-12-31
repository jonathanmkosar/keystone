// Package mandate judges with code what code can judge of a tool call and
// the request it is made for (P23-03, decision 1121): who the call reaches
// and whether the person named them, and whether its tool moves money.
//
// A person's request approves what it asks for. Whether a call is part of
// the request is Keystone's review to say (internal/tools/review), and a
// model can be wrong or fooled. What it cannot do is add a person: everyone
// a call names as its receiver must stand in the person's own words, or be
// the person, or be somebody they already write to whose name stands there.
// A case code cannot tell counts as not named, and the call asks.
//
// The package reads no store, no setting and no model. The turn gathers what
// it is given (internal/turn/request.go).
package mandate

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// receivers are the input fields that say who a call goes to, in the tools
// of Keystone and in those of other servers. A field is compared without
// case, and without - and _.
var receivers = map[string]bool{
	"to": true, "cc": true, "bcc": true, "recipient": true, "recipients": true,
	"guest": true, "guests": true, "addguests": true, "removeguests": true,
	"attendee": true, "attendees": true, "invitee": true, "invitees": true, "invite": true,
	"email": true, "emails": true, "emailaddress": true, "emailaddresses": true,
	"phone": true, "phonenumber": true, "phonenumbers": true,
	"user": true, "users": true, "username": true, "sharewith": true, "member": true, "members": true,
}

// Person is somebody the person has written to.
type Person struct{ Name, Email string }

// Words are what the person said, and who they are and write to.
type Words struct {
	// Said is the person's own text: their messages, their task and the
	// skills they approved.
	Said []string
	// Own are the person's own addresses.
	Own []string
	// Known are the people they have written to.
	Known []Person
}

var addressShape = regexp.MustCompile(`[A-Za-z0-9.!#$%&'*+/=?^_{|}~-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+`)

// Reaches returns everyone a call's input names as its receiver, at any
// depth: each address, and each value that holds none as it stands. ok is
// false when the input cannot be read.
func Reaches(input json.RawMessage) (who []string, ok bool) {
	var v map[string]any
	if json.Unmarshal(input, &v) != nil {
		return nil, false
	}
	walk(v, false, &who)
	return who, true
}

func walk(v any, receiver bool, who *[]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			walk(e, receiver || receivers[strings.NewReplacer("_", "", "-", "").Replace(strings.ToLower(k))], who)
		}
	case []any:
		for _, e := range x {
			walk(e, receiver, who)
		}
	case string:
		if receiver && strings.TrimSpace(x) != "" {
			*who = append(*who, split(x)...)
		}
	case float64:
		if receiver { // an id in place of a name: nothing says whose
			*who = append(*who, "#")
		}
	}
}

// split takes the addresses out of one value. What is left of a value with
// addresses is their display names, which prove nothing; but a left-over @
// is an address that does not read, and counts as somebody.
func split(s string) []string {
	var found []string
	whole := true
	for _, at := range addressShape.FindAllStringIndex(s, -1) {
		found = append(found, s[at[0]:at[1]])
		before, _ := utf8.DecodeLastRuneInString(s[:at[0]])
		after, _ := utf8.DecodeRuneInString(s[at[1]:])
		whole = whole && edge(before) && edge(after)
	}
	if len(found) == 0 || !whole || strings.Contains(addressShape.ReplaceAllString(s, " "), "@") {
		return append(found, strings.TrimSpace(s))
	}
	return found
}

// edge says whether a character may stand beside an address. A letter this
// package does not read, beside one, is part of another address.
func edge(r rune) bool {
	return r == utf8.RuneError || unicode.IsSpace(r) || strings.ContainsRune("<>()[],;:\"'", r)
}

// Addresses returns every email address anywhere in a text, for a call whose
// text is a request of its own: a task or a scheduled prompt.
func Addresses(text string) []string { return addressShape.FindAllString(text, -1) }

// Named says whether the person named one receiver.
func (w Words) Named(who string) bool {
	who = strings.ToLower(strings.TrimSpace(who))
	if who == "" {
		return false
	}
	if !strings.Contains(who, "@") {
		return w.holds(who)
	}
	for _, own := range w.Own {
		if strings.EqualFold(strings.TrimSpace(own), who) {
			return true
		}
	}
	for _, s := range w.Said {
		for _, a := range Addresses(s) {
			if strings.TrimRight(strings.ToLower(a), ".") == who {
				return true
			}
		}
	}
	// Somebody they write to, by a name that stands in their words and is no
	// other known person's: two Danas are not told apart here.
	for _, call := range w.names(who) {
		if !w.holds(call) {
			continue
		}
		alone := true
		for _, p := range w.Known {
			if strings.EqualFold(p.Email, who) {
				continue
			}
			for _, other := range w.names(strings.ToLower(p.Email)) {
				alone = alone && other != call
			}
		}
		if alone {
			return true
		}
	}
	return false
}

// shortest is the fewest letters a name is looked for by: Al and Jo are
// words that stand in anything.
const shortest = 3

// names are what a person might call somebody they write to: the name in
// full, its first word, and the part of the address before the @, as words.
// Somebody they have not written to has none.
func (w Words) names(email string) []string {
	var out []string
	add := func(name string) {
		name = strings.Join(wordsOf(name), " ")
		if len([]rune(name)) >= shortest {
			out = append(out, name)
		}
	}
	for _, p := range w.Known {
		if !strings.EqualFold(p.Email, email) {
			continue
		}
		if words := wordsOf(p.Name); len(words) > 0 {
			add(p.Name)
			add(words[0])
		}
		local, _, _ := strings.Cut(p.Email, "@")
		add(local)
	}
	return out
}

// holds says whether the person's own words hold a name, as whole words.
func (w Words) holds(name string) bool {
	want := " " + strings.Join(wordsOf(name), " ") + " "
	if strings.TrimSpace(want) == "" {
		return false
	}
	for _, s := range w.Said {
		if strings.Contains(" "+strings.Join(wordsOf(s), " ")+" ", want) {
			return true
		}
	}
	return false
}

// wordsOf cuts a text into its words, in small letters. A name's 's goes
// with the apostrophe: "Dana's" holds Dana.
func wordsOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// MovesMoney says whether a tool's name says it moves money: one of the
// words, whole, is a part of the name.
func MovesMoney(tool, words string) bool {
	parts := wordsOf(tool)
	for _, w := range wordsOf(words) {
		for _, p := range parts {
			if p == w {
				return true
			}
		}
	}
	return false
}
