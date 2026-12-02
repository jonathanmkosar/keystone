package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Every name, address, team and tag here is invented.
func TestTheAccessCommandsKeepWhatTheOwnerGives(t *testing.T) {
	const (
		email  = "test.person.one@example.test"
		domain = "example-team.cloudflareaccess.test"
		tag    = "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"
	)
	in, err := tenant.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	one, err := in.Create("Test Person One")
	if err != nil {
		t.Fatal(err)
	}
	two, err := in.Create("Test Person Two")
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runAccess(in, args, &out)
		return out.String(), err
	}

	// Nothing is set, and it cannot be switched on.
	out, err := run("access", "status")
	if err != nil || !strings.Contains(out, "Cloudflare Access: off") || !strings.Contains(out, "It cannot run yet") {
		t.Errorf("status on a new install: %v\n%s", err, out)
	}
	if _, err := run("access", "on"); err == nil {
		t.Error("it was switched on with no team domain and no audience tag")
	}

	// A person's email.
	if out, err := run("email", one.ID, " Test.Person.One@Example.Test"); err != nil || !strings.Contains(out, email) {
		t.Errorf("setting an email: %v\n%s", err, out)
	}
	if got, found, _ := in.ByEmail(email); !found || got.ID != one.ID {
		t.Error("the email does not find its person")
	}
	if _, err := run("email", two.ID, email); !errors.Is(err, tenant.ErrEmailTaken) {
		t.Errorf("the same email for a second person: %v", err)
	}
	if _, err := run("email", one.ID, "not an email"); err == nil {
		t.Error("something that is not an email was kept")
	}

	// The team domain and the tag, pasted with its scheme.
	if _, err := run("access", "set", "example-team.cloudflareaccess.test/a/path", tag); err == nil {
		t.Error("a team domain with a path was kept")
	}
	if out, err := run("access", "set", "https://Example-Team.cloudflareaccess.test/", tag); err != nil || !strings.Contains(out, "https://"+domain) {
		t.Errorf("setting the team domain and the tag: %v\n%s", err, out)
	}
	if out, err := run("access", "on"); err != nil || !strings.Contains(out, "with no password") {
		t.Errorf("switching it on: %v\n%s", err, out)
	}
	out, err = run("access", "status")
	for _, want := range []string{"Cloudflare Access: on", domain, tag, email, "(not set)"} {
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("status does not show %q: %v\n%s", want, err, out)
		}
	}
	// It is kept where the server reads it at its next start.
	kept, err := in.InstallValues(tenant.SettingsField)
	if err != nil || kept[accessSwitch] != "true" || kept[accessDomain] != domain || kept[accessTag] != tag {
		t.Errorf("keystone.json holds %v (%v)", kept, err)
	}

	if _, err := run("access", "off"); err != nil {
		t.Fatal(err)
	}
	if out, _ := run("access", "status"); !strings.Contains(out, "Cloudflare Access: off") || !strings.Contains(out, "It can run once it is switched on") {
		t.Errorf("status after off:\n%s", out)
	}
	if out, err := run("email", one.ID); err != nil || !strings.Contains(out, "no email now") {
		t.Errorf("taking an email away: %v\n%s", err, out)
	}
	if _, found, _ := in.ByEmail(email); found {
		t.Error("an email that was taken away still finds its person")
	}

	for _, bad := range [][]string{{"access"}, {"access", "set", domain}, {"access", "maybe"}, {"email"}, {"email", one.ID, email, "more"}} {
		if _, err := run(bad...); !errors.Is(err, errAccessUsage) {
			t.Errorf("%v: %v, want the usage", bad, err)
		}
	}
}
