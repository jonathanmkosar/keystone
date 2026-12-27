// Package money keeps what a person's accounts report (phase 30, decision
// 1102): balances, transactions, categories, monthly budgets and payroll. It
// is read-only in the sense that matters: nothing in it can pay, send or
// move money, and no feed it reads from is given a way to.
//
// One purchase counts once. A row two sources report for one account is one
// row; a move between the person's own accounts is not spending; and a
// wallet's payment that a card or a bank paid for is counted where the money
// left. Settle works that out from every row each time something changes, so
// a total never depends on the order things arrived in.
//
// Amounts are whole cents. The package gives fixed rule 1 its answer for
// money: every function takes one tenant's store and has no way to name
// another. It reads no setting and opens no connection; the caller passes
// plain values in. docs/architecture/money.md describes it.
package money

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

var (
	// ErrNotFound says the person has no such thing.
	ErrNotFound = errors.New("there is no such thing in your money")
	// ErrInvalid says something cannot be kept as it was given. The
	// error's words say why, for a person.
	ErrInvalid = errors.New("it was not saved")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// The kinds of account.
const (
	KindBank       = "bank"
	KindSavings    = "savings"
	KindCard       = "card"
	KindWallet     = "wallet" // Venmo and its like
	KindLoan       = "loan"
	KindInvestment = "investment"
)

// Kinds are the kinds of account, in the order a list shows them.
var Kinds = []string{KindBank, KindCard, KindWallet, KindSavings, KindLoan, KindInvestment}

func isKind(k string) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

// Transfer is the category that takes a row out of every total. A person
// may give it, and any other category they give a row counts it again.
const Transfer = "Transfer"

// What a row counts as.
const (
	AsTransfer = "transfer"
	AsSame     = "same"
)

// SourceFile is the source of a row from a file.
const SourceFile = "file"

const timeLayout = "2006-01-02T15:04:05.000Z"

func stampOf(t time.Time) string { return t.UTC().Format(timeLayout) }

func newID() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// line is text on one line, cut to most characters, with what no one can
// see taken out.
func line(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && !unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > most {
		r = r[:most]
	}
	return string(r)
}

const mostCents = 1_000_000_000_000 // ten billion; more is a misread file

// Cents reads an amount written as text, exactly: "-12.50", "$1,234.5",
// "- $12.50", "(45.00)". Parts of a cent are rounded away from zero at a
// half, as a statement rounds.
func Cents(s string) (int64, error) {
	bad := fmt.Errorf("%q does not read as an amount", line(s, 40))
	t := strings.Map(func(r rune) rune {
		switch {
		case r == '$' || r == ',' || unicode.IsSpace(r):
			return -1
		case r == '−' || r == '–':
			return '-'
		}
		return r
	}, s)
	neg := false
	if inner, ok := strings.CutPrefix(t, "("); ok {
		if t, ok = strings.CutSuffix(inner, ")"); !ok {
			return 0, bad
		}
		neg = true
	}
	switch {
	case strings.HasPrefix(t, "-") && !neg:
		neg, t = true, t[1:]
	case strings.HasPrefix(t, "+") && !neg:
		t = t[1:]
	}
	whole, part, _ := strings.Cut(t, ".")
	if whole == "" && part == "" {
		return 0, bad
	}
	var n int64
	for _, r := range whole {
		if r < '0' || r > '9' || n > mostCents {
			return 0, bad
		}
		n = n*10 + int64(r-'0')
	}
	n *= 100
	for i, r := range part {
		if r < '0' || r > '9' {
			return 0, bad
		}
		switch i {
		case 0:
			n += int64(r-'0') * 10
		case 1:
			n += int64(r - '0')
		case 2:
			if r >= '5' {
				n++
			}
		}
	}
	if n > mostCents {
		return 0, bad
	}
	if neg {
		n = -n
	}
	return n, nil
}

// Dollars writes cents as a person reads them: "-$1,234.50".
func Dollars(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}
	whole := fmt.Sprint(c / 100)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return fmt.Sprintf("%s$%s.%02d", sign, whole, c%100)
}

const dayLayout = "2006-01-02"

func dayOf(s string) (time.Time, bool) {
	t, err := time.Parse(dayLayout, s)
	return t, err == nil
}

// apart is how many days lie between two days, always 0 or more.
func apart(a, b string) int {
	x, ok := dayOf(a)
	y, ok2 := dayOf(b)
	if !ok || !ok2 {
		return 1 << 20
	}
	d := int(x.Sub(y).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}

// IsMonth reports whether s is a month, YYYY-MM.
func IsMonth(s string) bool {
	_, err := time.Parse("2006-01", s)
	return err == nil
}

// NextMonth is the month after m.
func NextMonth(m string) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return m
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

// Plain is a payee as rules compare it: capitals, no digits or marks, one
// space between words. Two visits to one shop, each with its own number,
// read the same.
func Plain(payee string) string {
	words := strings.FieldsFunc(strings.ToUpper(payee), func(r rune) bool { return !unicode.IsLetter(r) && r != '\'' && r != '&' })
	out := words[:0]
	for _, w := range words {
		if len([]rune(w)) > 1 || w == "&" {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// holds reports whether words is in plain as whole words.
func holds(plain, words string) bool {
	return words != "" && strings.Contains(" "+plain+" ", " "+words+" ")
}

// GuessKind is the kind an account's own name suggests. The person can
// change it.
func GuessKind(org, name string) string {
	p := Plain(org + " " + name)
	any := func(words ...string) bool {
		for _, w := range words {
			if holds(p, w) {
				return true
			}
		}
		return false
	}
	switch {
	case any("VENMO", "PAYPAL", "CASH APP"):
		return KindWallet
	case any("CARD", "CREDIT CARD", "AMEX", "AMERICAN EXPRESS", "VISA", "MASTERCARD", "PLATINUM", "SAPPHIRE", "FREEDOM", "DISCOVER") && !any("CHECKING", "SAVINGS", "DEBIT"):
		return KindCard
	case any("MORTGAGE", "LOAN", "HELOC", "LEASE"):
		return KindLoan
	case any("BROKERAGE", "IRA", "ROTH", "INVESTMENT", "RETIREMENT", "HSA"):
		return KindInvestment
	case any("SAVINGS", "SAVING", "MONEY MARKET"):
		return KindSavings
	}
	return KindBank
}
