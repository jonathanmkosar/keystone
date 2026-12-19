package leave

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"keystone/internal/seam"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
)

// Every tool here is invented.

func TestAScopeIsReadAndWhatIsNoScopeIsRefused(t *testing.T) {
	sc, err := Read(json.RawMessage(`{"task":" Get  my\nsearch key ","tools":["save_search_key","save_search_key","harbour_add_berth"]}`))
	if err != nil || sc.Task != "Get my search key" || len(sc.Tools) != 2 || sc.Tools[0] != "save_search_key" || sc.Tools[1] != "harbour_add_berth" {
		t.Fatalf("the scope reads as %+v, %v", sc, err)
	}
	for name, bad := range map[string]string{
		"no task":               `{"tools":["save_search_key"]}`,
		"nothing named":         `{"task":"Tidy up"}`,
		"no tool named":         `{"task":"x","tools":[]}`,
		"itself":                `{"task":"x","tools":["allow_task"]}`,
		"a name that is none":   `{"task":"x","tools":["Save Key"]}`,
		"every tool":            `{"task":"x","tools":["*"]}`,
		"too many tools":        `{"task":"x","tools":["a_one","b_two","c_three","d_four","e_five","f_six"]}`,
		"a task that is a page": `{"task":"` + strings.Repeat("word ", 60) + `","tools":["save_search_key"]}`,
		"not an object":         `[]`,
	} {
		if sc, err := Read(json.RawMessage(bad)); err == nil {
			t.Errorf("%s was read as %+v", name, sc)
		}
	}
}

// The card says the task, how long, which tools, and what still asks. The tool
// changes nothing by itself and runs only with the person's answer.
func TestTheCardSaysWhatIsAllowedAndTheToolAsks(t *testing.T) {
	reg := tools.New()
	if err := Add(reg, Options{}); err == nil {
		t.Error("a leave that lasts no time was registered")
	}
	if err := Add(reg, Options{Lasts: 30 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	tool, ok := reg.Get(Name)
	if !ok || tool.ReadOnly || !tool.Inside || Name != approval.LeaveTool {
		t.Fatalf("allow_task is registered as %+v, %v", tool, ok)
	}
	in := json.RawMessage(`{"task":"Get my search key","tools":["save_search_key","harbour_add_berth"]}`)
	card := tools.Summary(tool, in)
	for _, want := range []string{"“Get my search key”", "30 minutes", "save_search_key and harbour_add_berth", "reaches other people", "still asks"} {
		if !strings.Contains(card, want) {
			t.Errorf("the card does not say %q: %s", want, card)
		}
	}
	if card := tools.Summary(tool, json.RawMessage(`{"task":"x","tools":["*"]}`)); !strings.Contains(card, "allows nothing") {
		t.Errorf("a request that does not read has the card %q", card)
	}
	inst, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	made, err := inst.Create("Test Person One")
	if err != nil {
		t.Fatal(err)
	}
	store, err := inst.Store(made.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	run := func(a approval.Approval) tools.Result {
		return reg.Run(context.Background(), tools.Call{Store: store, RequestID: "req", Actor: "person", ChatID: "chat", ID: "call", Name: Name, Input: in, Approval: a})
	}
	if res := run(approval.Approval{}); res.Status == tools.StatusOK {
		t.Error("the tool ran with no approval")
	}
	res := run(approval.Answered(approval.Answer{Tool: Name, Input: in, Approved: true}))
	text := seam.Text(seam.Message{Blocks: res.Block.Content})
	if res.Status != tools.StatusOK || !strings.Contains(text, "gave leave") || !strings.Contains(text, "harbour_add_berth") || !strings.Contains(text, "still asks") {
		t.Errorf("allowed, the tool answered %q, %s", text, res.Status)
	}
	for d, want := range map[time.Duration]string{time.Hour: "1 hour", 2 * time.Hour: "2 hours", 90 * time.Minute: "90 minutes", 45 * time.Second: "45 seconds"} {
		if got := span(d); got != want {
			t.Errorf("%s is said as %q, want %q", d, got, want)
		}
	}
}
