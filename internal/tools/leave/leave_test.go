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

// Every site and tool here is invented.

func TestAScopeIsReadAndWhatIsNoScopeIsRefused(t *testing.T) {
	sc, err := Read(json.RawMessage(`{"task":" Get  my\nsearch key ","sites":["https://www.Harbour.example/keys?all=1","harbour.example"],"tools":["save_search_key","save_search_key"]}`))
	if err != nil || sc.Task != "Get my search key" || len(sc.Sites) != 1 || sc.Sites[0] != "harbour.example" || len(sc.Tools) != 1 || sc.Tools[0] != "save_search_key" {
		t.Fatalf("the scope reads as %+v, %v", sc, err)
	}
	for name, bad := range map[string]string{
		"no task":                  `{"sites":["harbour.example"]}`,
		"nothing named":            `{"task":"Tidy up"}`,
		"a whole country's ending": `{"task":"x","sites":["co.uk"]}`,
		"an address of numbers":    `{"task":"x","sites":["192.0.2.7"]}`,
		"a wildcard":               `{"task":"x","sites":["*.example"]}`,
		"every site":               `{"task":"x","sites":["*"]}`,
		"a bare word":              `{"task":"x","sites":["localhost"]}`,
		"itself":                   `{"task":"x","tools":["allow_task"]}`,
		"a browser tool":           `{"task":"x","tools":["browser_click"]}`,
		"a name that is none":      `{"task":"x","tools":["Save Key"]}`,
		"too many sites":           `{"task":"x","sites":["a.example","b.example","c.example","d.example","e.example","f.example"]}`,
		"a task that is a page":    `{"task":"` + strings.Repeat("word ", 60) + `","sites":["harbour.example"]}`,
		"not an object":            `[]`,
	} {
		if sc, err := Read(json.RawMessage(bad)); err == nil {
			t.Errorf("%s was read as %+v", name, sc)
		}
	}
}

// The card says the task, how long, where, and what still asks. The tool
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
	in := json.RawMessage(`{"task":"Get my search key","sites":["harbour.example"],"tools":["save_search_key"]}`)
	card := tools.Summary(tool, in)
	for _, want := range []string{"“Get my search key”", "30 minutes", "harbour.example", "save_search_key", "signed in as you", "paying", "reaches other people", "still ask"} {
		if !strings.Contains(card, want) {
			t.Errorf("the card does not say %q: %s", want, card)
		}
	}
	if card := tools.Summary(tool, json.RawMessage(`{"task":"x","sites":["*"]}`)); !strings.Contains(card, "allows nothing") {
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
	if res.Status != tools.StatusOK || !strings.Contains(text, "gave leave") || !strings.Contains(text, "harbour.example") || !strings.Contains(text, "still ask") {
		t.Errorf("allowed, the tool answered %q, %s", text, res.Status)
	}
	for d, want := range map[time.Duration]string{time.Hour: "1 hour", 2 * time.Hour: "2 hours", 90 * time.Minute: "90 minutes", 45 * time.Second: "45 seconds"} {
		if got := span(d); got != want {
			t.Errorf("%s is said as %q, want %q", d, got, want)
		}
	}
}
