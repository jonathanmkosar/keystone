package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"keystone/internal/tenant"
	"keystone/internal/wikijobs"
)

// The command prints who wrote, and answers no when it was not only
// Keystone's agents. How the log is read is tested in internal/wikijobs;
// here its answer is made up. Every name and token is invented.
func TestWaymarksWritersSaysWhoWrote(t *testing.T) {
	in, id := testInstall(t)
	const token = "invented-admin-token"
	when := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	intake := wikijobs.Writer{Name: "keystone-intake", Keystone: true, Title: "Saving what Keystone learns", Did: map[string]int{"source.add": 2}, Spaces: []string{"home"}, First: when, Last: when}
	older := wikijobs.Writer{Name: "older-notes", Kind: "agent", Tool: "An older program", Did: map[string]int{"source.add": 1}, First: when, Last: when}
	itself := wikijobs.Writer{Name: "core", Waymarks: true, Did: map[string]int{"page.create": 1}, First: when, Last: when}
	reader := wikijobs.Writer{Name: "keystone-reader", Keystone: true, Did: map[string]int{"page.update": 1}, Outside: []string{"page.update"}, First: when, Last: when}

	var out bytes.Buffer
	var gotToken string
	var gotSince time.Time
	run := func(writers []wikijobs.Writer, args ...string) error {
		out.Reset()
		return runWaymarks(in, args, strings.NewReader(token+"\n"), &out, func(_ context.Context, s *tenant.Store, adminToken string, since time.Time) (wikijobs.WritersReport, error) {
			if s.TenantID() != id {
				t.Errorf("the log was read for %s", s.TenantID())
			}
			gotToken, gotSince = strings.TrimSpace(adminToken), since
			return wikijobs.WritersReport{Address: "http://127.0.0.1:7878", Since: since, Entries: 9, Writers: writers}, nil
		})
	}
	for name, c := range map[string]struct {
		writers []wikijobs.Writer
		yes     bool
		says    string
	}{
		"Keystone alone":          {[]wikijobs.Writer{itself, intake}, true, "Yes: only Keystone's own agents wrote"},
		"an older program too":    {[]wikijobs.Writer{intake, older}, false, "older-notes (NOT KEYSTONE'S, agent, An older program)"},
		"the reader wrote a page": {[]wikijobs.Writer{reader}, false, "NOT ITS WORK: page.update"},
		"nobody":                  {nil, false, "Nobody wrote in that time, so this shows nothing yet"},
		"Waymarks itself alone":   {[]wikijobs.Writer{itself}, false, "Only Waymarks itself wrote in that time"},
	} {
		err := run(c.writers, "writers", id, "2026-12-20T10:00:00Z")
		if c.yes && err != nil || !c.yes && !errors.Is(err, errNotOnlyKeystone) || !strings.Contains(out.String(), c.says) {
			t.Errorf("%s: %v\n%s", name, err, out.String())
		}
		if strings.Contains(out.String(), token) {
			t.Errorf("%s: the token was printed", name)
		}
	}
	if gotToken != token || !gotSince.Equal(time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("the log was read since %s", gotSince)
	}
	if err := run([]wikijobs.Writer{intake}, "writers", id); err != nil || !gotSince.IsZero() || !strings.Contains(out.String(), "the start of its audit log") {
		t.Errorf("with no time: %v\n%s", err, out.String())
	}
	if err := run([]wikijobs.Writer{intake}, "writers", id, "2026-12-20 15:04"); err != nil || !gotSince.Equal(time.Date(2026, 12, 20, 15, 4, 0, 0, time.Local)) {
		t.Errorf("a minute is read in this machine's time: %v, %s", err, gotSince)
	}
	for _, args := range [][]string{{}, {"writers"}, {"readers", id}, {"writers", id, "2026-12-10", "more"}} {
		if err := run(nil, args...); !errors.Is(err, errWaymarksUsage) {
			t.Errorf("%v: %v, want the usage", args, err)
		}
	}
	if err := run(nil, "writers", id, "last week"); err == nil || !strings.Contains(err.Error(), "is not a time") {
		t.Errorf("a time that does not read: %v", err)
	}
}
