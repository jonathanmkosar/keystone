package crossing

import "testing"

// The routes' tests in internal/wikijobs run a whole crossing against a
// fake Waymarks and a real one. These hold the small parts.

func TestACitationIsCarriedByWaymarksOwnID(t *testing.T) {
	ids := map[string]string{"s3": "41", "s4": "42"}
	for in, want := range map[string]string{
		"Tomatoes [[source:s3]].":                         "Tomatoes [[source:41]].",
		"Tomatoes [[source:s3|the order]] and beans":      "Tomatoes [[source:41|the order]] and beans",
		"Tomatoes [[source:s9]].":                         "Tomatoes.",
		"A [[source:s3]] B [[source:s4]] C [[source:s5]]": "A [[source:41]] B [[source:42]] C",
		"No citation, and a [[page link]].":               "No citation, and a [[page link]].",
		"[[source:s3]] leads":                             "[[source:41]] leads",
	} {
		if got := recite(in, ids); got != want {
			t.Errorf("recite(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestADateKeepsItsDay(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-20T10:11:12Z": "2026-12-20", "2026-02-14": "2026-02-14", " 2026-02-14 ": "2026-02-14", "last spring": "", "": "",
	} {
		if got := dateOf(in); got != want {
			t.Errorf("dateOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestADigestTellsPartsApart(t *testing.T) {
	if digestOf("ab", "c") == digestOf("a", "bc") {
		t.Error("two different sets of parts have one digest")
	}
	if digestOf("home", "beds") != digestOf("home", "beds") {
		t.Error("the same parts have two digests")
	}
}

func TestWhereACrossedSourceCameFrom(t *testing.T) {
	if got := originOf(" an invented chat ", "a source"); got != "an invented chat, by way of Keystone's built-in memory" {
		t.Errorf("originOf with an origin = %q", got)
	}
	if got := originOf("", "the page home/beds"); got != "Keystone's built-in memory, the page home/beds" {
		t.Errorf("originOf with none = %q", got)
	}
}
