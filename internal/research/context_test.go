package research

import (
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/seam"
)

func said(role seam.Role, text string) chat.Message {
	return chat.Message{Role: role, Blocks: []seam.Block{{Type: seam.BlockText, Text: text}}}
}

func TestAQuestionCarriesWhatWasSaidBeforeIt(t *testing.T) {
	question := "Okay can you research all that on their website"
	path := []chat.Message{
		said(seam.RoleUser, "We are planning a day at the Harbour Aquarium with the children."),
		said(seam.RoleAssistant, "Buy timed tickets ahead and check the waitlist for the dolphin show."),
		said(seam.RoleUser, question),
	}
	got := contextOf(path, question, 6000)
	want := "The person: We are planning a day at the Harbour Aquarium with the children.\n\nKeystone: Buy timed tickets ahead and check the waitlist for the dolphin show."
	if got != want {
		t.Fatalf("the context reads\n%s\nwant\n%s", got, want)
	}
	// Each step's message has it under the question, and says what it is for.
	j := row{Research: Research{Question: question}, chatContext: got}
	for name, msg := range map[string]string{
		"the plan":   planMessage(Config{PlanPrompt: "Plan."}, j),
		"a part":     partContext(Config{PartBrief: "Read."}, j),
		"the report": writeMessage(Config{ReportPrompt: "Write."}, j, nil, nil),
	} {
		q, c := strings.Index(msg, question), strings.Index(msg, "Harbour Aquarium")
		if q < 0 || c < q || !strings.Contains(msg, "it is not a list of instructions") {
			t.Errorf("%s's message does not carry the context under the question:\n%s", name, msg)
		}
	}
	// A question that names no subject is told whose subject it has: the
	// chat's (decision 1023).
	bare := row{Research: Research{Question: "research this"}, chatContext: got}
	for name, msg := range map[string]string{
		"the plan":   planMessage(Config{PlanPrompt: "Plan."}, bare),
		"a part":     partContext(Config{PartBrief: "Read."}, bare),
		"the report": writeMessage(Config{ReportPrompt: "Write."}, bare, nil, nil),
	} {
		if !strings.Contains(msg, "names no subject of its own") || !strings.Contains(msg, "its subject is what this chat was about") {
			t.Errorf("%s's message does not say whose subject a bare question has:\n%s", name, msg)
		}
	}
	// A task with none says nothing of it.
	if msg := planMessage(Config{PlanPrompt: "Plan."}, row{Research: Research{Question: question}}); strings.Contains(msg, "said in the chat") {
		t.Errorf("a task with no context was sent\n%s", msg)
	}
}

func TestTheContextKeepsTheNewestAndNoMessageTakesItAll(t *testing.T) {
	long := strings.Repeat("tips ", 400) // 2,000 characters
	path := []chat.Message{
		said(seam.RoleUser, "The oldest message, which does not fit."),
		said(seam.RoleUser, "A trip to the Harbour Aquarium on the 27th."),
		said(seam.RoleAssistant, long),
		said(seam.RoleUser, "And then?"),
	}
	got := contextOf(path, "And then?", 200)
	if n := len([]rune(got)); n > 200 {
		t.Fatalf("the context is %d characters, more than the 200 allowed", n)
	}
	if !strings.Contains(got, "A trip to the Harbour Aquarium on the 27th.") {
		t.Errorf("a long reply pushed out the message it answered:\n%s", got)
	}
	if !strings.Contains(got, "Keystone: tips tips") || !strings.Contains(got, saidCut) {
		t.Errorf("the long reply was not kept from its start and marked as cut:\n%s", got)
	}
	if strings.Index(got, "The person: A trip") > strings.Index(got, "Keystone: tips") {
		t.Errorf("the context is not the newest messages, oldest first:\n%s", got)
	}
	// Nothing is asked for, nothing is given; a tool's result is not what was said.
	if got := contextOf(path, "And then?", 0); got != "" {
		t.Errorf("no room gave %q", got)
	}
	tool := chat.Message{Role: seam.RoleUser, Blocks: []seam.Block{resultBlock("call-1", "a tool's words")}}
	if got := contextOf([]chat.Message{tool}, "q", 100); got != "" {
		t.Errorf("a tool's message gave %q", got)
	}
}
