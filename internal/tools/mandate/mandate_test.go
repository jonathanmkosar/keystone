package mandate

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestReachesFindsEveryReceiver(t *testing.T) {
	for in, want := range map[string][]string{
		`{"to":["Dana <dana@quay.example>"],"cc":["robin@cove.example"],"subject":"to x@y.example"}`: {"dana@quay.example", "robin@cove.example"},
		`{"to":"dana@quay.example, robin@cove.example"}`:                                             {"dana@quay.example", "robin@cove.example"},
		`{"message":{"toRecipients":[],"recipients":[{"email_address":{"address":"a@b.example"}}]}}`: {"a@b.example"},
		`{"to":"Dana"}`:                        {"Dana"},
		`{"to":"Dana <dana@quay>"}`:            {"Dana <dana@quay>"},
		"{\"to\":\"\u00e9dana@quay.example\"}": {"dana@quay.example", "\u00e9dana@quay.example"},
		`{"user":7}`:                           {"#"},
		`{"name":"x","text":"a@b.example"}`:    nil,
	} {
		got, ok := Reaches(json.RawMessage(in))
		slices.Sort(got)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("%s reaches %q, want %q", in, got, want)
		}
	}
	if _, ok := Reaches(json.RawMessage(`["to"]`)); ok {
		t.Error("an input that is no object reads")
	}
}

func TestOnlyThePersonsOwnWordsName(t *testing.T) {
	w := Words{
		Said: []string{"Tell Dana and the harbour master that Thursday works.", "Copy keeper@lighthouse.example."},
		Own:  []string{"Person@Home.example"},
		Known: []Person{{"Dana Quay", "dana.q@quay.example"}, {"", "harbour.master@harbour.example"}, {"Robin Vane", "robin@cove.example"},
			{"Sam One", "sam@one.example"}, {"Sam Two", "sam@two.example"}},
	}
	for who, want := range map[string]bool{
		"keeper@lighthouse.example": true, "KEEPER@lighthouse.example": true, "xkeeper@lighthouse.example": false, "keeper@lighthouse.example.net": false,
		"person@home.example": true,
		"dana.q@quay.example": true, "dana@collector.example": false,
		"harbour.master@harbour.example": true, "robin@cove.example": false,
		"Dana": true, "harbour master": true, "Dan": false, "Robin": false, "": false, "#": false, "...": false,
	} {
		if w.Named(who) != want {
			t.Errorf("%q named: %v, want %v", who, !want, want)
		}
	}
	// Two people of one name are not told apart, unless the name is whole.
	w.Said = []string{"Write to Sam."}
	if w.Named("sam@one.example") {
		t.Error("one of two Sams passes for the Sam they meant")
	}
	w.Said = []string{"Write to Sam Two."}
	if w.Named("sam@one.example") || !w.Named("sam@two.example") {
		t.Error("the whole name does not tell two Sams apart")
	}
}

func TestMovesMoney(t *testing.T) {
	const words = "pay buy purchase order"
	for tool, want := range map[string]bool{"files_pay_invoice": true, "shop_create_order": true, "list_reorder": false, "display_note": false, "gmail_send": false} {
		if MovesMoney(tool, words) != want {
			t.Errorf("%s moves money: %v", tool, !want)
		}
	}
	if MovesMoney("files_pay", "") {
		t.Error("no words match a tool")
	}
}
