// Package googleclient keeps the one Google OAuth client everyone on an
// install signs in with (decision 1106): its id, its secret and the address
// Google sends a browser back to. The admin sets it on Admin → Google. The
// three are one entry in the install vault, so they change together. A
// person given a client of their own, with the settings and the vault entry
// internal/connectors names, uses that one instead.
//
// It is a package of its own because the admin's side may not reach
// internal/connectors or internal/google. It opens no connection.
// docs/architecture/google.md.
package googleclient

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"unicode"

	"keystone/internal/tenant"
)

// entry is the install vault's entry.
const entry = "google.client"

// ReturnPath is the page Google sends a browser back to.
const ReturnPath = "/settings/connectors/google"

// Client is the install's OAuth client.
type Client struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
	// Return is the whole address Google sends a browser back to. Empty
	// means the address of the page Connect Google was pressed on.
	Return string `json:"return,omitempty"`
}

// Set says a client is there to sign in with.
func (c Client) Set() bool { return c.ID != "" && c.Secret != "" }

// The refusals of Save, in words for the admin's screen. None repeats what
// was typed: a secret pasted in the wrong box is not shown again.
var (
	ErrID     = errors.New("the client ID is one line without spaces, as Google shows it")
	ErrSecret = errors.New("add the client secret, one line, as Google shows it")
	ErrReturn = errors.New("the return address starts with https:// (or http://localhost) and ends with " + ReturnPath)
)

// Load reads the client. None set is a zero Client.
func Load(in *tenant.Install) (Client, error) {
	raw, ok, err := in.InstallVault().Get(entry)
	if err != nil || !ok || raw == "" {
		return Client{}, err
	}
	var c Client
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return Client{}, errors.New("googleclient: the kept client does not read")
	}
	return c, nil
}

// Save checks a client and keeps it. An empty secret keeps the one there
// for the same id, so a return address is changed without the secret.
func Save(in *tenant.Install, c Client) error {
	c.ID, c.Secret, c.Return = strings.TrimSpace(c.ID), strings.TrimSpace(c.Secret), strings.TrimSpace(c.Return)
	if !oneWord(c.ID) {
		return ErrID
	}
	if c.Secret == "" {
		old, err := Load(in)
		if err != nil {
			return err
		}
		if old.ID == c.ID {
			c.Secret = old.Secret
		}
	}
	if c.Secret == "" || len(c.Secret) > 512 || strings.ContainsFunc(c.Secret, unicode.IsControl) {
		return ErrSecret
	}
	if c.Return != "" && !goodReturn(c.Return) {
		return ErrReturn
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(in.AdminFolder(), 0o700); err != nil {
		return err
	}
	return in.InstallVault().Set(entry, string(raw))
}

// Remove forgets the client. Sign-ins made with it stop working.
func Remove(in *tenant.Install) error { return in.InstallVault().Delete(entry) }

func oneWord(s string) bool {
	return s != "" && len(s) <= 512 && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// goodReturn holds an address to what Google takes: https, or http for
// localhost alone; and to the page that finishes a sign-in.
func goodReturn(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != ReturnPath {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && u.Hostname() == "localhost")
}
