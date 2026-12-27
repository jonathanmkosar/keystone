package adminview

import (
	"context"

	"keystone/internal/googleclient"
)

// The Google client everyone signs in with (decision 1106). It is the
// install's, kept in the install vault, and no one person's: a change is in
// the admin's log through the door, and in no person's. The secret is
// written and never read back. Who has connected is not said here.

// GoogleClient is the install's Google client as the admin sees it.
type GoogleClient struct {
	ID string `json:"id"`
	// SecretSet says the secret is stored. The secret itself is never
	// returned.
	SecretSet bool `json:"secret_set"`
	// Return is the address Google sends a browser back to, or empty for
	// the address of the page Connect Google was pressed on.
	Return string `json:"return"`
	// ReturnPath is the path every return address ends with.
	ReturnPath string `json:"return_path"`
}

func (v *View) google() (GoogleClient, error) {
	c, err := googleclient.Load(v.in)
	return GoogleClient{ID: c.ID, SecretSet: c.Secret != "", Return: c.Return, ReturnPath: googleclient.ReturnPath}, err
}

// Google returns the install's Google client, without its secret.
func (v *View) Google(_ context.Context, a Asker) (GoogleClient, error) {
	if _, err := v.check(a); err != nil {
		return GoogleClient{}, err
	}
	return v.google()
}

// SetGoogle keeps a client, or changes the one there. The refusals are
// googleclient's.
func (v *View) SetGoogle(_ context.Context, a Asker, c googleclient.Client) (GoogleClient, error) {
	if _, err := v.check(a); err != nil {
		return GoogleClient{}, err
	}
	if err := googleclient.Save(v.in, c); err != nil {
		return GoogleClient{}, err
	}
	return v.google()
}

// RemoveGoogle forgets the client.
func (v *View) RemoveGoogle(_ context.Context, a Asker) (GoogleClient, error) {
	if _, err := v.check(a); err != nil {
		return GoogleClient{}, err
	}
	if err := googleclient.Remove(v.in); err != nil {
		return GoogleClient{}, err
	}
	return v.google()
}
