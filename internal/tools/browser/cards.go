package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The person's saved cards (decision 1022). One entry a card in the
// person's own vault (P2-03), sealed with their data key: card.<id>, holding
// the number, the expiry, the security code and, when given, the name on
// the card and the billing postal code. It is read only by the code that
// types a card into a site's payment form once the person approved that
// one payment (pay.go). No route gives a number or a code back, not even to
// the person: a card is listed by its name, its brand and its last four
// digits. Each save and removal writes one audit entry naming the card the
// same way, never a value.

// Audit actions of a saved card.
const (
	ActionCardSaved   = "browser card saved"
	ActionCardRemoved = "browser card removed"
)

const cardPrefix = "card."

var cardIDShape = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ErrNoCard says the person has no saved card by that id.
var ErrNoCard = errors.New("there is no such saved card")

// Card is a saved card as the person and the model see it: never its
// number or its security code.
type Card struct {
	ID string `json:"id"`
	// Nickname is the person's own name for it, such as "Everyday", or "".
	Nickname string `json:"nickname,omitempty"`
	Brand    string `json:"brand"`
	Last4    string `json:"last4"`
	// Expires is MM/YY.
	Expires string `json:"expires"`
	// Label is how a card, an approval and a result name it: "Visa ending
	// 4242", or "Everyday (Visa ending 4242)".
	Label string `json:"label"`
	Added string `json:"added"`
}

// CardBody saves a card. Only the save route reads one.
type CardBody struct {
	Nickname string `json:"nickname"`
	Number   string `json:"number"`
	ExpMonth string `json:"exp_month"`
	ExpYear  string `json:"exp_year"`
	CVC      string `json:"cvc"`
	Name     string `json:"name"`
	Postal   string `json:"postal"`
}

// savedCard is what a card's vault entry holds.
type savedCard struct {
	Version  int    `json:"version"`
	ID       string `json:"id"`
	Nickname string `json:"nickname,omitempty"`
	Number   string `json:"number"`
	ExpMonth int    `json:"exp_month"`
	ExpYear  int    `json:"exp_year"`
	CVC      string `json:"cvc"`
	Name     string `json:"name,omitempty"`
	Postal   string `json:"postal,omitempty"`
	Added    string `json:"added"`
}

func (c *savedCard) forget() {
	c.Number, c.CVC, c.Name, c.Postal = "", "", "", ""
}

func (c savedCard) public() Card {
	x := Card{ID: c.ID, Nickname: c.Nickname, Brand: cardBrand(c.Number), Last4: last4(c.Number),
		Expires: fmt.Sprintf("%02d/%02d", c.ExpMonth, c.ExpYear%100), Added: c.Added}
	x.Label = fmt.Sprintf("%s ending %s", x.Brand, x.Last4)
	if x.Nickname != "" {
		x.Label = fmt.Sprintf("%s (%s)", x.Nickname, x.Label)
	}
	return x
}

func last4(number string) string {
	if len(number) < 4 {
		return number
	}
	return number[len(number)-4:]
}

// cardBrand names a card's network from its first digits.
func cardBrand(n string) string {
	p := func(k int) int {
		if len(n) < k {
			return -1
		}
		v, _ := strconv.Atoi(n[:k])
		return v
	}
	switch {
	case strings.HasPrefix(n, "4"):
		return "Visa"
	case (p(2) >= 51 && p(2) <= 55) || (p(4) >= 2221 && p(4) <= 2720):
		return "Mastercard"
	case p(2) == 34 || p(2) == 37:
		return "American Express"
	case p(4) == 6011 || p(2) == 65 || (p(3) >= 644 && p(3) <= 649):
		return "Discover"
	}
	return "Card"
}

// luhn says whether a card number's check digit is right.
func luhn(n string) bool {
	sum, double := 0, false
	for i := len(n) - 1; i >= 0; i-- {
		d := int(n[i] - '0')
		if double {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
		default:
			return ""
		}
	}
	return b.String()
}

// readCard checks a card the person gave and returns what is kept. Its
// errors never quote a value.
func readCard(b CardBody, now time.Time) (savedCard, error) {
	num := digitsOnly(b.Number)
	if len(num) < 12 || len(num) > 19 || !luhn(num) {
		return savedCard{}, errors.New("the card number does not read as a card's number")
	}
	month, err := strconv.Atoi(strings.TrimSpace(b.ExpMonth))
	if err != nil || month < 1 || month > 12 {
		return savedCard{}, errors.New("give the expiry month as a number from 1 to 12")
	}
	year, err := strconv.Atoi(strings.TrimSpace(b.ExpYear))
	if err != nil || year < 0 || (year > 99 && year < 2000) || year > 2200 {
		return savedCard{}, errors.New("give the expiry year as two or four digits")
	}
	if year < 100 {
		year += 2000
	}
	if year < now.Year() || (year == now.Year() && month < int(now.Month())) {
		return savedCard{}, errors.New("the card has expired")
	}
	cvc := strings.TrimSpace(b.CVC)
	if d := digitsOnly(cvc); d != cvc || len(cvc) < 3 || len(cvc) > 4 {
		return savedCard{}, errors.New("the security code is the three or four digits on the card")
	}
	c := savedCard{Version: 1, Number: num, ExpMonth: month, ExpYear: year, CVC: cvc,
		Nickname: strings.TrimSpace(b.Nickname), Name: strings.TrimSpace(b.Name), Postal: strings.TrimSpace(b.Postal)}
	for _, f := range []struct {
		v    string
		max  int
		what string
	}{{c.Nickname, 40, "the card's name in Keystone"}, {c.Name, 100, "the name on the card"}, {c.Postal, 12, "the billing postal code"}} {
		if utf8.RuneCountInString(f.v) > f.max || !utf8.ValidString(f.v) {
			return savedCard{}, fmt.Errorf("%s is longer than Keystone keeps", f.what)
		}
		for _, r := range f.v {
			if unicode.IsControl(r) {
				return savedCard{}, fmt.Errorf("%s holds a character that cannot be typed", f.what)
			}
		}
	}
	return c, nil
}

// SaveCard saves a card in the person's vault and returns it as it is
// listed. It writes one audit entry naming the card by its label.
func SaveCard(ctx context.Context, s *tenant.Store, b CardBody) (Card, error) {
	if s == nil || s.Secrets() == nil {
		return Card{}, errors.New("the person's vault is not open")
	}
	c, err := readCard(b, time.Now())
	if err != nil {
		return Card{}, err
	}
	defer c.forget()
	if c.ID, err = newSiteID(); err != nil {
		return Card{}, err
	}
	c.Added = stampNow()
	raw, err := json.Marshal(c)
	if err != nil {
		return Card{}, err
	}
	err = s.Secrets().Set(cardPrefix+c.ID, string(raw))
	clear(raw)
	if err != nil {
		return Card{}, errors.New("the card could not be saved in the vault")
	}
	x := c.public()
	writeCardEntry(ctx, s, ActionCardSaved, x.Label)
	return x, nil
}

// Cards are the person's saved cards, oldest first.
func Cards(s *tenant.Store) ([]Card, error) {
	out := []Card{}
	if s == nil || s.Secrets() == nil {
		return out, nil
	}
	names, err := s.Secrets().Names()
	if err != nil {
		return nil, errors.New("the saved cards could not be read")
	}
	for _, n := range names {
		id, ok := strings.CutPrefix(n, cardPrefix)
		if !ok || !cardIDShape.MatchString(id) {
			continue
		}
		c, ok, err := cardByID(s, id)
		if err != nil || !ok {
			continue
		}
		out = append(out, c.public())
		c.forget()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Added < out[j].Added })
	return out, nil
}

// cardByID reads one saved card. Only the code that types it, and the list
// that names it, call this.
func cardByID(s *tenant.Store, id string) (savedCard, bool, error) {
	if s == nil || s.Secrets() == nil || !cardIDShape.MatchString(id) {
		return savedCard{}, false, nil
	}
	raw, ok, err := s.Secrets().Get(cardPrefix + id)
	if err != nil || !ok {
		return savedCard{}, false, err
	}
	var c savedCard
	if err := json.Unmarshal([]byte(raw), &c); err != nil || c.Version != 1 || c.ID != id || c.Number == "" {
		return savedCard{}, false, errors.New("the saved card does not read as one")
	}
	return c, true, nil
}

// RemoveCard deletes a saved card from the person's vault.
func RemoveCard(ctx context.Context, s *tenant.Store, id string) error {
	c, ok, err := cardByID(s, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoCard
	}
	label := c.public().Label
	c.forget()
	if err := s.Secrets().Delete(cardPrefix + id); err != nil {
		return errors.New("the card could not be removed from the vault")
	}
	writeCardEntry(ctx, s, ActionCardRemoved, label)
	return nil
}

// pickCard is the saved card a call names: by its last four digits, its
// nickname or its label; with no name, the only card saved. Its error
// lists the cards by label, which the model may read.
func pickCard(cards []Card, name string) (Card, error) {
	name = strings.TrimSpace(name)
	labels := func() string {
		l := make([]string, len(cards))
		for i, c := range cards {
			l[i] = "\"" + c.Label + "\""
		}
		return strings.Join(l, ", ")
	}
	switch {
	case len(cards) == 0:
		return Card{}, errors.New("the person has no saved card. They can add one in Settings, General, Browser use, Saved cards; until then they pay themselves")
	case name == "" && len(cards) == 1:
		return cards[0], nil
	case name == "":
		return Card{}, fmt.Errorf("the person has more than one saved card, so give \"card\": one of %s", labels())
	}
	digits := digitsOnly(strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, name))
	var found []Card
	for _, c := range cards {
		if strings.EqualFold(name, c.Label) || (c.Nickname != "" && strings.EqualFold(name, c.Nickname)) || digits == c.Last4 {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		return Card{}, fmt.Errorf("no single saved card is %q, so nothing was typed. Give \"card\" as one of %s", name, labels())
	}
	return found[0], nil
}

// writeCardEntry writes one audit entry about a card: the action and its
// label, never a value.
func writeCardEntry(ctx context.Context, s *tenant.Store, action, label string) {
	received, _ := json.Marshal(struct {
		Card string `json:"card"`
	}{label})
	reqID := audit.RequestID(ctx)
	if reqID == "" {
		reqID = audit.NewRequestID()
	}
	audit.Append(context.WithoutCancel(ctx), s, audit.Entry{Kind: audit.KindAPI, RequestID: reqID, Actor: "person", Action: action, Outcome: audit.OutcomeOK, Received: string(received)})
}
