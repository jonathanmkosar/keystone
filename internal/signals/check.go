package signals

import (
	"regexp"
	"strings"
	"unicode"

	"keystone/internal/sorting"
)

// A model's words about a message are kept only where the message bears
// them out: a name or a number that is not in it is the model's own, and a
// link is never carried over, since the brief is a page a person taps on.

var (
	numbers = regexp.MustCompile(`\d[\d,]*(?:[.:]\d+)*`)
	links   = regexp.MustCompile(`(?i)https?:|www\.|\S@\S|\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:com|net|org|io|co|ca|uk|us|eu|de|fr|app|dev|me|info|biz|xyz|ly|example)\b|\b[a-z0-9-]+\.[a-z]{2,}/`)
)

// said is a message's own words, to look things up in.
type said struct {
	text    string
	words   map[string]bool
	numbers map[string]bool
}

func saidIn(m sorting.Message, person string) said {
	all := strings.Join([]string{m.From, m.To, m.Subject, m.Body, person}, "\n")
	h := said{text: strings.Join(strings.Fields(strings.ToLower(all)), " "), words: map[string]bool{}, numbers: map[string]bool{}}
	for _, w := range splitWords(all) {
		h.words[strings.ToLower(w)] = true
	}
	for _, n := range numbers.FindAllString(all, -1) {
		h.numbers[number(n)] = true
	}
	return h
}

func splitWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// number is a number however it was written: 1,200.00 is 1200.
func number(s string) string {
	s = strings.ReplaceAll(s, ",", "")
	for _, end := range []string{".00", ":00"} {
		s = strings.TrimSuffix(s, end)
	}
	return s
}

// holds says whether every number and every name in some words is the
// message's. A name is a word with a capital that does not begin a sentence.
func (h said) holds(words string) bool {
	if links.MatchString(words) {
		return false
	}
	for _, n := range numbers.FindAllString(words, -1) {
		if !h.numbers[number(n)] {
			return false
		}
	}
	begins := true
	for _, f := range strings.Fields(words) {
		for i, w := range splitWords(strings.TrimSuffix(strings.TrimSuffix(f, "'s"), "’s")) {
			r := []rune(w)
			if unicode.IsUpper(r[0]) && len(r) > 1 && !(begins && i == 0) && !h.words[strings.ToLower(w)] {
				return false
			}
		}
		begins = strings.HasSuffix(f, ".") || strings.HasSuffix(f, "?") || strings.HasSuffix(f, "!") || strings.HasSuffix(f, ":")
	}
	return true
}

// mostly says whether at least half of the words that carry the meaning are
// the message's.
func (h said) mostly(words string) bool {
	all, in := 0, 0
	for _, w := range splitWords(strings.ToLower(words)) {
		if len([]rune(w)) < 4 {
			continue
		}
		all++
		if h.words[w] {
			in++
		}
	}
	return in*2 >= all
}

// checked is an answer with only what the message bears out. A line that
// does not hold is replaced by who wrote and what about. A promise or a fact
// that does not is dropped.
func checked(a sorting.Answer, m sorting.Message, person string) sorting.Answer {
	h := saidIn(m, person)
	other := m.From
	if m.Direction == sorting.Out {
		other = m.To
	}
	out := sorting.Answer{Verdict: a.Verdict, Line: a.Line}
	if a.Verdict != sorting.File && (a.Line == "" || !h.holds(a.Line)) {
		out.Line = plainLine(m)
	}
	if a.Verdict == sorting.File {
		out.Line = ""
	}
	for _, p := range a.Promises {
		if !h.holds(p.What) || !h.mostly(p.What) {
			continue
		}
		if p.Who == "" || !h.holds("x "+p.Who) {
			p.Who = nameOf(other)
		}
		if !strings.Contains(h.text, strings.ToLower(p.By)) {
			p.By = ""
		}
		out.Promises = append(out.Promises, p)
	}
	for _, f := range a.Facts {
		if h.holds(f.Text) && h.mostly(f.Text) {
			out.Facts = append(out.Facts, f)
		}
	}
	return out
}

// plainLine is a line of code's own: who wrote, and the subject.
func plainLine(m sorting.Message) string {
	who := nameOf(m.From)
	if who == "" || links.MatchString(who) {
		who = "Someone"
	}
	if m.Subject == "" || links.MatchString(m.Subject) {
		return who + " wrote to you."
	}
	return who + " wrote: " + m.Subject
}

// Bears says whether some words hold no link, and no name or number that is
// not in what they were written from.
func Bears(words, from string) bool {
	return saidIn(sorting.Message{Body: from}, "").holds(words)
}
