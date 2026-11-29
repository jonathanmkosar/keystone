package turn

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/router"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/settings"
)

// heldLocal is the local machine as a stand-in: the call numbered hold
// says it has started and then waits until release is closed, as a long
// research step on the local model would; every other call answers at
// once.
type heldLocal struct {
	calls   atomic.Int32
	hold    int32
	started chan struct{}
	release chan struct{}
}

func (p *heldLocal) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	if p.calls.Add(1) == p.hold {
		close(p.started)
		select {
		case <-p.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return answers{chat: "A reply from the local step."}.Stream(ctx, req, emit)
}

// markResearch makes the chats named research's for the runner, as
// research.InResearch does for a task's chats in the server.
func markResearch(sv *served) *sync.Map {
	var marked sync.Map
	sv.runner.o.ResearchChat = func(_ context.Context, _ *tenant.Store, chatID string) bool {
		_, ok := marked.Load(chatID)
		return ok
	}
	return &marked
}

// sendLater sends a message without waiting for its turn to end, as a
// research task's goroutine does. The channel is closed when the stream
// ends.
func sendLater(sv *served, tenantID, chatID, text string) (<-chan struct{}, error) {
	body, err := json.Marshal(SendBody{Text: text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", sv.server.URL+api.Prefix+"chats/"+chatID+"/turns", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: api.CookieName, Value: sv.tokens[tenantID]})
	done := make(chan struct{})
	go func() {
		defer close(done)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
	}()
	return done, nil
}

// The item's proof: with one slot, a research turn on the local step holds
// it; a second research turn is routed to the next step at once, with the
// notice, and never waits; a live chat on the local model is answered while
// the research turn still runs; and the slot is given back when the turn
// ends.
func TestResearchUsesOneLocalSlotAndLiveChatIsNeverHeld(t *testing.T) {
	g := newRig(t)
	local := &heldLocal{hold: 1, started: make(chan struct{}), release: make(chan struct{})}
	released := false
	defer func() {
		if !released {
			close(local.release)
		}
	}()
	var hostedCalls atomic.Int32
	g.extra = adapters.Set{
		models.AdapterChatCompletions: func(models.Model, string) (seam.Provider, error) { return local, nil },
		models.AdapterAnthropic: func(models.Model, string) (seam.Provider, error) {
			return counted{answers{chat: "A reply from the hosted step."}, &hostedCalls}, nil
		},
	}
	g.addModels(autoLocal, autoHosted)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.adminSet(g.ordinary.ID, router.KeyLadder, "auto-local, auto-hosted")
	sv := g.serveAuto()
	research := markResearch(sv)
	first, second, live := sv.newChat(g.ordinary.ID), sv.newChat(g.ordinary.ID), sv.newChat(g.ordinary.ID)
	research.Store(first, true)
	research.Store(second, true)

	// A research step on the local model, still working.
	firstDone, err := sendLater(sv, g.ordinary.ID, first, "The first part of the research.")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-local.started:
	case <-time.After(20 * time.Second):
		t.Fatal("the first research step never reached the local model")
	}
	if n := sv.runner.slots.count(g.ordinary.ID); n != 1 {
		t.Fatalf("%d slots are held while one research step runs on the local model", n)
	}

	// A second research step goes to the next step at once.
	began := time.Now()
	_, route, end := sv.say(g.ordinary.ID, second, "The second part of the research.", nil)
	if end.Status != StatusDone || route.Model != autoHosted.Name || route.Notice != NoticeLocalBusy || end.Route == nil || end.Route.Notice != NoticeLocalBusy {
		t.Fatalf("the second research step ended as %+v, routed %+v", end, route)
	}
	select {
	case <-firstDone:
		t.Fatal("the first research step ended before it was let go, so the second may have waited for it")
	default:
	}
	if hostedCalls.Load() != 1 || local.calls.Load() != 1 {
		t.Errorf("the hosted step was called %d times and the local %d, want 1 and 1", hostedCalls.Load(), local.calls.Load())
	}
	if waited := time.Since(began); waited > 15*time.Second {
		t.Errorf("the second research step took %s", waited)
	}

	// Live chat on the local model is answered while research runs, and
	// takes no slot.
	_, route, end = sv.say(g.ordinary.ID, live, "A question in a live chat.", nil)
	if end.Status != StatusDone || route.Model != autoLocal.Name || route.Notice != "" {
		t.Fatalf("the live chat's turn ended as %+v, routed %+v", end, route)
	}
	if local.calls.Load() != 2 || sv.runner.slots.count(g.ordinary.ID) != 1 {
		t.Errorf("after live chat: %d local calls, %d slots held; want 2 and 1", local.calls.Load(), sv.runner.slots.count(g.ordinary.ID))
	}
	select {
	case <-firstDone:
		t.Fatal("the first research step ended before it was let go")
	default:
	}

	// The first step finishes on the local model, and gives its slot back.
	close(local.release)
	released = true
	select {
	case <-firstDone:
	case <-time.After(20 * time.Second):
		t.Fatal("the first research step did not end once let go")
	}
	var open ChatReply
	sv.call(g.ordinary.ID, "GET", "chats/"+first, "", http.StatusOK, &open)
	if reply := open.Messages[len(open.Messages)-1]; reply.Model != autoLocal.Name || reply.Route == nil || reply.Route.Notice != "" {
		t.Errorf("the first research step's reply is %+v with the route %+v", reply, reply.Route)
	}
	if n := sv.runner.slots.count(g.ordinary.ID); n != 0 {
		t.Errorf("%d slots are held after the research step ended", n)
	}

	// With the slot free, the next research step is on the local model again.
	_, route, end = sv.say(g.ordinary.ID, second, "The third part of the research.", nil)
	if end.Status != StatusDone || route.Model != autoLocal.Name || route.Notice != "" {
		t.Errorf("the third research step ended as %+v, routed %+v", end, route)
	}
	if n := sv.runner.slots.count(g.ordinary.ID); n != 0 {
		t.Errorf("%d slots are held after it ended", n)
	}

	// Zero slots keep research off the local machine, read at once.
	settings.UseInstalled(map[string]string{KeyResearchLocalSlots: "0"})
	defer settings.UseInstalled(nil)
	_, route, end = sv.say(g.ordinary.ID, second, "The fourth part of the research.", nil)
	if end.Status != StatusDone || route.Model != autoHosted.Name || route.Notice != NoticeLocalBusy {
		t.Errorf("with no slots the research step ended as %+v, routed %+v", end, route)
	}
	_, route, end = sv.say(g.ordinary.ID, live, "Another live question.", nil)
	if end.Status != StatusDone || route.Model != autoLocal.Name || route.Notice != "" {
		t.Errorf("with no slots the live chat's turn ended as %+v, routed %+v", end, route)
	}
}

// A research step that finds the slots taken and has no other step it may
// use is refused at once with local_busy, which may be tried again: it
// never waits.
func TestResearchWithOnlyALocalStepIsRefusedNotHeld(t *testing.T) {
	g := newRig(t)
	local := &heldLocal{hold: 1, started: make(chan struct{}), release: make(chan struct{})}
	defer close(local.release)
	g.extra = adapters.Set{
		models.AdapterChatCompletions: func(models.Model, string) (seam.Provider, error) { return local, nil },
	}
	g.addModels(autoLocal)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.adminSet(g.ordinary.ID, router.KeyLadder, "auto-local")
	sv := g.serveAuto()
	research := markResearch(sv)
	first, second := sv.newChat(g.ordinary.ID), sv.newChat(g.ordinary.ID)
	research.Store(first, true)
	research.Store(second, true)

	if _, err := sendLater(sv, g.ordinary.ID, first, "The first part of the research."); err != nil {
		t.Fatal(err)
	}
	select {
	case <-local.started:
	case <-time.After(20 * time.Second):
		t.Fatal("the first research step never reached the local model")
	}
	_, _, end := sv.say(g.ordinary.ID, second, "The second part of the research.", nil)
	if end.Status != StatusFailed || end.Error == nil || end.Error.Code != CodeLocalBusy || !end.Error.Retryable {
		t.Errorf("the second research step ended as %+v", end)
	}
	if local.calls.Load() != 1 {
		t.Errorf("the local model was called %d times, want once", local.calls.Load())
	}
}

// When the router chooses a step that is not local, the research turn's
// slot is given back before its call, so it never holds one it does not use.
func TestAResearchTurnOnAHostedStepHoldsNoSlot(t *testing.T) {
	g := newRig(t)
	hosted := &heldLocal{hold: 1, started: make(chan struct{}), release: make(chan struct{})}
	released := false
	defer func() {
		if !released {
			close(hosted.release)
		}
	}()
	g.extra = adapters.Set{
		models.AdapterChatCompletions: func(models.Model, string) (seam.Provider, error) {
			return answers{chat: "A reply from the local step."}, nil
		},
		models.AdapterAnthropic: func(models.Model, string) (seam.Provider, error) { return hosted, nil },
	}
	g.addModels(autoLocal, autoHosted)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.adminSet(g.ordinary.ID, router.KeyLadder, "auto-hosted, auto-local") // the hosted step is the lowest, so the rules choose it
	sv := g.serveAuto()
	research := markResearch(sv)
	first := sv.newChat(g.ordinary.ID)
	research.Store(first, true)

	done, err := sendLater(sv, g.ordinary.ID, first, "A research step for the hosted model.")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-hosted.started:
	case <-time.After(20 * time.Second):
		t.Fatal("the research step never reached the hosted model")
	}
	if n := sv.runner.slots.count(g.ordinary.ID); n != 0 {
		t.Errorf("a research step on the hosted step holds %d slots", n)
	}
	close(hosted.release)
	released = true
	<-done
}

func TestResearchSlotsCount(t *testing.T) {
	var sl researchSlots
	if !sl.take("person-a", "turn-1", 1) || sl.take("person-a", "turn-2", 1) {
		t.Fatal("one slot did not take one turn and refuse the next")
	}
	if !sl.take("person-a", "turn-1", 1) {
		t.Error("a turn that holds the slot lost it by asking again")
	}
	if !sl.take("person-b", "turn-3", 1) {
		t.Error("another person's research shares the first person's slot")
	}
	sl.give("person-a", "turn-2") // holds none: nothing changes
	if sl.count("person-a") != 1 {
		t.Errorf("person-a holds %d", sl.count("person-a"))
	}
	sl.give("person-a", "turn-1")
	sl.give("person-a", "turn-1")
	if sl.count("person-a") != 0 || !sl.take("person-a", "turn-2", 1) {
		t.Error("a slot given back was not free again")
	}
	if sl.take("person-c", "turn-4", 0) || sl.take("person-c", "turn-4", -1) {
		t.Error("zero or fewer slots took a turn")
	}
	if !sl.take("person-d", "turn-5", 2) || !sl.take("person-d", "turn-6", 2) || sl.take("person-d", "turn-7", 2) {
		t.Error("two slots did not take two turns and refuse the third")
	}
}
