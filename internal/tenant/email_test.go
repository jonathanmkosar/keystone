package tenant

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Invented addresses.
const (
	emailA = "test.person.one@example.test"
	emailB = "test.person.two@example.test"
)

func TestAnEmailFindsItsOnePerson(t *testing.T) {
	in, a, b := twoTenants(t)
	if _, found, err := in.ByEmail(emailA); err != nil || found {
		t.Fatalf("before any email is set: found %v, %v", found, err)
	}
	if err := in.SetEmail(a.TenantID(), "  Test.Person.One@Example.Test "); err != nil {
		t.Fatal(err)
	}
	if err := in.SetEmail(b.TenantID(), emailB); err != nil {
		t.Fatal(err)
	}
	for email, want := range map[string]string{emailA: a.TenantID(), "TEST.PERSON.ONE@EXAMPLE.TEST": a.TenantID(), emailB: b.TenantID()} {
		got, found, err := in.ByEmail(email)
		if err != nil || !found || got.ID != want {
			t.Errorf("%s found %q (%v, %v), want %s", email, got.ID, found, err, want)
		}
	}
	for _, email := range []string{"nobody.here@example.test", "", "test.person.one", "@example.test", emailA + ".elsewhere"} {
		if got, found, _ := in.ByEmail(email); found {
			t.Errorf("%q found %s", email, got.ID)
		}
	}
	emails, err := in.Emails()
	if err != nil || len(emails) != 2 || emails[a.TenantID()] != emailA {
		t.Errorf("the emails are %v (%v)", emails, err)
	}

	// An address belongs to one person.
	if err := in.SetEmail(b.TenantID(), "TEST.person.one@example.test"); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("person one's email for person two: %v, want ErrEmailTaken", err)
	}
	if got, _, _ := in.ByEmail(emailB); got.ID != b.TenantID() {
		t.Error("a refused change took person two's own email away")
	}
	// A person may be given their own again.
	if err := in.SetEmail(a.TenantID(), emailA); err != nil {
		t.Errorf("a person's own email set again: %v", err)
	}
	// Cleared, it finds nobody, and is free for someone else.
	if err := in.SetEmail(a.TenantID(), ""); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := in.ByEmail(emailA); found {
		t.Error("a cleared email still finds its person")
	}
	if err := in.SetEmail(b.TenantID(), emailA); err != nil {
		t.Errorf("a cleared email could not be given to another person: %v", err)
	}

	for _, bad := range []string{"no-at-sign", "two@@example.test", "a@b", "has space@example.test", "<x@example.test>"} {
		if err := in.SetEmail(a.TenantID(), bad); err == nil {
			t.Errorf("%q was taken as an email", bad)
		}
	}
	if err := in.SetEmail("0000000000000000", emailB); err == nil {
		t.Error("an email was set for a tenant that does not exist")
	}
}

func TestAnEmailTwoPeopleHaveFindsNobody(t *testing.T) {
	in, a, b := twoTenants(t)
	// Someone edits keystone.json by hand and gives both people one address.
	file := filepath.Join(in.Dir(), registryFile)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	all[EmailsField], _ = json.Marshal(map[string]string{a.TenantID(): emailA, b.TenantID(): emailA, "ffffffffffffffff": emailB})
	raw, _ = json.Marshal(all)
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, found, err := in.ByEmail(emailA); err != nil || found {
		t.Errorf("an email two people have found %s (%v)", got.ID, err)
	}
	// An address kept for an id that is no person finds nobody either.
	if got, found, _ := in.ByEmail(emailB); found {
		t.Errorf("an email kept for nobody found %s", got.ID)
	}
}

func TestAnEmailSetByAnotherProgramIsSeenAndKept(t *testing.T) {
	in, a, _ := twoTenants(t)
	// The command line opens the same folder while the server runs.
	other, err := OpenWithKeeper(in.Dir(), in.keeper)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.SetEmail(a.TenantID(), emailA); err != nil {
		t.Fatal(err)
	}
	// The server sees it without a restart.
	if got, found, err := in.ByEmail(emailA); err != nil || !found || got.ID != a.TenantID() {
		t.Fatalf("the running install does not see it: %v %v", found, err)
	}
	// A second address set elsewhere, then a save here that has not read
	// since: a change to the install's settings must not write the old
	// emails back.
	if err := other.SetEmail(a.TenantID(), emailB); err != nil {
		t.Fatal(err)
	}
	in.mu.Lock()
	err = in.save()
	in.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if got, found, _ := in.ByEmail(emailB); !found || got.ID != a.TenantID() {
		t.Error("a save by the running install wrote an older email back")
	}
	if _, found, _ := in.ByEmail(emailA); found {
		t.Error("the email that was replaced still finds its person")
	}
	// The emails survive a change to the install's settings, and the
	// settings survive a change to the emails.
	if err := in.ChangeInstallValues(SettingsField, func(v map[string]string) error { v["server.page_limit"] = "50"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := other.ByEmail(emailB); !found {
		t.Error("a change to the install's settings dropped the emails")
	}
	if err := other.SetEmail(a.TenantID(), emailA); err != nil {
		t.Fatal(err)
	}
	if v, _ := other.InstallValues(SettingsField); v["server.page_limit"] != "50" {
		t.Error("setting an email dropped the install's settings")
	}
}
