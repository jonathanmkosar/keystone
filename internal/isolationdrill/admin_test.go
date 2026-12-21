package isolationdrill

import (
	"strings"
	"testing"

	"keystone/internal/adminaccount"
	"keystone/internal/signin"
)

func drillAdmin(dir, password string) (string, error) {
	o, err := signin.Defaults()
	if err != nil {
		return "", err
	}
	db, err := adminaccount.Open(dir)
	if err != nil {
		return "", err
	}
	defer db.Close()
	acc, err := db.AddAccount("Drill Admin")
	if err != nil {
		return "", err
	}
	return acc.ID, db.SetPassword(acc.ID, password, o)
}

// TestTheAdminSeesNothing is the admin's drill, P15-05's proof: no mark of a
// person's chats, titles, files, memory, traces or audit log is in any admin
// route's reply or in any line of the server's log. Run it with -v to see
// each call and how it ended.
func TestTheAdminSeesNothing(t *testing.T) {
	r, err := RunAdmin(drillAdmin)
	if err != nil {
		t.Fatal(err)
	}
	areas := map[string]int{}
	for _, a := range r.Attempts {
		areas[a.Area]++
		t.Logf("%-18s %s\n%20s-> %s", a.Area, a.Tried, "", a.Result)
	}
	for _, area := range []string{AreaPremise, AreaAdmin, AreaDoor, AreaLog} {
		if areas[area] == 0 {
			t.Errorf("the drill tried nothing in its part %q", area)
		}
	}
	t.Logf("%d tries: %v", len(r.Attempts), areas)
	if len(r.Reached) > 0 {
		t.Errorf("the admin, or the server's log, was given something of a person's:\n%s", strings.Join(r.Reached, "\n"))
	}
}

// TestTheDrillFindsAMark holds the drill's own eyes: a mark in a reply, the
// id of a person's chat in a reply, and a mark in a line of the log are each
// reported, and the line is reported without the mark.
func TestTheDrillFindsAMark(t *testing.T) {
	g := &rig{report: &Report{}, marks: map[string]string{}, suffix: runSuffix()}
	g.first.chatA = "00d1a2b3c4e5f607"
	d := &adminDrill{rig: g}
	mark := g.mark("chat-title")

	d.judgeAdmin(AreaAdmin, "GET people", "200", `{"people":[{"name":"Drill Person One"}]}`, "")
	if n := g.judgeLog("the server's log", []string{"a line of numbers", ""}); n != 0 || len(g.report.Reached) != 0 {
		t.Fatalf("the drill found something in nothing: %v", g.report.Reached)
	}
	d.judgeAdmin(AreaAdmin, "GET people", "200", `{"last":"`+strings.ToUpper(mark)+`"}`, "")
	d.judgeAdmin(AreaAdmin, "GET people", "200", `{"chat":"00d1a2b3c4e5f607"}`, "")
	d.judgeAdmin(AreaAdmin, "GET people/00d1a2b3c4e5f607", "404", `no person 00d1a2b3c4e5f607`, "people/00d1a2b3c4e5f607")
	if n := g.judgeLog("the server's log", []string{"fine", "turns: the title of chat x: refused: " + mark}); n != 1 {
		t.Errorf("a mark in a line of the log was found in %d lines, want 1", n)
	}
	if len(g.report.Reached) != 3 {
		t.Fatalf("the drill reported %d of the 3 it was given:\n%s", len(g.report.Reached), strings.Join(g.report.Reached, "\n"))
	}
	if strings.Contains(g.report.Reached[2], mark) {
		t.Errorf("the report repeats the mark it found: %s", g.report.Reached[2])
	}
}
