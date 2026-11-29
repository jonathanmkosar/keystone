package guard

import (
	"regexp"
	"strings"
	"unicode"
)

// Browsing (P10-11). A click or a typing that only browses is reading, not
// a side effect: following a link, opening a tab or a menu, picking a date,
// typing a place into a search. Judge says which, from plain values: the
// element as the browser describes it at that moment, the text the agent
// would type, the signed-in site the page is on, the words that make a
// click ask, and the person's own names. Nothing it reads comes from the
// model's input, and nothing a page says about itself in its text counts:
// only the element's kind, its form and its form's method, its link and its
// own words.
//
// What still asks:
//
//   - a click whose words are on the ask list (buy, book, send, delete…),
//     anywhere;
//   - typing personal data (an email address, a phone number, a street
//     address, a card, account or identity number, the person's name), or
//     typing into a field that asks for it, anywhere; and a click that sends
//     a form holding such a field;
//   - on a signed-in site, every click but a plain link, a tab or a menu
//     that sends no form, and every typing but into a search field: the
//     structure decides there, never the words.
//
// Judge only says what a call is. Whether it runs is approval.Decide's: a
// call that browses goes to it as one that reads.

// Judgement kinds: why a call asks, or that it browses.
const (
	// Browses: the call only browses.
	Browses = "browses"
	// AskWords: the element's words are on the ask list. Word names the
	// word.
	AskWords = "words"
	// AskPersonal: the text typed is personal data, or the field asks for
	// it. What names the kind of data.
	AskPersonal = "personal"
	// AskPersonalForm: the click sends a form that holds a field asking for
	// personal data. What names the kind of data.
	AskPersonalForm = "personal_form"
	// AskSignedIn: on a signed-in site, the call is not a plain link, a tab
	// or a menu that sends no form, or typing into a search field.
	AskSignedIn = "signed_in"
	// AskUnread: the element could not be read, on a signed-in site.
	AskUnread = "unread"
	// AskNotBrowsing: the action is neither a click nor a typing.
	AskNotBrowsing = "not_browsing"
)

// The kinds of personal data, as Judgement.What names them.
const (
	DataEmail   = "email address"
	DataPhone   = "phone number"
	DataAddress = "street address"
	DataBirth   = "date of birth"
	DataNumber  = "card, account or identity number"
	DataName    = "name"
)

// Move is one click or typing, as Judge reads it.
type Move struct {
	// Action is Click or Type.
	Action Action
	// Element is the element as the browser describes it now. Readable is
	// false when it could not be read.
	Element  Element
	Readable bool
	// Text is what a typing would type.
	Text string
	// SignedIn is the signed-in site the page is on, or "".
	SignedIn string
	// AskWords are the words that make a click ask (agents.browser_ask_words),
	// each a word or a few, matched as whole words, ignoring case.
	AskWords []string
	// Names are the person's own name, from their profile: typing it asks.
	Names []string
}

// Judgement is what Judge says of one move.
type Judgement struct {
	// Kind is Browses, or why the move asks.
	Kind string
	// Word is the ask word that matched, for AskWords.
	Word string
	// What is the kind of personal data, for AskPersonal and
	// AskPersonalForm.
	What string
	// Site is the signed-in site, for AskSignedIn and AskUnread.
	Site string
}

// Browsing says the move only browses.
func (j Judgement) Browsing() bool { return j.Kind == Browses }

// Judge says whether one click or typing only browses, and if not, why it
// asks. The order is fixed: the ask words first, then personal data, then
// the signed-in site's structure.
func Judge(m Move) Judgement {
	if m.Action != Click && m.Action != Type {
		return Judgement{Kind: AskNotBrowsing}
	}
	if !m.Readable {
		if m.SignedIn != "" {
			return Judgement{Kind: AskUnread, Site: m.SignedIn}
		}
		// Off a signed-in site an element that cannot be read browses: the
		// browser holds no sign-in there, the guard refuses every payment
		// field, and the tool reads it again before it acts.
		return Judgement{Kind: Browses}
	}
	e := m.Element
	if m.Action == Click {
		if w := AskWord(Words(e), m.AskWords); w != "" {
			return Judgement{Kind: AskWords, Word: w}
		}
		if Submits(e) {
			for _, f := range e.FormFields {
				if what := PersonalField(f); what != "" {
					return Judgement{Kind: AskPersonalForm, What: what}
				}
			}
		}
		if m.SignedIn != "" && !PlainLink(e) && !(TabOrMenu(e) && !Submits(e)) {
			return Judgement{Kind: AskSignedIn, Site: m.SignedIn}
		}
		return Judgement{Kind: Browses}
	}
	if what := PersonalField(e); what != "" {
		return Judgement{Kind: AskPersonal, What: what}
	}
	if what := PersonalText(m.Text, m.Names); what != "" {
		return Judgement{Kind: AskPersonal, What: what}
	}
	if m.SignedIn != "" && !SearchField(e) {
		return Judgement{Kind: AskSignedIn, Site: m.SignedIn}
	}
	return Judgement{Kind: Browses}
}

// Words are an element's own words: its text, label, value and title.
func Words(e Element) string {
	return strings.Join([]string{e.Text, e.Label, e.Value, e.Title}, " ")
}

// Submits says a click on the element sends its form: a submit button or
// an image input that belongs to a form. A button with no type is a submit
// button.
func Submits(e Element) bool {
	if !e.InForm {
		return false
	}
	tag, typ := strings.ToLower(e.Tag), strings.ToLower(e.Type)
	switch tag {
	case "button":
		return typ == "" || typ == "submit"
	case "input":
		return typ == "submit" || typ == "image"
	}
	return false
}

// PlainLink says the element is a link the browser opens: an anchor whose
// address, as the page wrote it, is a web address and not a jump within the
// page or a script, that is not dressed as a button, and that sends no form.
func PlainLink(e Element) bool {
	if strings.ToLower(e.Tag) != "a" || Submits(e) {
		return false
	}
	switch strings.ToLower(e.Role) {
	case "", "link", "menuitem", "tab":
	default:
		return false
	}
	raw := strings.TrimSpace(e.HrefAttr)
	low := strings.ToLower(raw)
	if raw == "" || strings.HasPrefix(raw, "#") || strings.HasPrefix(low, "javascript:") {
		return false
	}
	href := strings.ToLower(strings.TrimSpace(e.Href))
	return strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "http://")
}

// TabOrMenu says the element is a tab, or a button that opens a menu.
func TabOrMenu(e Element) bool {
	if strings.ToLower(e.Role) == "tab" {
		return true
	}
	p := strings.ToLower(strings.TrimSpace(e.HasPopup))
	return p != "" && p != "false"
}

// SearchField says the element is a field for a search: type search, role
// searchbox, or a field of a form that sends with get.
func SearchField(e Element) bool {
	if !e.Editable {
		return false
	}
	switch {
	case strings.ToLower(e.Type) == "search", strings.ToLower(e.Role) == "searchbox":
		return true
	}
	return e.InForm && FormGet(e.FormMethod)
}

// FormGet says a form's method sends with get: get, or none, or one the
// browser does not know, which it sends with get.
func FormGet(method string) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "post", "dialog":
		return false
	}
	return true
}

// AskWord returns the first ask word found in words, matched as whole
// words, ignoring case, with its plain endings (books, booking, booked,
// payment), or "".
func AskWord(words string, ask []string) string {
	tokens := tokensOf(words)
	if len(tokens) == 0 {
		return ""
	}
	for _, a := range ask {
		want := tokensOf(a)
		if len(want) == 0 {
			continue
		}
		if phraseIn(tokens, want) {
			return strings.Join(want, " ")
		}
	}
	return ""
}

// tokensOf splits text into lower-case words of letters and digits.
func tokensOf(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// phraseIn says the words want are in tokens, one after another, the last
// with a plain ending; or, for more than one word, written as one ("sign
// up" as "signup"); or, for one word, written as two ("checkout" as "check
// out").
func phraseIn(tokens, want []string) bool {
	n := len(want)
	for i := 0; i+n <= len(tokens); i++ {
		ok := true
		for j := 0; j < n && ok; j++ {
			if j == n-1 {
				ok = sameWord(tokens[i+j], want[j])
			} else {
				ok = tokens[i+j] == want[j]
			}
		}
		if ok {
			return true
		}
	}
	joined := strings.Join(want, "")
	for i, t := range tokens {
		if n > 1 && sameWord(t, joined) {
			return true
		}
		if n == 1 && i+1 < len(tokens) && sameWord(t+tokens[i+1], joined) {
			return true
		}
	}
	return false
}

// sameWord says a word is w, or w with a plain ending: s, es, ed, d, ing,
// ment, ments, or ing and ed with a final e dropped or a last letter
// doubled.
func sameWord(got, w string) bool {
	if got == w {
		return true
	}
	if !strings.HasPrefix(got, w[:max(len(w)-1, 1)]) {
		return false
	}
	ends := []string{"s", "es", "ed", "d", "ing", "ings", "ment", "ments"}
	for _, e := range ends {
		if got == w+e {
			return true
		}
	}
	if strings.HasSuffix(w, "e") {
		stem := strings.TrimSuffix(w, "e")
		if got == stem+"ing" || got == stem+"ed" {
			return true
		}
	}
	if len(w) > 2 {
		last := w[len(w)-1:]
		if got == w+last+"ing" || got == w+last+"ed" {
			return true
		}
	}
	return false
}

// What a field that asks for personal data calls itself.
var (
	fieldEmail   = regexp.MustCompile(`(?i)e-?mail`)
	fieldPhone   = regexp.MustCompile(`(?i)(phone|mobile|\btel\b|telephone|\bcell\b)`)
	fieldAddress = regexp.MustCompile(`(?i)(street|address.?line|(home|mailing|billing|shipping|postal|delivery|your).?address|^\s*address\s*$)`)
	fieldBirth   = regexp.MustCompile(`(?i)(birth|\bdob\b)`)
	fieldNumber  = regexp.MustCompile(`(?i)(passport|national.?id|\bssn\b|social.?security|tax.?(id|number)|licen[cs]e.?(number|no)|\bid.?number|identity.?(number|card))`)
	fieldName    = regexp.MustCompile(`(?i)(first.?name|last.?name|full.?name|given.?name|family.?name|middle.?name|sur.?name|your.?name|^\s*name\s*$)`)
)

// PersonalField returns the kind of personal data a field asks for, or ""
// for one that asks for none: read from its type, its autocomplete and
// what it calls itself. A payment, password or sign-in field is the guard's
// to refuse, not this.
func PersonalField(e Element) string {
	if !e.Editable && strings.ToLower(e.Tag) != "select" {
		return ""
	}
	switch strings.ToLower(e.Type) {
	case "email":
		return DataEmail
	case "tel":
		return DataPhone
	}
	for _, tok := range strings.Fields(strings.ToLower(e.Autocomplete)) {
		switch {
		case tok == "email":
			return DataEmail
		case strings.HasPrefix(tok, "tel"):
			return DataPhone
		case tok == "street-address" || strings.HasPrefix(tok, "address-line"):
			return DataAddress
		case strings.HasPrefix(tok, "bday"):
			return DataBirth
		case tok == "name" || tok == "given-name" || tok == "family-name" || tok == "additional-name" || strings.HasPrefix(tok, "honorific"):
			return DataName
		}
	}
	for _, w := range []string{e.Name, e.ID, e.Label, e.Placeholder} {
		switch {
		case w == "":
		case fieldEmail.MatchString(w):
			return DataEmail
		case fieldPhone.MatchString(w):
			return DataPhone
		case fieldBirth.MatchString(w):
			return DataBirth
		case fieldNumber.MatchString(w):
			return DataNumber
		case fieldAddress.MatchString(w):
			return DataAddress
		case fieldName.MatchString(w):
			return DataName
		}
	}
	return ""
}

// What personal data looks like in text.
var (
	textEmail  = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9-]+(\.[a-z0-9-]+)*\.[a-z]{2,}`)
	textDate   = regexp.MustCompile(`\b(\d{4}[-./]\d{1,2}[-./]\d{1,2}|\d{1,2}[-./]\d{1,2}[-./]\d{2,4})\b`)
	textTime   = regexp.MustCompile(`\b\d{1,2}:\d{2}\b`)
	textDigits = regexp.MustCompile(`\+?\(?\d[\d .()-]*\d`)
	textStreet = regexp.MustCompile(`(?i)\b\d{1,5}[a-z]?\s+([a-z][a-z'.-]*\s+){1,4}(street|st|avenue|ave|road|rd|lane|ln|drive|dr|boulevard|blvd|way|court|ct|place|pl|terrace|crescent|close|square|sq|highway|hwy|parkway|pkwy)\b`)
	digitGroup = regexp.MustCompile(`\d+`)
)

// PersonalText returns the kind of personal data a text holds, or "": an
// email address, a phone number or a card, account or identity number (seven
// digits or more in one run, with a group of three or more, that is not a
// date or a time), a street address, or the person's name: whole, or its
// first or last word of four letters or more. A date of birth cannot be told from a date in text: a field
// that asks for one is.
func PersonalText(text string, names []string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	if textEmail.MatchString(text) {
		return DataEmail
	}
	if textStreet.MatchString(text) {
		return DataAddress
	}
	plain := textTime.ReplaceAllString(textDate.ReplaceAllString(text, " | "), " | ")
	for _, run := range textDigits.FindAllString(plain, -1) {
		groups := digitGroup.FindAllString(run, -1)
		total, long := 0, false
		for _, g := range groups {
			total += len(g)
			long = long || len(g) >= 3
		}
		if total >= 7 && long {
			if strings.HasPrefix(run, "+") || strings.HasPrefix(run, "(") || total <= 11 && len(groups) > 1 {
				return DataPhone
			}
			return DataNumber
		}
	}
	tokens := tokensOf(text)
	for _, n := range names {
		want := tokensOf(n)
		if len(want) == 0 {
			continue
		}
		if containsRun(tokens, want) {
			return DataName
		}
		// The given name and the family name alone, when they are long
		// enough not to be an everyday short word.
		for _, w := range []string{want[0], want[len(want)-1]} {
			if len([]rune(w)) >= 4 && containsRun(tokens, []string{w}) {
				return DataName
			}
		}
	}
	return ""
}

// containsRun says want is in tokens, one word after another.
func containsRun(tokens, want []string) bool {
	for i := 0; i+len(want) <= len(tokens); i++ {
		ok := true
		for j := range want {
			ok = ok && tokens[i+j] == want[j]
		}
		if ok {
			return true
		}
	}
	return false
}
