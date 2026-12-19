package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"keystone/internal/tenant"
)

// tenant rename and tenant remove (decision 1030). Both are run with the
// server stopped. Removing a person is not undone, so it is asked for
// twice: with the id alone the command says who that is and removes
// nothing, and it removes them only when their name is given as well.

const personUsage = "tenant rename <tenant-id> <new name>\n" +
	"       tenant remove <tenant-id> [<their name>]   (with the id alone, says who that is and removes nothing; with their name, removes them for good. The server must be stopped)"

var errPersonUsage = errors.New("usage: " + personUsage)

var personID = regexp.MustCompile(`^[a-f0-9]{16}$`)

func personMain(in *tenant.Install, args []string) {
	if err := runPerson(in, args, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, errPersonUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

// runPerson runs "rename ..." or "remove ...": args[0] is the command.
func runPerson(in *tenant.Install, args []string, out io.Writer) error {
	if len(args) < 2 {
		return errPersonUsage
	}
	command, id, rest := args[0], args[1], strings.Join(args[2:], " ")
	people := in.Tenants()
	i := slices.IndexFunc(people, func(t tenant.Tenant) bool { return t.ID == id })
	switch command {
	case "rename":
		if rest == "" {
			return errPersonUsage
		}
		if i < 0 {
			return fmt.Errorf("there is no tenant %s", id)
		}
		t, err := in.Rename(id, rest)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Tenant %s was %q and is now %q. A server that was running keeps the old name until it is started again.\n", t.ID, people[i].Name, t.Name)
		return nil
	case "remove":
		if i < 0 {
			return removeLeftover(in, id, rest, out)
		}
		t := people[i]
		if rest == "" {
			return describeRemoval(in, t, out)
		}
		if rest != t.Name {
			return fmt.Errorf("tenant %s is %q, not %q, so nothing was removed", t.ID, t.Name, rest)
		}
		res, err := in.Remove(id)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed tenant %s (%s): their entry in the list, their email, and their folder with their database, files and keys.\n", t.ID, t.Name)
		reportRemoval(res, out)
		return nil
	}
	return errPersonUsage
}

// describeRemoval says who a removal would take and what of theirs is on
// disk. It reads sizes only, never what a file holds.
func describeRemoval(in *tenant.Install, t tenant.Tenant, out io.Writer) error {
	files, bytes, err := folderSize(filepath.Join(in.Dir(), "tenants", t.ID))
	if err != nil {
		return err
	}
	emails, err := in.Emails()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Tenant %s is %q, added %s.\n", t.ID, t.Name, t.Created.Format("2006-01-02 15:04"))
	noun := "files"
	if files == 1 {
		noun = "file"
	}
	fmt.Fprintf(out, "Their folder holds %d %s, %s.\n", files, noun, sizeText(bytes))
	if emails[t.ID] != "" {
		fmt.Fprintln(out, "They have an email for Cloudflare Access, which would go too.")
	}
	fmt.Fprintln(out, "Nothing was removed. Removing them is not undone: make a backup first if anything of theirs may be wanted.")
	fmt.Fprintln(out, "To remove them for good, with the server stopped, give their name as well:")
	fmt.Fprintf(out, "\n    go run ./tools/tenant remove %s %q\n", t.ID, t.Name)
	return nil
}

// removeLeftover handles an id that is not on the list: nobody, or the
// folder a removal that was cut short left behind, which is deleted when
// the id is given a second time.
func removeLeftover(in *tenant.Install, id, confirm string, out io.Writer) error {
	if !personID.MatchString(id) {
		return fmt.Errorf("%q is not a tenant id", id)
	}
	if info, err := os.Lstat(filepath.Join(in.Dir(), "tenants", id)); err != nil || !info.IsDir() {
		return fmt.Errorf("there is no tenant %s", id)
	}
	if confirm != id {
		return fmt.Errorf("tenant %s is not on the list, and a folder of that name is in the data folder, as a removal that was cut short leaves it. Nothing was removed. To delete the folder, give the id twice: go run ./tools/tenant remove %s %s", id, id, id)
	}
	res, err := in.RemoveLeftover(id)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Removed the folder of %s, which was not on the list.\n", id)
	reportRemoval(res, out)
	return nil
}

func reportRemoval(res tenant.Removed, out io.Writer) {
	if res.Leftover != "" {
		fmt.Fprintf(out, "Their folder was moved aside and could not be deleted: %s. Nothing reads it. Delete it by hand.\n", res.Leftover)
	}
	fmt.Fprintln(out, "Backups of them are not removed, wherever they were written; neither is anything the admin keeps for them, such as a search provider, which the admin's screen lists as for a person who is gone.")
}

// folderSize counts the files under folder and their bytes.
func folderSize(folder string) (files int, bytes int64, err error) {
	err = filepath.WalkDir(folder, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		files++
		bytes += info.Size()
		return nil
	})
	return files, bytes, err
}

func sizeText(bytes int64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30))
	case bytes >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1<<20))
	case bytes >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(bytes)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", bytes)
}
