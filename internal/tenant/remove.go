package tenant

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Renaming and removing a person, from the command line (decision 1030).
// Both are done with the server stopped: a running server holds its own
// copy of the list.

// ErrNoTenant is wrapped by the error for an id that is no person of this
// install.
var ErrNoTenant = errors.New("no such tenant")

// cleanName returns a person's name as it is kept, or refuses it.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxNameLength {
		return "", fmt.Errorf("a tenant's name is 1 to %d characters", maxNameLength)
	}
	return name, nil
}

// Rename gives a person another name. The name is a label: the id, the
// folder and everything in it stay as they are.
func (in *Install) Rename(id, name string) (Tenant, error) {
	name, err := cleanName(name)
	if err != nil {
		return Tenant{}, err
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	i := slices.IndexFunc(in.tenants, func(t Tenant) bool { return t.ID == id })
	if i < 0 {
		return Tenant{}, fmt.Errorf("there is no tenant %s: %w", id, ErrNoTenant)
	}
	// The other fields of keystone.json are taken as they are on disk now,
	// so this save writes no older copy of them back.
	if _, err := in.readEmails(); err != nil {
		return Tenant{}, err
	}
	before := in.tenants[i].Name
	in.tenants[i].Name = name
	if err := in.save(); err != nil {
		in.tenants[i].Name = before
		return Tenant{}, err
	}
	return in.tenants[i], nil
}

// Removed is what Remove did.
type Removed struct {
	// Tenant is the entry that was taken off the list. For a folder that
	// was not on the list it holds the id alone.
	Tenant Tenant
	// Leftover names the person's folder, moved aside, when it could not be
	// deleted. Nothing reads it, and it can be deleted by hand.
	Leftover string
}

// Remove takes a person off the install for good: their entry in the list,
// their email, and their folder with their database, files, artifacts and
// keys. It needs no key and reads nothing of theirs. It is not undone; a
// backup made before it is the only way back.
//
// The entry goes first and the folder second, so a removal that is cut
// short leaves a folder the list does not name, which nothing opens, and
// never a name on the list with no folder, which would stop the install
// from opening. RemoveLeftover finishes such a removal.
//
// Backups of the person, wherever they were written, are not touched.
func (in *Install) Remove(id string) (Removed, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	i := slices.IndexFunc(in.tenants, func(t Tenant) bool { return t.ID == id })
	if i < 0 || !idShape.MatchString(id) {
		return Removed{}, fmt.Errorf("there is no tenant %s: %w", id, ErrNoTenant)
	}
	res := Removed{Tenant: in.tenants[i]}
	emails, err := in.readEmails()
	if err != nil {
		return Removed{}, err
	}
	hadEmails, keptEmails := in.other[EmailsField]
	delete(emails, id)
	raw, err := json.Marshal(emails)
	if err != nil {
		return Removed{}, err
	}
	before := slices.Clone(in.tenants)
	save := func() error {
		// The save's own read of the disk must not put the entry or the
		// email back.
		in.removing, in.savingEmails = id, true
		defer func() { in.removing, in.savingEmails = "", false }()
		return in.save()
	}
	putBack := func() {
		in.tenants = before
		if keptEmails {
			in.other[EmailsField] = hadEmails
		} else {
			delete(in.other, EmailsField)
		}
	}
	in.tenants = slices.Delete(slices.Clone(in.tenants), i, i+1)
	if keptEmails {
		in.other[EmailsField] = raw
	}
	if err := save(); err != nil {
		putBack()
		return Removed{}, fmt.Errorf("tenant %s: the list could not be saved, so nothing was removed: %w", id, err)
	}
	aside, err := in.moveAside(id)
	if err != nil {
		putBack()
		if serr := save(); serr != nil {
			return Removed{}, fmt.Errorf("tenant %s: its folder could not be moved aside (%v), and it could not be put back on the list: %w", id, err, serr)
		}
		return Removed{}, fmt.Errorf("tenant %s: its folder could not be moved aside, which happens when the server has it open, so nothing was removed. Stop the server and remove again: %w", id, err)
	}
	in.forget(id)
	res.Leftover = in.removeWaymarks(id)
	if err := os.RemoveAll(aside); err != nil {
		res.Leftover = aside
	}
	return res, nil
}

// RemoveLeftover deletes the folder of a person who is not on the list, as
// a removal that was cut short leaves it. A person on the list is refused:
// Remove is for them.
func (in *Install) RemoveLeftover(id string) (Removed, error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if !idShape.MatchString(id) {
		return Removed{}, fmt.Errorf("%q is not a tenant id: %w", id, ErrNoTenant)
	}
	// The list as it is on disk now: a person another process added is not
	// a leftover.
	if err := in.mergeFromDisk(); err != nil {
		return Removed{}, err
	}
	if slices.ContainsFunc(in.tenants, func(t Tenant) bool { return t.ID == id }) {
		return Removed{}, fmt.Errorf("tenant %s is on the list, so its folder is no leftover", id)
	}
	if info, err := os.Lstat(filepath.Join(in.dir, "tenants", id)); err != nil || !info.IsDir() {
		return Removed{}, fmt.Errorf("there is no tenant %s, and no folder of that name: %w", id, ErrNoTenant)
	}
	res := Removed{Tenant: Tenant{ID: id}}
	aside, err := in.moveAside(id)
	if err != nil {
		return Removed{}, fmt.Errorf("the folder of %s could not be moved aside, which happens when a program has it open: %w", id, err)
	}
	in.forget(id)
	res.Leftover = in.removeWaymarks(id)
	if err := os.RemoveAll(aside); err != nil {
		res.Leftover = aside
	}
	return res, nil
}

// WaymarksFolder is the folder, in the data folder, of the Waymarks Keystone
// runs for its people: <id> is an instance's own data folder, with what
// Keystone keeps about it in files named after the id beside it
// (internal/knowledge/waymarks/keeper).
const WaymarksFolder = "waymarks"

// removeWaymarks deletes the Waymarks Keystone ran for a person who is gone,
// and returns what it could not delete, or "".
func (in *Install) removeWaymarks(id string) string {
	at := filepath.Join(in.dir, WaymarksFolder, id)
	for _, end := range []string{"", ".new", ".json", ".json.tmp", ".pid"} {
		if os.RemoveAll(at+end) != nil {
			return at + end
		}
	}
	return ""
}

// moveAside renames a person's folder to a name nothing opens, in one
// step, and returns it. The caller holds in.mu.
func (in *Install) moveAside(id string) (string, error) {
	tenants := filepath.Join(in.dir, "tenants")
	aside, err := os.MkdirTemp(tenants, "."+id+".removed-")
	if err != nil {
		return "", err
	}
	// The name is what is wanted, not the folder: a rename onto an empty
	// folder is refused on Windows.
	if err := os.Remove(aside); err != nil {
		return "", err
	}
	if err := os.Rename(filepath.Join(tenants, id), aside); err != nil {
		return "", err
	}
	return aside, nil
}

// forget drops what this process holds for a person who is gone. The
// caller holds in.mu.
func (in *Install) forget(id string) {
	delete(in.vaults, id)
	in.forgetKeys(id)
}

// dropRemoved takes off the list in memory each person that keystone.json
// on disk no longer lists and whose folder is gone: one removed by another
// process, as the command line removes a person. Without it this process's
// next save would list them again, with no folder, and the install would
// not open. A person the disk still lists, or whose folder is there, is
// kept whatever else is wrong. The caller holds in.mu.
func (in *Install) dropRemoved(onDisk map[string]bool) {
	in.tenants = slices.DeleteFunc(in.tenants, func(t Tenant) bool {
		if onDisk[t.ID] {
			return false
		}
		_, err := os.Lstat(filepath.Join(in.dir, "tenants", t.ID))
		return errors.Is(err, os.ErrNotExist)
	})
}
