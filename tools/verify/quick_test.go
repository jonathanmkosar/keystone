package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheQuickGateIsRealChecksAndKeepsTheOnesNeverLeftForLater(t *testing.T) {
	names := map[string]bool{}
	for _, c := range checks {
		names[c.name] = true
	}
	for name := range quickChecks {
		if !names[name] {
			t.Errorf("the quick gate names %q, which is not a check", name)
		}
	}
	for _, name := range neverLeftForLater {
		if !quickChecks[name] {
			t.Errorf("the quick gate leaves %q for later", name)
		}
	}
	quick := chosen(checks, true)
	if len(quick) != len(quickChecks) {
		t.Errorf("the quick gate runs %d checks, want %d", len(quick), len(quickChecks))
	}
	var order []string
	for _, c := range checks {
		if quickChecks[c.name] {
			order = append(order, c.name)
		}
	}
	var got []string
	for _, c := range quick {
		got = append(got, c.name)
	}
	if !slices.Equal(got, order) {
		t.Errorf("the quick gate runs %v, want the full run's order %v", got, order)
	}
	if len(chosen(checks, false)) != len(checks) {
		t.Error("a full run does not run every check")
	}
}

func TestAFullRunsRecordIsReadBack(t *testing.T) {
	red := fullRecord{Green: false, Commit: "abc1234 with changes not committed", When: "2026-12-02T18:30:00-08:00", Passed: "48 of 50", Failed: []string{"tests", "load test"}}
	got, ok := parseRecord(red.text())
	if !ok || got.Green || got.Commit != red.Commit || got.When != red.When || got.Passed != red.Passed || !slices.Equal(got.Failed, red.Failed) {
		t.Errorf("a red record read back as %+v, %v", got, ok)
	}
	green := fullRecord{Green: true, Commit: "abc1234", When: "2026-12-02T18:30:00-08:00", Passed: "50 of 50"}
	got, ok = parseRecord(green.text())
	if !ok || !got.Green || len(got.Failed) != 0 {
		t.Errorf("a green record read back as %+v, %v", got, ok)
	}
	for _, text := range []string{"", "nothing of the kind", "result: maybe\n"} {
		if _, ok := parseRecord(text); ok {
			t.Errorf("%q was read as a record", text)
		}
	}
}

func TestARedFullRunHoldsTheQuickGateUntilAGreenOne(t *testing.T) {
	root := t.TempDir()
	if held := heldByARedFullRun(root); held != "" {
		t.Errorf("with no record the quick gate is held: %s", held)
	}
	writeRecord(root, []string{"load test"}, 50, time.Date(2026, 12, 2, 18, 30, 0, 0, time.UTC))
	held := heldByARedFullRun(root)
	for _, want := range []string{"49 of 50", "load test", "go run ./tools/verify"} {
		if !strings.Contains(held, want) {
			t.Errorf("held by a red run says %q, without %q", held, want)
		}
	}
	writeRecord(root, nil, 50, time.Date(2026, 12, 2, 18, 40, 0, 0, time.UTC))
	if held := heldByARedFullRun(root); held != "" {
		t.Errorf("after a green full run the quick gate is still held: %s", held)
	}
	if err := os.WriteFile(filepath.Join(root, "bin", "verify-full.txt"), []byte("not a record"), 0o644); err != nil {
		t.Fatal(err)
	}
	if held := heldByARedFullRun(root); held != "" {
		t.Errorf("a file that is not a record holds the quick gate: %s", held)
	}
}
