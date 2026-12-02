package tenant

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A person's email (P2-06): the address Cloudflare Access knows them by,
// which is how a verified Access token finds its one person. It is the
// install's record of who signs in as whom, not the person's own data, so
// it is kept in keystone.json beside the list of people, in "emails", an
// object of tenant id to address. It is not part of a person's entry: a
// backup carries that entry, and a restore must not bring an old address
// back with it.
//
// An address belongs to one person at most. That is what lets it choose a
// tenant: SetEmail refuses an address another person has, and ByEmail
// finds nobody when the file has been edited by hand to give two people
// the same one.
//
// Each read takes keystone.json from disk, as the install's setting values
// do, so an address set from the command line is seen by a running server.

// EmailsField is the field of keystone.json the addresses are kept in.
const EmailsField = "emails"

// maxEmailBytes is the longest address a mail server takes.
const maxEmailBytes = 254

// ErrEmailTaken is an address another person already has.
var ErrEmailTaken = errors.New("another person already has that email")

// CleanEmail returns an address as it is kept and compared: trimmed and in
// lower case. It refuses what is plainly not an address; it does not try
// to say what a mail server would take.
func CleanEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndexByte(email, '@')
	switch {
	case email == "":
		return "", errors.New("the email is empty")
	case len(email) > maxEmailBytes:
		return "", fmt.Errorf("an email is at most %d bytes", maxEmailBytes)
	case at < 1 || at == len(email)-1 || strings.Count(email, "@") != 1:
		return "", errors.New("an email is a name, an @ and a domain")
	case strings.ContainsAny(email, " \t\r\n<>,;\"") || !strings.Contains(email[at:], "."):
		return "", errors.New("that does not read as an email")
	}
	return email, nil
}

// Emails returns each person's address, by tenant id, as keystone.json
// holds them now. A person with none is not in it, and neither is an
// address kept for an id that is no longer a person.
func (in *Install) Emails() (map[string]string, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.readEmails()
}

// ByEmail finds the one person with this address. It finds nobody for an
// address no person has, one that is not an address, and one that two
// people have.
func (in *Install) ByEmail(email string) (Tenant, bool, error) {
	email, err := CleanEmail(email)
	if err != nil {
		return Tenant{}, false, nil
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	emails, err := in.readEmails()
	if err != nil {
		return Tenant{}, false, err
	}
	var found []Tenant
	for _, t := range in.tenants {
		if emails[t.ID] == email {
			found = append(found, t)
		}
	}
	if len(found) != 1 {
		return Tenant{}, false, nil
	}
	return found[0], true, nil
}

// SetEmail gives the person an address, or with "" takes theirs away. An
// address another person has is ErrEmailTaken.
func (in *Install) SetEmail(id, email string) error {
	if email != "" {
		var err error
		if email, err = CleanEmail(email); err != nil {
			return err
		}
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	known := false
	for _, t := range in.tenants {
		known = known || t.ID == id
	}
	if !known {
		return fmt.Errorf("there is no tenant %s", id)
	}
	emails, err := in.readEmails()
	if err != nil {
		return err
	}
	for other, have := range emails {
		if other != id && have == email {
			return ErrEmailTaken
		}
	}
	if email == "" {
		delete(emails, id)
	} else {
		emails[id] = email
	}
	raw, err := json.Marshal(emails)
	if err != nil {
		return err
	}
	had, kept := in.other[EmailsField]
	in.other[EmailsField] = raw
	in.savingEmails = true // so the save's own read of the disk does not put the old ones back
	err = in.save()
	in.savingEmails = false
	if err != nil {
		if kept {
			in.other[EmailsField] = had
		} else {
			delete(in.other, EmailsField)
		}
	}
	return err
}

// readEmails reads the addresses from keystone.json on disk, cleaned, for
// the people this install has. The caller holds in.mu.
func (in *Install) readEmails() (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(in.dir, registryFile))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	// Fields another program wrote since the install was opened are kept by
	// the next save, as readValues keeps them: SetEmail's save must not
	// write an older copy of the install's settings back.
	var all map[string]json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", registryFile, err)
	}
	for k, v := range all {
		if k != "tenants" && k != "version" {
			in.other[k] = v
		}
	}
	if err := in.emailsFromDisk(raw); err != nil {
		return nil, err
	}
	kept := map[string]string{}
	if v, ok := in.other[EmailsField]; ok {
		if err := json.Unmarshal(v, &kept); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", registryFile, EmailsField, err)
		}
	}
	emails := map[string]string{}
	for _, t := range in.tenants {
		if clean, err := CleanEmail(kept[t.ID]); err == nil {
			emails[t.ID] = clean
		}
	}
	return emails, nil
}

// emailsFromDisk takes the addresses from keystone.json as read from disk
// into what the next save writes, so an address set by another program is
// never written over with an older one. mergeFromDisk calls it before
// every save; SetEmail's own save is the one that skips it.
func (in *Install) emailsFromDisk(raw []byte) error {
	if in.savingEmails {
		return nil
	}
	var disk map[string]json.RawMessage
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("%s: %w", registryFile, err)
	}
	if v, ok := disk[EmailsField]; ok && string(v) != "null" {
		in.other[EmailsField] = v
	} else {
		delete(in.other, EmailsField)
	}
	return nil
}
