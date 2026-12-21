package jobs

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"

	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/turn"
)

// offerRecorder answers every call with a line of text, and keeps the
// names of the tools each call was offered, by the first message of the
// call's chat.
type offerRecorder struct {
	mu      sync.Mutex
	offered map[string][]string
}

func (p *offerRecorder) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	first := ""
	for _, m := range req.Messages {
		if m.Role == seam.RoleUser {
			if first = seam.Text(m); first != "" {
				break
			}
		}
	}
	var names []string
	for _, tl := range req.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	p.mu.Lock()
	if p.offered == nil {
		p.offered = map[string][]string{}
	}
	p.offered[first] = names
	p.mu.Unlock()
	events, err := seam.Events(seam.Response{
		Model:      req.Model,
		Message:    seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: "The lanterns are counted."}}},
		StopReason: seam.StopEnd,
		Usage:      seam.Usage{InputTokens: 100, OutputTokens: 10},
	})
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

func (p *offerRecorder) names(first string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.offered[first]
}

// A task's chat is offered the server's own tools as an ordinary chat of
// the person's is, web search among them (P8-12: the owner's task could
// not find web_search). And the task's chat knows the chat it was started
// from, which read_artifact reads too (decision 1084); no other chat is.
func TestATasksChatHasTheToolsOfAnOrdinaryChatAndKnowsWhereItCameFrom(t *testing.T) {
	g := newRig(t)
	g.tools = []tools.Tool{{
		Name: "web_search", Description: "A stand-in for the web search tool.", ReadOnly: true,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`),
		Run:         func(context.Context, tools.Input) (string, error) { return "nothing found", nil },
	}}
	rec := &offerRecorder{}
	sv := g.serve(rec)
	const ordinaryAsk, taskText = "How many lanterns are on the quay?", "Count the lanterns on the quay."

	parent := sv.newChat(g.test.ID)
	body, _ := json.Marshal(turn.SendBody{Text: ordinaryAsk})
	resp := sv.request(g.test.ID, "POST", "chats/"+parent+"/turns", string(body))
	readEvents(t, resp.Body)
	resp.Body.Close()
	task := sv.start(g.test.ID, parent, taskText, "Lanterns")
	if _, end := sv.follow(g.test.ID, task); end.Status != StatusDone {
		t.Fatalf("the task ended as %s", end.Status)
	}

	ordinary, inTask := rec.names(ordinaryAsk), rec.names(taskText)
	if !slices.Contains(ordinary, "web_search") || !slices.Contains(inTask, "web_search") {
		t.Fatalf("web_search is offered in the ordinary chat: %v; in the task's chat: %v", ordinary, inTask)
	}
	for _, name := range ordinary {
		if name != ToolName && !slices.Contains(inTask, name) { // a task does not start a task
			t.Errorf("the ordinary chat is offered %s and the task's chat is not: %v", name, inTask)
		}
	}

	g.with(g.test.ID, func(s *tenant.Store) {
		ctx := context.Background()
		if got := StartedFrom(ctx, s, task.WorkChatID); got != parent {
			t.Errorf("the task's chat came from %q, want %q", got, parent)
		}
		if got := StartedFrom(ctx, s, parent); got != "" {
			t.Errorf("the chat a task was started from came from %q", got)
		}
	})
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		if got := StartedFrom(context.Background(), s, task.WorkChatID); got != "" {
			t.Errorf("another person's store says the task's chat came from %q", got)
		}
	})
}
