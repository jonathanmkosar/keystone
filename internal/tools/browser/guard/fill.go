package guard

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Signing in from the chat (P10-10). Keystone itself, never the model, may
// type a value the person saved for a site, or a code they typed in a card,
// into a sign-in form. The rule for where, decided from plain values:
//
//   - only on a page whose address, read from the browser itself at the
//     moment of typing (never from the page's words or the model's input),
//     is under the site the value was saved for: a look-alike page of
//     another host gets nothing;
//   - only over https, or over http to a localhost name, which never leaves
//     this machine (a secure context, as browsers count one);
//   - a password only into a real password input of a sign-in, never one
//     that asks for a new password; a user name only into a sign-in, email
//     or user-name field; a code only into a one-time-code field or a plain
//     field that asks for a code; never a payment field.
//
// CheckType is unchanged: the agent's own browser_type still refuses every
// password, one-time-code and sign-in field.

// Fill is what Keystone types into a sign-in form.
type Fill string

// The three things Keystone types.
const (
	FillUsername Fill = "username"
	FillPassword Fill = "password"
	FillCode     Fill = "code"
)

var (
	// userWords matches what a field that takes a user name calls itself.
	userWords = regexp.MustCompile(`(?i)(user|e-?mail|login|log.?in|sign.?in|identifier|account|phone|mobile)`)
	// codeWords matches what a field that takes a one-time code calls
	// itself.
	codeWords = regexp.MustCompile(`(?i)(\botp\b|one.?time|verification|verify|auth.?code|security.?code|passcode|\bcode\b|\btoken\b|2fa|\bmfa\b)`)
)

// SecureAddress reads the address of the page a value would be typed on and
// returns its host. It must be https, or http to localhost or a name under
// .localhost, which the browser takes to this machine itself and which never
// leaves it, with no user name or password in it.
func SecureAddress(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Hostname() == "" {
		return "", errors.New("the page's address could not be read, so nothing was typed")
	}
	host := cleanHost(strings.Trim(u.Hostname(), "[]"))
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if host != "localhost" && !strings.HasSuffix(host, ".localhost") {
			return "", fmt.Errorf("the page at %s is not over https, so nothing was typed: a sign-in is typed only over https", host)
		}
	default:
		return "", fmt.Errorf("the page is not a web page over https (%s:), so nothing was typed", strings.ToLower(u.Scheme))
	}
	if u.User != nil {
		return "", errors.New("the page's address holds a user name or a password, so nothing was typed")
	}
	return host, nil
}

// PasswordInput reports whether an element is a field a saved password may
// be typed into: a password input that takes text, and not one that asks
// for a new password.
func PasswordInput(e Element) bool {
	if !e.Editable || strings.ToLower(e.Tag) != "input" || strings.ToLower(e.Type) != "password" {
		return false
	}
	for _, tok := range strings.Fields(strings.ToLower(e.Autocomplete)) {
		if tok == "new-password" || strings.HasPrefix(tok, "cc-") || tok == "one-time-code" {
			return false
		}
	}
	return Kind(e) == "password field"
}

// UsernameInput reports whether an element is a field a saved user name may
// be typed into: a sign-in field, or a text or email field that names itself
// a user name, an email, a login or an account. Never a password, payment
// or one-time-code field.
func UsernameInput(e Element) bool {
	if !e.Editable || strings.ToLower(e.Tag) != "input" {
		return false
	}
	if k := Kind(e); k != "sign-in field" && k != "text field" {
		return false
	}
	switch typ := strings.ToLower(e.Type); typ {
	case "email":
		return true
	case "", "text", "tel":
	default:
		return false
	}
	for _, tok := range strings.Fields(strings.ToLower(e.Autocomplete)) {
		if tok == "username" || tok == "email" {
			return true
		}
	}
	// A field of a sign-in form that does not say it takes a user name, such
	// as a box for a picture's letters, gets nothing.
	return userWords.MatchString(e.Name + " " + e.ID + " " + e.Label + " " + e.Placeholder)
}

// CodeInput reports whether an element is a field a code the person typed
// in a card may be typed into: a one-time-code field, or a text field that
// names itself a code. Never a real password input or a payment field.
func CodeInput(e Element) bool {
	if !e.Editable || strings.ToLower(e.Type) == "password" {
		return false
	}
	words := e.Name + " " + e.ID + " " + e.Label + " " + e.Placeholder + " " + e.Autocomplete
	switch Kind(e) {
	case "one-time code field":
		return true
	case "password field", "text field":
		// A field named "verification code" reads as a password field to
		// the agent's typing rule, which is stricter; it is a code field here.
		return codeWords.MatchString(words) && !payment.MatchString(words)
	}
	return false
}

// CheckFill decides whether Keystone may type a value into a field: the
// page's address, as the browser reads it now, is secure and under site,
// and the field is the kind for the value. Its error never quotes a value.
func CheckFill(address, site string, e Element, what Fill) error {
	host, err := SecureAddress(address)
	if err != nil {
		return err
	}
	site, err = CheckSite(site)
	if err != nil {
		return fmt.Errorf("nothing was typed: %w", err)
	}
	if !UnderSite(host, site) {
		return fmt.Errorf("the page is on %s, not on %s, so nothing was typed: a sign-in saved for %s is typed only on %s's own pages", host, site, site, site)
	}
	switch what {
	case FillPassword:
		if !PasswordInput(e) {
			return errors.New("that field is not a sign-in's password field, so the password was not typed")
		}
	case FillUsername:
		if !UsernameInput(e) {
			return errors.New("that field is not a sign-in's user name or email field, so the user name was not typed")
		}
	case FillCode:
		if !CodeInput(e) {
			return errors.New("that field is not a field for a code, so the code was not typed")
		}
	default:
		return errors.New("Keystone types only a user name, a password or a code into a sign-in")
	}
	return nil
}
