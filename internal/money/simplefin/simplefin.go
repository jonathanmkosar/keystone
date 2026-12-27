// Package simplefin reads a person's accounts from a SimpleFIN Bridge
// (decision 1104). The person makes a setup token at the bridge and gives
// it to Keystone, which trades it once for an address the accounts are read
// at. That address holds its own password and can only read: the protocol
// has no call that moves money.
//
// The address is a secret. No error of this package holds it, or any part
// of a request's own words.
package simplefin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"keystone/internal/money"
)

const (
	mostBody = 32 << 20
	mostURL  = 4 << 10
)

// ErrToken says a setup token cannot be used. The error's words say why,
// for a person.
var ErrToken = errors.New("the setup token was not taken")

// ErrRead says the bridge could not be read. The error's words say why, for
// a person.
var ErrRead = errors.New("SimpleFIN could not be read")

// Client is an HTTP client for a bridge: it follows no redirect, so the
// password in the address goes to the address's own host alone.
func Client(transport http.RoundTripper, timeout time.Duration) *http.Client {
	return &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// address reads an https address, or, for a test's own server, an http one
// on this machine.
func address(s string) (*url.URL, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" || len(s) > mostURL {
		return nil, false
	}
	return u, u.Scheme == "https" || (u.Scheme == "http" && u.Hostname() == "127.0.0.1")
}

// Claim trades a setup token for the address the accounts are read at. A
// token works once.
func Claim(ctx context.Context, c *http.Client, token string) (string, error) {
	token = strings.Join(strings.Fields(token), "")
	raw, err := base64.StdEncoding.DecodeString(token)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(strings.TrimRight(token, "="))
	}
	u, ok := address(string(raw))
	if err != nil || !ok {
		return "", fmt.Errorf("%w: it does not read as one. Copy the whole token from SimpleFIN", ErrToken)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		return "", fmt.Errorf("%w: it does not read as one", ErrToken)
	}
	status, body, err := do(c, req, mostURL)
	switch {
	case err != nil:
		return "", fmt.Errorf("%w: SimpleFIN did not answer. Try again in a minute", ErrToken)
	case status == http.StatusForbidden:
		return "", fmt.Errorf("%w: SimpleFIN says it was used already or is not valid. Make a new one", ErrToken)
	case status != http.StatusOK:
		return "", fmt.Errorf("%w: SimpleFIN answered %d", ErrToken, status)
	}
	access := strings.TrimSpace(string(body))
	if a, ok := address(access); !ok || a.User == nil {
		return "", fmt.Errorf("%w: SimpleFIN's answer does not read as an address", ErrToken)
	}
	return access, nil
}

func do(c *http.Client, req *http.Request, most int64) (int, []byte, error) {
	req.Header.Set("User-Agent", "Keystone")
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, errors.New("no answer") // the client's own error names the address
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err != nil || int64(len(body)) > most {
		return res.StatusCode, nil, errors.New("the answer could not be read")
	}
	return res.StatusCode, body, nil
}

// text is a JSON value that may be a string or a number: a bridge writes
// amounts as strings, and some write numbers.
type text string

func (t *text) UnmarshalJSON(raw []byte) error {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		*t = text(s)
		return nil
	}
	if s = string(raw); s != "null" {
		*t = text(s)
	}
	return nil
}

func (t text) unix() (time.Time, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(string(t)), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}, false
	}
	return time.Unix(n, 0).UTC(), true
}

func (t text) cents() *int64 {
	c, err := money.Cents(string(t))
	if err != nil {
		return nil
	}
	return &c
}

type answer struct {
	Errors   []json.RawMessage `json:"errors"`
	Accounts []struct {
		ID          text `json:"id"`
		Name        text `json:"name"`
		Currency    text `json:"currency"`
		Balance     text `json:"balance"`
		Available   text `json:"available-balance"`
		BalanceDate text `json:"balance-date"`
		Org         struct {
			Name   text `json:"name"`
			Domain text `json:"domain"`
		} `json:"org"`
		Transactions []struct {
			ID          text `json:"id"`
			Posted      text `json:"posted"`
			Amount      text `json:"amount"`
			Description text `json:"description"`
			Payee       text `json:"payee"`
			Memo        text `json:"memo"`
			Pending     bool `json:"pending"`
		} `json:"transactions"`
	} `json:"accounts"`
}

// Read returns the accounts with their transactions since a day, and what
// the bridge itself warns of. A day is the one SimpleFIN's own time falls
// on in UTC, since a bank gives a date and the bridge writes it as noon.
func Read(ctx context.Context, c *http.Client, access string, since time.Time) (accounts []money.FeedAccount, says []string, err error) {
	u, ok := address(access)
	if !ok || u.User == nil {
		return nil, nil, fmt.Errorf("%w: its address is not kept any more. Connect it again", ErrRead)
	}
	password, _ := u.User.Password()
	user := u.User.Username()
	u.User = nil
	u.Path = strings.TrimRight(u.Path, "/") + "/accounts"
	u.RawQuery = url.Values{"start-date": {strconv.FormatInt(since.Unix(), 10)}, "pending": {"0"}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: its address does not read. Connect it again", ErrRead)
	}
	req.SetBasicAuth(user, password)
	status, body, err := do(c, req, mostBody)
	switch {
	case status == http.StatusForbidden || status == http.StatusUnauthorized:
		return nil, nil, fmt.Errorf("%w: it no longer lets Keystone in. Connect it again with a new token", ErrRead)
	case status == http.StatusPaymentRequired:
		return nil, nil, fmt.Errorf("%w: your SimpleFIN subscription needs a payment", ErrRead)
	case status == http.StatusTooManyRequests:
		return nil, nil, fmt.Errorf("%w: it was asked too often today. Keystone tries again later", ErrRead)
	case err != nil:
		return nil, nil, fmt.Errorf("%w: it did not answer. Keystone tries again later", ErrRead)
	case status != http.StatusOK:
		return nil, nil, fmt.Errorf("%w: it answered %d. Keystone tries again later", ErrRead, status)
	}
	var a answer
	if json.Unmarshal(body, &a) != nil {
		return nil, nil, fmt.Errorf("%w: its answer does not read", ErrRead)
	}
	for _, raw := range a.Errors {
		var s string
		if json.Unmarshal(raw, &s) == nil && s != "" {
			says = append(says, s)
		}
	}
	for _, x := range a.Accounts {
		org := string(x.Org.Name)
		if org == "" {
			org = string(x.Org.Domain)
		}
		f := money.FeedAccount{RemoteID: string(x.ID), Org: org, Name: string(x.Name), Currency: string(x.Currency), Balance: x.Balance.cents(), Available: x.Available.cents()}
		f.BalanceAt, _ = x.BalanceDate.unix()
		left := 0
		for _, t := range x.Transactions {
			at, ok := t.Posted.unix()
			cents := t.Amount.cents()
			if t.Pending || !ok {
				continue // it comes again once it has posted
			}
			if cents == nil || t.ID == "" {
				left++
				continue
			}
			payee, memo := string(t.Payee), string(t.Memo)
			if payee == "" {
				payee = string(t.Description)
			} else if memo == "" && !strings.EqualFold(payee, string(t.Description)) {
				memo = string(t.Description)
			}
			f.Rows = append(f.Rows, money.FeedRow{RemoteID: string(t.ID), Day: at.Format("2006-01-02"), Cents: *cents, Payee: payee, Memo: memo})
		}
		if left > 0 {
			says = append(says, fmt.Sprintf("%d transactions of %s did not read and were left out, so its totals are short.", left, x.Name))
		}
		accounts = append(accounts, f)
	}
	return accounts, says, nil
}
