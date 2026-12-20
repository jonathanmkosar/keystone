package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"keystone/internal/tenant"
	"keystone/internal/wikijobs"
)

// The waymarks command (P12-01, decision 1073) reads the audit log of a
// tenant's Waymarks and says who wrote there, which is the proof of the
// cutover: only Keystone's own agents write for the person. An
// administrator's Waymarks token is read from standard input, used for the
// reads, and not kept. It writes nothing, here or there. The steps around
// it are docs/runbooks/waymarks-cutover.md.

const waymarksUsage = "tenant waymarks writers <tenant-id> [since]   (who wrote in the tenant's Waymarks, from its audit log; since is 2026-12-20 or \"2026-12-20 15:04\"; an administrator's Waymarks token is read from standard input)"

var (
	errWaymarksUsage = errors.New("usage: " + waymarksUsage)
	// errNotOnlyKeystone is the answer no, after the report is printed.
	errNotOnlyKeystone = errors.New("not shown: only Keystone's agents writing")
)

func waymarksMain(in *tenant.Install, args []string) {
	if st, err := os.Stdin.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		fmt.Fprintln(os.Stderr, "Paste an administrator's Waymarks token and press Enter. It shows on the screen; on a Mac, pbpaste | before the command keeps it off.")
	}
	err := runWaymarks(in, args, os.Stdin, os.Stdout, wikijobs.Writers)
	if errors.Is(err, errWaymarksUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		if !errors.Is(err, errNotOnlyKeystone) {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}

// sinceWhen reads a day or a minute in this machine's time zone, or a whole
// RFC 3339 time.
func sinceWhen(text string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04"} {
		if at, err := time.ParseInLocation(layout, text, time.Local); err == nil {
			return at, nil
		}
	}
	if at, err := time.Parse(time.RFC3339, text); err == nil {
		return at, nil
	}
	return time.Time{}, fmt.Errorf("%q is not a time such as 2026-12-20 or \"2026-12-20 15:04\"", text)
}

// runWaymarks is the command. read is wikijobs.Writers, or a test's stand-in
// for it, so this folder's tests need no network.
func runWaymarks(in *tenant.Install, args []string, stdin io.Reader, out io.Writer, read func(ctx context.Context, s *tenant.Store, adminToken string, since time.Time) (wikijobs.WritersReport, error)) error {
	if len(args) < 2 || len(args) > 3 || args[0] != "writers" {
		return errWaymarksUsage
	}
	var since time.Time
	if len(args) == 3 {
		var err error
		if since, err = sinceWhen(args[2]); err != nil {
			return err
		}
	}
	s, err := in.Store(args[1])
	if err != nil {
		return err
	}
	defer s.Close()
	line, err := bufio.NewReader(io.LimitReader(stdin, 1<<12)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	got, err := read(context.Background(), s, line, since)
	if err != nil {
		return err
	}
	printWriters(out, got)
	if !got.OnlyKeystone() {
		return errNotOnlyKeystone
	}
	return nil
}

func printWriters(out io.Writer, r wikijobs.WritersReport) {
	const minute = "2006-01-02 15:04"
	from := "the start of its audit log"
	if !r.Since.IsZero() {
		from = r.Since.Local().Format(minute)
	}
	fmt.Fprintf(out, "Waymarks at %s, from %s: %d entries read.\n\n", r.Address, from, r.Entries)
	for _, w := range r.Writers {
		what := "NOT KEYSTONE'S"
		switch {
		case w.Waymarks:
			what = "Waymarks itself"
		case w.Keystone:
			what = "Keystone: " + w.Title
		case w.Kind != "" && w.Tool != "":
			what += ", " + w.Kind + ", " + w.Tool
		case w.Kind != "":
			what += ", " + w.Kind
		}
		fmt.Fprintf(out, "%s (%s)\n", w.Name, what)
		var did []string
		for action, n := range w.Did {
			did = append(did, fmt.Sprintf("%s %d", action, n))
		}
		sort.Strings(did)
		fmt.Fprintf(out, "  wrote: %s\n", strings.Join(did, ", "))
		if len(w.Spaces) > 0 {
			fmt.Fprintf(out, "  in: %s\n", strings.Join(w.Spaces, ", "))
		}
		fmt.Fprintf(out, "  first %s, last %s\n", w.First.Local().Format(minute), w.Last.Local().Format(minute))
		if len(w.Outside) > 0 {
			fmt.Fprintf(out, "  NOT ITS WORK: %s\n", strings.Join(w.Outside, ", "))
		}
		fmt.Fprintln(out)
	}
	switch {
	case len(r.Writers) == 0:
		fmt.Fprintln(out, "Nobody wrote in that time, so this shows nothing yet. Tell Keystone something to remember in a chat, and run it again.")
	case !r.OnlyKeystone() && len(r.Writers) == 1 && r.Writers[0].Waymarks:
		fmt.Fprintln(out, "Only Waymarks itself wrote in that time, so this shows nothing yet. Tell Keystone something to remember in a chat, and run it again.")
	case r.OnlyKeystone():
		fmt.Fprintln(out, "Yes: only Keystone's own agents wrote, each doing its own work.")
	default:
		fmt.Fprintln(out, "No: something other than Keystone's agents at their own work wrote. If it was you, by hand in Waymarks, that is as it should be. If it is a program you meant to switch off, revoke its token in Waymarks and run this again from now.")
	}
	fmt.Fprintln(out, "Waymarks leaves out sensitive spaces this administrator is not let into.")
}
