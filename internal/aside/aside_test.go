package aside

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/models"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/usage"
)

// Every model, message and number here is invented.

func model(name string, class models.Class, caps ...models.Capability) models.Model {
	return models.Model{Name: name, Label: name, Class: class, ContextWindow: 8192, OutputLimit: 512, Capabilities: caps,
		Price: models.Price{Input: 2, Output: 10}}
}

var (
	house     = model("house-small", models.ClassLocal, models.CapTools)
	houseBig  = model("house-large", models.ClassLocal, models.CapTools)
	friend    = model("friend-mid", models.ClassTrusted, models.CapTools)
	cloud     = model("cloud-large", models.ClassHosted, models.CapTools)
	cloudTwo  = model("a-cloud", models.ClassHosted, models.CapTools)
	embedder  = model("house-embed", models.ClassLocal, models.CapEmbedding)
	decider   = model("house-decide", models.ClassLocal, models.CapDecision)
	everyone  = []models.Model{cloudTwo, cloud, friend, house, houseBig, embedder, decider}
	onlyCloud = []models.Model{cloudTwo, cloud, embedder, decider}
)

func names(r routing.Route) string {
	var out []string
	for _, m := range r.Models {
		out = append(out, m.Name)
	}
	return strings.Join(out, ",")
}

// Fixed rule 3: whatever the rules name, a call with no chat is routed
// only to models that are local or trusted.
func TestARouteHoldsOnlyLocalAndTrustedModels(t *testing.T) {
	for _, kind := range Kinds() {
		// The rule names a hosted model, the person's default is hosted,
		// and the fallback chain starts with one: none of them is taken.
		rules := routing.Rules{
			Models:       map[routing.Kind]string{kind: "cloud-large"},
			Fallback:     []string{"a-cloud", "friend-mid", "house-small"},
			MaxFallbacks: 3,
		}
		route, err := Choose(kind, rules, "cloud-large", everyone)
		if err != nil || names(route) != "friend-mid,house-small" || !route.Sensitive {
			t.Errorf("%s: the route is %q, sensitive %v, %v", kind, names(route), route.Sensitive, err)
		}
		// With no rule and no fallback, the person's own model when it may
		// take the call.
		route, err = Choose(kind, routing.Rules{}, "house-large", everyone)
		if err != nil || names(route) != "house-large" {
			t.Errorf("%s: with a local default the route is %q, %v", kind, names(route), err)
		}
		// A hosted default, no rule, no fallback: the first model by name
		// that may take it, and never an embedding or a decision model.
		route, err = Choose(kind, routing.Rules{}, "cloud-large", everyone)
		if err != nil || names(route) != "friend-mid" {
			t.Errorf("%s: with a hosted default the route is %q, %v", kind, names(route), err)
		}
		// Only hosted models: nothing is chosen, and the reason is said.
		if route, err := Choose(kind, rules, "cloud-large", onlyCloud); !errors.Is(err, ErrNoModel) || !errors.Is(err, routing.ErrSensitive) || len(route.Models) != 0 {
			t.Errorf("%s: with only hosted models the route is %q, %v", kind, names(route), err)
		}
		// No model at all that can write a reply.
		if _, err := Choose(kind, routing.Rules{}, "", []models.Model{embedder, decider}); !errors.Is(err, ErrNoModel) || errors.Is(err, routing.ErrSensitive) {
			t.Errorf("%s: with no model that replies: %v", kind, err)
		}
	}
	// A chat's own kinds are not calls with no chat.
	for _, kind := range []routing.Kind{routing.KindChat, routing.KindTitle, routing.KindSummary, routing.KindEmbedding, routing.KindDecision, "other"} {
		if _, err := Choose(kind, routing.Rules{}, "house-small", everyone); err == nil || errors.Is(err, ErrNoModel) {
			t.Errorf("Choose took the kind %q: %v", kind, err)
		}
	}
}

func store(t *testing.T) *tenant.Store {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	made, err := in.Create("Test Person One")
	if err != nil {
		t.Fatal(err)
	}
	s, err := in.Store(made.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func ask() seam.Request {
	return seam.Request{
		System:          []seam.Block{{Type: seam.BlockText, Text: "Sort the message into one of: now, later, never."}},
		Messages:        []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: "The ferry timetable changes on Monday."}}}},
		MaxOutputTokens: 64,
	}
}

// provider answers every call the same way, or fails, and counts calls.
type provider struct {
	calls atomic.Int32
	err   error
	usage seam.Usage
}

func (p *provider) Stream(_ context.Context, req seam.Request, emit func(seam.Event) error) error {
	p.calls.Add(1)
	if p.err != nil {
		return p.err
	}
	events, err := seam.Events(seam.Response{
		Model:      req.Model,
		Message:    seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: "later"}}},
		StopReason: seam.StopEnd,
		Usage:      p.usage,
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

func counted() *provider { return &provider{usage: seam.Usage{InputTokens: 1000, OutputTokens: 100}} }

// Fixed rules 3 and 4: every call with no chat has its audit entries and
// its usage record, whether it was answered, refused or failed, and one
// to a hosted model is refused before anything is sent.
func TestEveryCallIsRecordedAndAHostedModelIsRefused(t *testing.T) {
	ctx := context.Background()
	s := store(t)
	type want struct {
		outcome audit.Outcome
		usage   usage.Outcome
		calls   int32
		cost    int64
	}
	cases := []struct {
		name string
		m    models.Model
		p    *provider
		c    Call
		opts Options
		want want
	}{
		{"answered on a local model", house, counted(), Call{RequestID: "req-local", Kind: routing.KindSort}, Options{},
			want{audit.OutcomeOK, usage.OutcomeOK, 1, 0}},
		{"answered on a trusted model", friend, counted(), Call{RequestID: "req-trusted", Kind: routing.KindBrief}, Options{},
			want{audit.OutcomeOK, usage.OutcomeOK, 1, 3000}},
		{"a hosted model", cloud, counted(), Call{RequestID: "req-hosted", Kind: routing.KindSort}, Options{},
			want{audit.OutcomeRefused, usage.OutcomeRefused, 0, 0}},
		{"stopped by the gate", friend, counted(), Call{RequestID: "req-gate", Kind: routing.KindMemory},
			Options{Gate: func(context.Context, models.Model, seam.Request) *seam.Error {
				return &seam.Error{Kind: seam.ErrSpendCap, Message: "over the cap"}
			}},
			want{audit.OutcomeRefused, usage.OutcomeRefused, 0, 0}},
		{"too long for the model", house, &provider{err: &seam.Error{Kind: seam.ErrTooLong, Message: "does not fit"}}, Call{RequestID: "req-long", Kind: routing.KindBrief}, Options{},
			want{audit.OutcomeRefused, usage.OutcomeRefused, 1, 0}},
		{"the endpoint down", house, &provider{err: &seam.Error{Kind: seam.ErrUnavailable, Message: "not answering", Retryable: true}}, Call{RequestID: "req-down", Kind: routing.KindSort}, Options{},
			want{audit.OutcomeError, usage.OutcomeError, 1, 0}},
		{"an error that is no model error", house, &provider{err: errors.New("the wire broke")}, Call{RequestID: "req-odd", Kind: routing.KindSort}, Options{},
			want{audit.OutcomeError, usage.OutcomeError, 1, 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.c.Actor, c.c.Request = "sorter", ask()
			resp, err := Run(ctx, s, Opened{Model: c.m, Provider: c.p}, c.c, c.opts)
			if c.want.outcome == audit.OutcomeOK {
				if err != nil || len(resp.Message.Blocks) != 1 || resp.Message.Blocks[0].Text != "later" {
					t.Errorf("the call gave %+v, %v", resp, err)
				}
			} else if err == nil {
				t.Error("the call did not fail")
			}
			if c.p.calls.Load() != c.want.calls {
				t.Errorf("the provider was called %d times, want %d", c.p.calls.Load(), c.want.calls)
			}
			entries, err := audit.List(ctx, s, audit.Filter{RequestID: c.c.RequestID})
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 2 || entries[0].Outcome != audit.OutcomeStarted || entries[1].Outcome != c.want.outcome {
				t.Fatalf("the audit log holds %+v, want a started entry and an end entry %s", entries, c.want.outcome)
			}
			for _, e := range entries {
				if e.Kind != audit.KindModel || e.Action != c.m.Name || e.Actor != "sorter" {
					t.Errorf("an entry is %+v", e)
				}
			}
			if !strings.Contains(entries[0].Sent, "ferry timetable") {
				t.Errorf("the started entry did not keep the request: %s", entries[0].Sent)
			}
			if entries[1].CostMicros != c.want.cost {
				t.Errorf("the end entry cost %d, want %d", entries[1].CostMicros, c.want.cost)
			}
			recs, err := usage.List(ctx, s, usage.Filter{RequestID: c.c.RequestID})
			if err != nil {
				t.Fatal(err)
			}
			if len(recs) != 1 || recs[0].Kind != string(c.c.Kind) || recs[0].Outcome != c.want.usage || recs[0].Model != c.m.Name || recs[0].Class != c.m.Class || recs[0].CostMicros != c.want.cost {
				t.Errorf("the usage records are %+v, want one of the kind %s, %s, costing %d", recs, c.c.Kind, c.want.usage, c.want.cost)
			}
		})
	}
}

// A call whose endpoint gave no count is estimated, and marked so. A
// request that is not valid, names another model, has no provider or is
// of a chat's own kind is no call at all: nothing is sent or recorded.
func TestEstimateAndRequestsThatAreNoCall(t *testing.T) {
	ctx := context.Background()
	s := store(t)
	est := func(models.Model, seam.Request, seam.Response) seam.Usage { return seam.Usage{InputTokens: 50} }
	resp, err := Run(ctx, s, Opened{Model: friend, Provider: &provider{}}, Call{RequestID: "req-est", Actor: "sorter", Kind: routing.KindSort, Request: ask()}, Options{Estimate: est})
	if err != nil || !resp.Usage.Estimated || resp.Usage.InputTokens != 50 {
		t.Errorf("the estimate gave %+v, %v", resp.Usage, err)
	}
	recs, _ := usage.List(ctx, s, usage.Filter{RequestID: "req-est"})
	if len(recs) != 1 || !recs[0].Estimated || recs[0].CostMicros != 100 {
		t.Errorf("the estimated call's usage record is %+v", recs)
	}

	other := ask()
	other.Model = "house-large"
	empty := ask()
	empty.Messages = nil
	p := counted()
	for name, c := range map[string]struct {
		o Opened
		c Call
	}{
		"a request for another model": {Opened{Model: house, Provider: p}, Call{Kind: routing.KindSort, Request: other}},
		"a request with no message":   {Opened{Model: house, Provider: p}, Call{Kind: routing.KindSort, Request: empty}},
		"a model that was not opened": {Opened{Model: house}, Call{Kind: routing.KindSort, Request: ask()}},
		"a chat's own kind":           {Opened{Model: house, Provider: p}, Call{Kind: routing.KindChat, Request: ask()}},
		"a kind that is none":         {Opened{Model: house, Provider: p}, Call{Request: ask()}},
	} {
		c.c.RequestID, c.c.Actor = "req-none", "sorter"
		var se *seam.Error
		if _, err := Run(ctx, s, c.o, c.c, Options{}); !errors.As(err, &se) || se.Kind != seam.ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	if p.calls.Load() != 0 {
		t.Errorf("the provider was called %d times for requests that are no call", p.calls.Load())
	}
	entries, _ := audit.List(ctx, s, audit.Filter{RequestID: "req-none"})
	recs, _ = usage.List(ctx, s, usage.Filter{RequestID: "req-none"})
	if len(entries) != 0 || len(recs) != 0 {
		t.Errorf("requests that are no call left %d audit entries and %d usage records", len(entries), len(recs))
	}
}
