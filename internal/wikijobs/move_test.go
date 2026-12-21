package wikijobs

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/crossing"
	"keystone/internal/tenant"
)

// builtinStore opens the person's built-in store, whatever their knowledge
// store is set to, and hands it to f.
func (g *rig) builtinStore(f func(s *tenant.Store, store knowledge.Store)) {
	g.t.Helper()
	g.with(func(s *tenant.Store) {
		store, err := knowledge.Open(context.Background(), builtin.Name, s)
		if err != nil {
			g.t.Fatal(err)
		}
		defer store.Close()
		f(s, store)
	})
}

// kept is what a person who began on the built-in store holds there: a
// source no page cites yet, a page that cites its source, a sensitive
// page, a page in a group Waymarks cannot name, and a source the person
// asked Keystone to forget. home, health and odd name the three spaces.
// It returns the built-in id of the cited source.
func (g *rig) kept(home, health, odd string) (cited string) {
	g.t.Helper()
	ctx := context.Background()
	g.builtinStore(func(s *tenant.Store, store knowledge.Store) {
		must := func(err error) {
			g.t.Helper()
			if err != nil {
				g.t.Fatal(err)
			}
		}
		_, err := store.AddSource(ctx, knowledge.NewSource{Space: home, Name: "chat-facts", Origin: "an invented chat", Dated: "2026-12-01", Facts: []knowledge.Fact{{Text: beehiveFact}}})
		must(err)
		order, err := store.AddSource(ctx, knowledge.NewSource{Space: home, Name: "seed-order", Origin: "an invented seed catalogue", Dated: "2026-02-14", Facts: []knowledge.Fact{{Text: "The person ordered tomato seed and basil seed."}}})
		must(err)
		cited = order.ID
		_, err = store.WritePage(ctx, knowledge.NewPage{Space: home, Path: "garden/beds", Title: "Raised beds", Kind: "project",
			Body: "The raised beds get tomatoes and basil [[source:" + order.ID + "]]. The fence is new [[source:s999]].", Sources: []string{order.ID}})
		must(err)
		_, err = store.WritePage(ctx, knowledge.NewPage{Space: health, Path: "sleep", Title: "Sleep notes", Body: "Magnesium before bed eased the insomnia."})
		must(err)
		must(store.SetLabel(ctx, health, knowledge.LabelSensitive))
		_, err = store.WritePage(ctx, knowledge.NewPage{Space: odd, Path: "kettle", Title: "Kettle", Body: "The kettle is descaled in March."})
		must(err)
		gone, err := store.AddSource(ctx, knowledge.NewSource{Space: home, Name: "chat-facts", Facts: []knowledge.Fact{{Text: "A fact the person asked Keystone to forget."}}})
		must(err)
		must(knowledge.Withdraw(ctx, s, builtin.Name, gone.ID))
	})
	return cited
}

// A person who began on the built-in store connects Waymarks and sends
// what Keystone remembers across (P12-01, decision 1072): each page and
// each kept source as a Waymarks source, counted, nothing sent twice, a
// sensitive page only where Waymarks marks the space sensitive, and the
// built-in store left as it was.
func TestTheBuiltInStoreIsSentToWaymarks(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	admin := f.token("keeper")
	g.set("knowledge.adapter", "built-in")
	cited := g.kept("home", "health", "Kitchen Notes")
	g.serve()

	// Before Waymarks is connected there is nowhere to send it.
	var st MoveState
	g.call("GET", "knowledge/waymarks/move", nil, http.StatusOK, &st)
	if st.Can || st.Pages != 3 || st.Sources != 2 || st.Waiting != 5 || !strings.Contains(st.Problem, "Connect Waymarks") {
		t.Fatalf("before Waymarks is connected: %+v", st)
	}
	g.call("POST", "knowledge/waymarks/move", nil, http.StatusConflict, nil)

	g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: f.server.URL, AdminToken: admin}, http.StatusOK, nil)
	g.call("GET", "knowledge/waymarks/move", nil, http.StatusOK, &st)
	if !st.Can || st.Waiting != 5 || st.Sent != 0 || st.Address != f.server.URL {
		t.Fatalf("after connecting: %+v", st)
	}

	var done crossing.Report
	raw := g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.Sent != 3 || done.Held != 2 || done.Failed != 0 || done.Already != 0 || done.SentAgain != 0 || len(done.Items) != 2 {
		t.Fatalf("the first send: %s", raw)
	}
	why := map[string]string{}
	for _, it := range done.Items {
		why[it.Title] = it.Outcome + ": " + it.Why
	}
	if !strings.HasPrefix(why["Sleep notes"], "held: It is sensitive here") || !strings.Contains(why["Sleep notes"], `"health"`) {
		t.Errorf("the sensitive page: %q", why["Sleep notes"])
	}
	if !strings.HasPrefix(why["Kettle"], "held: Waymarks would not take it") || !strings.Contains(why["Kettle"], "lower-case") {
		t.Errorf("the page in a group Waymarks cannot name: %q", why["Kettle"])
	}
	// What Waymarks holds: three sources, each as it was written, the
	// page's citation by Waymarks' own id, and none of what was withdrawn.
	sent := f.sourceList()
	if len(sent) != 3 {
		t.Fatalf("Waymarks holds %d sources: %+v", len(sent), sent)
	}
	var orderThere, page fakeSource
	for _, s := range sent {
		if strings.Contains(s.text, "forget") || strings.Contains(s.text, "insomnia") || strings.Contains(s.text, "kettle") {
			t.Errorf("a source that should not have gone is there: %q", s.text)
		}
		switch s.Name {
		case "seed-order":
			orderThere = s
		case "garden/beds.md":
			page = s
		}
	}
	if orderThere.ID == 0 || !strings.Contains(orderThere.Origin, "an invented seed catalogue, by way of Keystone's built-in memory") || orderThere.Dated != "2026-02-14" {
		t.Errorf("the cited source there: %+v", orderThere)
	}
	wantPage := "# Raised beds\n\nThe raised beds get tomatoes and basil [[source:" + idText(float64(orderThere.ID)) + "]]. The fence is new.\n"
	if page.text != wantPage || page.Space != "home" || !strings.Contains(page.Origin, "the page home/garden/beds") {
		t.Errorf("the page there is %q in %s from %q, want %q", page.text, page.Space, page.Origin, wantPage)
	}
	for _, e := range f.entries() {
		if e.Action == "sources.add" && e.Actor != "keystone-intake" {
			t.Errorf("a source was added by %s", e.Actor)
		}
	}
	// Every send is in the person's audit log, by name and size, and never
	// with a page's words.
	g.with(func(s *tenant.Store) {
		entries, err := audit.List(context.Background(), s, audit.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		sends := 0
		for _, e := range entries {
			if e.Actor != crossing.Actor {
				continue
			}
			if e.Outcome == audit.OutcomeStarted {
				sends++
			}
			if strings.Contains(e.Sent+e.Received, "tomatoes") || strings.Contains(e.Sent+e.Received, "beehives") {
				t.Errorf("a page's words are in the audit log: %s %s", e.Sent, e.Received)
			}
		}
		if sends != 4 {
			t.Errorf("the audit log holds %d sends, want 4: three that went and one Waymarks refused", sends)
		}
	})

	// Sent again, nothing goes twice.
	done = crossing.Report{}
	g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.Sent != 0 || done.Already != 3 || done.Held != 2 || len(f.sourceList()) != 3 {
		t.Errorf("the second send: %+v, and Waymarks holds %d sources", done, len(f.sourceList()))
	}

	// A page changed here goes again, as a source that replaces the first.
	g.builtinStore(func(_ *tenant.Store, store knowledge.Store) {
		if _, err := store.WritePage(context.Background(), knowledge.NewPage{Space: "home", Path: "garden/beds", Title: "Raised beds", Kind: "project",
			Body: "The raised beds get tomatoes, basil and beans [[source:" + cited + "]].", Sources: []string{cited}}); err != nil {
			t.Fatal(err)
		}
	})
	g.call("GET", "knowledge/waymarks/move", nil, http.StatusOK, &st)
	if !st.Can || st.Changed != 1 || st.Sent != 2 || st.Waiting != 2 {
		t.Errorf("after a page changed: %+v", st)
	}
	// And the owner makes the sensitive space in Waymarks, so its page may go.
	f.mu.Lock()
	f.spaces["health"] = "sensitive"
	f.mu.Unlock()
	done = crossing.Report{}
	raw = g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.SentAgain != 1 || done.Sent != 1 || done.Already != 2 || done.Held != 1 || len(done.Items) != 1 {
		t.Errorf("the third send: %s", raw)
	}
	sent = f.sourceList()
	if len(sent) != 5 || sent[3].Replaces != page.ID || sent[page.ID-1].ReplacedBy != sent[3].ID || !strings.Contains(sent[3].text, "beans") {
		t.Errorf("the changed page there: %+v", sent)
	}
	if sent[4].Space != "health" || !strings.Contains(sent[4].text, "insomnia") {
		t.Errorf("the sensitive page there: %+v", sent[4])
	}

	// Nothing was taken out of the built-in store.
	g.builtinStore(func(_ *tenant.Store, store knowledge.Store) {
		entries, err := store.Catalog(context.Background())
		if err != nil || len(entries) != 3 {
			t.Errorf("the built-in store lists %d pages, error %v, want its three", len(entries), err)
		}
	})

	// With Waymarks down nothing is sent, and the answer says so.
	g.builtinStore(func(_ *tenant.Store, store knowledge.Store) {
		if _, err := store.WritePage(context.Background(), knowledge.NewPage{Space: "home", Path: "shed", Title: "Shed", Body: "The shed roof is felted."}); err != nil {
			t.Fatal(err)
		}
	})
	f.server.Close()
	raw = g.call("POST", "knowledge/waymarks/move", nil, http.StatusServiceUnavailable, nil)
	if !strings.Contains(raw, `"unavailable"`) {
		t.Errorf("with Waymarks down the answer is %s", raw)
	}
	g.call("GET", "knowledge/waymarks/move", nil, http.StatusOK, &st)
	if st.Waiting != 2 {
		t.Errorf("with Waymarks down, %d wait, want the new page and the one held", st.Waiting)
	}
}

// A page whose cited source did not go waits for it, since it would lose
// the citation for good; two sends at once are one; and a page marked
// sensitive after it went is said to be where Waymarks does not know that.
func TestASendKeepsCitationsAndIsOneAtATime(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	admin := f.token("keeper")
	g.set("knowledge.adapter", "built-in")
	g.kept("home", "health", "odd")
	g.serve()
	g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: f.server.URL, AdminToken: admin}, http.StatusOK, nil)

	f.mu.Lock()
	f.adding = func(name string) bool { return name != "seed-order" }
	f.mu.Unlock()
	var done crossing.Report
	raw := g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.Sent != 2 || done.Failed != 1 || done.Left != 1 || done.Held != 1 || !strings.Contains(raw, "a source it cites did not go") {
		t.Fatalf("with one source failing: %s", raw)
	}
	for _, s := range f.sourceList() {
		if s.Name == "garden/beds.md" {
			t.Errorf("the page went without the source it cites: %q", s.text)
		}
	}

	// While one send is under way another is refused, and sends nothing.
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f.mu.Lock()
	f.adding = func(string) bool {
		once.Do(func() { close(entered); <-release })
		return true
	}
	f.mu.Unlock()
	first := make(chan crossing.Report, 1)
	go func() {
		var out crossing.Report
		g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &out)
		first <- out
	}()
	<-entered
	if raw := g.call("POST", "knowledge/waymarks/move", nil, http.StatusConflict, nil); !strings.Contains(raw, `"busy"`) {
		t.Errorf("a second send at the same time: %s", raw)
	}
	close(release)
	if done := <-first; done.Sent != 2 || done.Already != 2 || done.Held != 1 {
		t.Errorf("the send once the source goes: %+v", done)
	}
	cites := false
	for _, s := range f.sourceList() {
		cites = cites || s.Name == "garden/beds.md" && strings.Contains(s.text, "basil [[source:")
	}
	if !cites || len(f.sourceList()) != 4 {
		t.Errorf("Waymarks holds %+v, want four sources and the page citing its own", f.sourceList())
	}

	// A group marked sensitive after its page went.
	g.builtinStore(func(_ *tenant.Store, store knowledge.Store) {
		if err := store.SetLabel(context.Background(), "odd", knowledge.LabelSensitive); err != nil {
			t.Fatal(err)
		}
	})
	done = crossing.Report{}
	raw = g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.Already != 4 || done.Sent != 0 || !strings.Contains(raw, "went before it was marked") {
		t.Errorf("after a group was marked sensitive here: %s", raw)
	}
}
