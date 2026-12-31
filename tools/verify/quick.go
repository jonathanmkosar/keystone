package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"keystone/internal/project"
)

// quickChecks are the checks of the quick gate, `verify -quick`: what must
// be green before a commit and before a release. The full list runs after
// the release (decision 1004). The quick gate is the build, vet, the tests
// (Go runs again only the packages a change reaches), the checks that read
// the tree, the checks on tenant isolation and the fixed rules, which are
// never left for later, and the sub-agents check, which is the one that
// sees when the tools' words no longer fit a small model's window. The two
// on the settings screen and the notices take three seconds together, and
// each was once found red only after a release (P22-09, P22-10).
var quickChecks = map[string]bool{
	"build":                    true,
	"vet":                      true,
	"tests":                    true,
	"settings registry":        true,
	"plan items":               true,
	"state":                    true,
	"docs":                     true,
	"no secrets":               true,
	"tenant isolation":         true,
	"one way to walk people":   true,
	"stores by their adapters": true,
	"fixed rules":              true,
	"no keys in output":        true,
	"sub-agents":               true,
	"settings at a glance":     true,
	"notices":                  true,
}

// neverLeftForLater are the checks the quick gate may not drop.
var neverLeftForLater = []string{"no secrets", "tenant isolation", "fixed rules", "no keys in output"}

// chosen is the checks a run makes: all of them, or the quick gate's.
func chosen(all []check, quick bool) []check {
	if !quick {
		return all
	}
	var some []check
	for _, c := range all {
		if quickChecks[c.name] {
			some = append(some, c)
		}
	}
	return some
}

// fullRecord is what the last full run left in bin/verify-full.txt: the
// tree it ran on, when, and how it ended. bin/ is not in the repository, so
// the record is this checkout's own.
type fullRecord struct {
	Green  bool
	Commit string
	When   string
	Passed string
	Failed []string
}

func recordPath(root string) string { return filepath.Join(root, "bin", "verify-full.txt") }

func (r fullRecord) text() string {
	result := "red"
	if r.Green {
		result = "green"
	}
	lines := []string{"result: " + result, "commit: " + r.Commit, "when: " + r.When, "passed: " + r.Passed}
	if len(r.Failed) > 0 {
		lines = append(lines, "failed: "+strings.Join(r.Failed, ", "))
	}
	return strings.Join(lines, "\n") + "\n"
}

// parseRecord reads a record back. ok is false when the text is not one.
func parseRecord(text string) (r fullRecord, ok bool) {
	seen := false
	for _, line := range strings.Split(text, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), ": ")
		if !found {
			continue
		}
		switch key {
		case "result":
			if value != "green" && value != "red" {
				return fullRecord{}, false
			}
			r.Green, seen = value == "green", true
		case "commit":
			r.Commit = value
		case "when":
			r.When = value
		case "passed":
			r.Passed = value
		case "failed":
			r.Failed = strings.Split(value, ", ")
		}
	}
	return r, seen
}

// writeRecord keeps how a full run ended. A record that cannot be written
// is said and does not fail the run.
func writeRecord(root string, failed []string, total int, now time.Time) {
	r := fullRecord{
		Green:  len(failed) == 0,
		Commit: treeName(root),
		When:   now.Format(time.RFC3339),
		Passed: fmt.Sprintf("%d of %d", total-len(failed), total),
		Failed: failed,
	}
	err := os.MkdirAll(filepath.Dir(recordPath(root)), 0o755)
	if err == nil {
		err = os.WriteFile(recordPath(root), []byte(r.text()), 0o644)
	}
	if err != nil {
		fmt.Printf("The full run's record was not kept: %v\n", err)
	}
}

// treeName is the commit a run was made on, and whether the tree held
// changes that are not in it.
func treeName(root string) string {
	head, err := project.Run(root, "git", "rev-parse", "--short", "HEAD")
	if err != nil {
		return "unknown"
	}
	name := strings.TrimSpace(head)
	if out, err := project.Run(root, "git", "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		name += " with changes not committed"
	}
	return name
}

// heldByARedFullRun says why the quick gate does not pass while the last
// full run on record was red: what a full run found is put right on a full
// run, not waved through by a shorter one. Empty when nothing holds it.
func heldByARedFullRun(root string) string {
	raw, err := os.ReadFile(recordPath(root))
	if err != nil {
		return ""
	}
	r, ok := parseRecord(string(raw))
	if !ok || r.Green {
		return ""
	}
	return fmt.Sprintf("The last full run was red: %s on %s, at %s, failing %s.\nThe quick gate does not pass until a full run, go run ./tools/verify, is green again.",
		r.Passed, r.Commit, r.When, strings.Join(r.Failed, ", "))
}
