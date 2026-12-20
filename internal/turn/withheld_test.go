package turn

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/tenant"
)

// A tool withheld from a person is not offered to a model in their turns,
// and a call that names it anyway is refused by the registry without a
// card, in words the model reads; the turn goes on, and the other tools
// run. Once it is theirs again it asks and runs as ever (P15-04).
func TestAWithheldToolIsNotOfferedAndIsRefusedWithoutAsking(t *testing.T) {
	g := newRig(t)
	var sent, counted atomic.Int32
	sv := g.serveTools(scripted(t, calls("send_postcard", "count")), registry(t, counting("send_postcard", false, &sent, nil), counting("count", true, &counted, nil)), nil)
	const why = "The tool send_postcard was not run. It is withheld, for a test."
	var asked atomic.Int32
	var off atomic.Bool
	off.Store(true)
	sv.runner.o.Withheld = func(_ context.Context, s *tenant.Store) func(name string, lookup, connector bool) string {
		asked.Add(1)
		if s.TenantID() != g.test.ID || !off.Load() {
			return nil
		}
		return func(name string, lookup, connector bool) string {
			if name == "send_postcard" && !lookup && !connector {
				return why
			}
			return ""
		}
	}

	id := sv.newChat(g.test.ID)
	events, _, requestID := sv.sendAnswering(g.test.ID, id, `{"text":"Do the task."}`, "", func(a Approval) { t.Errorf("a withheld tool asked: %+v", a) })
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	got := results(t, events)
	if r := got["call_1"]; !r.IsError || said(r) != why || sent.Load() != 0 {
		t.Errorf("the withheld call gave %+v after %d runs", r, sent.Load())
	}
	if r := got["call_2"]; r.IsError || counted.Load() != 1 {
		t.Errorf("the other tool gave %+v after %d runs", r, counted.Load())
	}
	if asked.Load() == 0 {
		t.Error("the views were never asked")
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		ctx := context.Background()
		model, _ := audit.List(ctx, s, audit.Filter{Kind: audit.KindModel, RequestID: requestID})
		// The first call holds only the person's message, so a name in it is
		// a tool on offer.
		if len(model) == 0 || strings.Contains(model[0].Sent, "send_postcard") || !strings.Contains(model[0].Sent, `"count"`) {
			t.Errorf("a withheld tool was offered, or the other was not: %d model calls", len(model))
		}
		tool, _ := audit.List(ctx, s, audit.Filter{Kind: audit.KindTool, RequestID: requestID})
		refused := false
		for _, e := range tool {
			refused = refused || (e.Action == "send_postcard" && e.Outcome == audit.OutcomeRefused)
		}
		if !refused {
			t.Errorf("the refused call is not in the audit log: %+v", tool)
		}
	})

	// The view is theirs again: the tool asks, and runs once approved.
	off.Store(false)
	again := sv.newChat(g.test.ID)
	events, _, _ = sv.sendAnswering(g.test.ID, again, `{"text":"Do the task."}`, "approve", nil)
	if end := last(t, events); end.Status != StatusDone || sent.Load() != 1 {
		t.Fatalf("with nothing withheld the turn ended as %+v after %d runs", end, sent.Load())
	}
}
