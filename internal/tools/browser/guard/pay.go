package guard

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Paying with a saved card (decision 1022). Keystone itself, never the
// model, may type a card the person saved into a site's payment form, once
// the person approved that one payment. The rule for where, decided from
// plain values as CheckFill decides a sign-in's:
//
//   - only on a page whose address, read from the browser itself at the
//     moment of typing, is under the site the payment was approved for, and
//     only over https (or http to a localhost name);
//   - each value only into the field of a card form that takes it: the
//     number into a card number field, the security code into a security
//     code field, and so on; never into a field of a sign-in form;
//   - never by browser_type, which still refuses every payment field.

// CardField is a field of a card form.
type CardField string

// The fields Keystone fills from a saved card.
const (
	CardNumber   CardField = "card number"
	CardExpiry   CardField = "expiry date"
	CardExpMonth CardField = "expiry month"
	CardExpYear  CardField = "expiry year"
	CardCVC      CardField = "security code"
	CardName     CardField = "name on card"
	CardPostal   CardField = "billing postal code"
)

var (
	cardNumberWords = regexp.MustCompile(`(?i)(card.?(number|num|no\b)|cc.?(num|number)|credit.?card|debit.?card|\bpan\b)`)
	cardCVCWords    = regexp.MustCompile(`(?i)(\bcvv|\bcvc|\bcsc\b|\bcvn\b|security.?code|card.?(verification|security|code))`)
	cardMonthWords  = regexp.MustCompile(`(?i)(exp\w*.?(month|mm\b)|\bmonth\b|\bmm\b)`)
	cardYearWords   = regexp.MustCompile(`(?i)(exp\w*.?(year|yy)|\byear\b|\byy(yy)?\b)`)
	cardExpiryWords = regexp.MustCompile(`(?i)(expir|exp.?date|mm\s*/\s*yy|valid.?(thru|through|until))`)
	cardNameWords   = regexp.MustCompile(`(?i)(name.?on.?card|card.?holder|holder.?name|cc.?name)`)
	cardPostalWords = regexp.MustCompile(`(?i)(\bzip|postal|post.?code)`)
)

// CardFieldOf says which field of a card form an element is, from its
// autocomplete token first and its own words after. A field of a sign-in
// form, a hidden field and a file chooser are none.
func CardFieldOf(e Element) (CardField, bool) {
	tag, typ := strings.ToLower(e.Tag), strings.ToLower(e.Type)
	if e.InPasswordForm {
		return "", false
	}
	switch {
	case tag == "select":
	case tag == "input" && e.Editable:
		switch typ {
		case "", "text", "tel", "number", "password":
		default:
			return "", false
		}
	default:
		return "", false
	}
	for _, tok := range strings.Fields(strings.ToLower(e.Autocomplete)) {
		switch tok {
		case "cc-number":
			return CardNumber, true
		case "cc-exp":
			return CardExpiry, true
		case "cc-exp-month":
			return CardExpMonth, true
		case "cc-exp-year":
			return CardExpYear, true
		case "cc-csc":
			return CardCVC, true
		case "cc-name":
			return CardName, true
		case "postal-code":
			return CardPostal, true
		}
	}
	words := e.Name + " " + e.ID + " " + e.Label + " " + e.Placeholder
	var f CardField
	switch {
	case cardCVCWords.MatchString(words):
		f = CardCVC
	case cardNameWords.MatchString(words):
		f = CardName
	case cardNumberWords.MatchString(words):
		f = CardNumber
	case cardMonthWords.MatchString(words) && !cardYearWords.MatchString(words):
		f = CardExpMonth
	case cardYearWords.MatchString(words) && !cardMonthWords.MatchString(words):
		f = CardExpYear
	case cardExpiryWords.MatchString(words):
		f = CardExpiry
	case cardPostalWords.MatchString(words):
		f = CardPostal
	default:
		return "", false
	}
	// Only a security code may be a field that hides what is typed, and a
	// list holds only a month or a year.
	if typ == "password" && f != CardCVC {
		return "", false
	}
	if tag == "select" && f != CardExpMonth && f != CardExpYear {
		return "", false
	}
	return f, true
}

// CheckPayFill decides whether Keystone may type one value of a saved card
// into a field: the page's address, as the browser reads it now, is secure
// and under the site the payment was approved for, and the field is the
// card form's field for that value. Its error never quotes a value.
func CheckPayFill(address, site string, e Element, want CardField) error {
	host, err := SecureAddress(address)
	if err != nil {
		return err
	}
	site, err = CheckSite(site)
	if err != nil {
		return fmt.Errorf("nothing was typed: %w", err)
	}
	if !UnderSite(host, site) {
		return fmt.Errorf("the page is on %s, not on %s, so nothing was typed: a payment approved for %s is typed only on %s's own pages", host, site, site, site)
	}
	got, ok := CardFieldOf(e)
	if !ok || got != want {
		return fmt.Errorf("that field is not the card form's %s field, so nothing was typed", want)
	}
	if want == "" {
		return errors.New("Keystone types only a card's own values into a card form")
	}
	return nil
}
