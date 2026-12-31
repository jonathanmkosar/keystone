package portable

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/facts"
	"keystone/internal/knowledge/memory"
	"keystone/internal/knowledge/personmap"
	"keystone/internal/memfile"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

var (
	ctx = context.Background()
	at  = time.Date(2026, 12, 20, 9, 30, 0, 123e6, time.UTC)
)

type person struct {
	t  *testing.T
	s  *tenant.Store
	ks knowledge.Store
}

func people(t *testing.T, names ...string) []person {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	var out []person
	for _, name := range names {
		p, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		ks, err := knowledge.Open(ctx, builtin.Name, s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ks.Close() })
		out = append(out, person{t, s, ks})
	}
	return out
}

func (p person) write() (memfile.Bundle, Counts) {
	p.t.Helper()
	b, n, err := Write(ctx, p.s, p.ks, builtin.Name, at.AddDate(0, 0, 5))
	if err != nil {
		p.t.Fatal(err)
	}
	files, err := b.Files()
	if err != nil {
		p.t.Fatal(err)
	}
	if b, err = memfile.Read(files); err != nil {
		p.t.Fatal(err)
	}
	return b, n
}

func (p person) take(b memfile.Bundle) Taken {
	p.t.Helper()
	got, err := Take(ctx, p.s, p.ks, builtin.Name, b, at.AddDate(0, 0, 6), 4000)
	if err != nil {
		p.t.Fatal(err)
	}
	return got
}

func (p person) page(n knowledge.NewPage) knowledge.Page {
	p.t.Helper()
	got, err := p.ks.WritePage(ctx, n)
	if err != nil {
		p.t.Fatal(err)
	}
	return got
}

// fill gives a person one of everything: a page with its source, a private
// group, a letter kept to the letter, a source no page cites, a fact that
// was replaced, one said twice, one said in mail, and a profile.
func (p person) fill() {
	t := p.t
	t.Helper()
	learn := func(space, ref string, when time.Time, words ...string) knowledge.Source {
		n := knowledge.NewSource{Space: space, Name: "Facts " + ref, Origin: "keystone://chats/" + ref, Dated: when.Format(day)}
		var list []facts.Fact
		for _, w := range words {
			n.Facts = append(n.Facts, knowledge.Fact{Text: w})
		}
		src, err := p.ks.AddSource(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range words {
			list = append(list, facts.Fact{Words: w, Adapter: builtin.Name, Space: space, SourceID: src.ID, SaidIn: facts.InChat, Ref: ref, Stated: true, Sensitive: src.Label.Sensitive(), Seen: when})
		}
		if err := facts.Learn(ctx, p.s, list...); err != nil {
			t.Fatal(err)
		}
		if err := memory.Brought(ctx, p.s, ref, nil, memory.Pass{SourceID: src.ID, Space: space, Sensitive: src.Label.Sensitive(), Facts: words, Created: when}); err != nil {
			t.Fatal(err)
		}
		return src
	}
	if err := p.ks.SetLabel(ctx, "health", knowledge.LabelSensitive); err != nil {
		t.Fatal(err)
	}
	was := learn("topics", "c1/t1", at, "The bins go out on Tuesday.", "The gate sticks.")
	learn("topics", "c1/t2", at.AddDate(0, 0, 1), "The bins go out on Friday.", "The gate sticks in the rain.")
	learn("health", "c2/t1", at, "The knee is better.")
	letter, err := p.ks.AddSource(ctx, knowledge.NewSource{Space: "topics", Name: "A letter", Dated: "2026-11-02", Text: "Dear neighbour,\n\n  - keep this as it is\n"})
	if err != nil {
		t.Fatal(err)
	}
	if err := facts.Learn(ctx, p.s, facts.Fact{Words: "The roofer comes in May.", SaidIn: facts.InMail, Ref: "m1", Sensitive: true, Seen: at}); err != nil {
		t.Fatal(err)
	}
	all, err := facts.All(ctx, p.s, builtin.Name)
	if err != nil {
		t.Fatal(err)
	}
	of := func(words string) facts.Fact {
		return all[slices.IndexFunc(all, func(f facts.Fact) bool { return f.Words == words })]
	}
	if err := facts.Settle(ctx, p.s, of("The bins go out on Friday."), facts.Verdict{Replaces: []facts.Fact{of("The bins go out on Tuesday.")}}); err != nil {
		t.Fatal(err)
	}
	if err := facts.Settle(ctx, p.s, of("The gate sticks in the rain."), facts.Verdict{Same: []facts.Fact{of("The gate sticks.")}}); err != nil {
		t.Fatal(err)
	}
	p.page(knowledge.NewPage{Space: "topics", Path: "house/bins", Title: "The bins", Kind: "topic", Body: "When they go out.\n\n- Friday\n", Sources: []string{letter.ID, was.ID}})
	p.page(knowledge.NewPage{Space: "health", Path: "knee", Title: "The knee", Body: "Better <now> & \"fine\"."})
	if _, err := personmap.SetProfile(ctx, p.s, "I look after a garden.", 4000); err != nil {
		t.Fatal(err)
	}
}

// A copy brought in by another person is the same memory: written out
// again, it is the same records.
func TestACopyLosesNothing(t *testing.T) {
	who := people(t, "Copy Person One", "Copy Person Two")
	one, two := who[0], who[1]
	one.fill()
	b, n := one.write()
	if n.Pages != 2 || n.Sources != 4 || n.Facts != 6 || n.Spaces != 2 || !n.HasWords {
		t.Fatalf("the copy holds %+v", n)
	}
	got := two.take(b)
	if got.Added != 2 || got.Sources != 4 || got.Facts != 6 || !got.Profile || len(got.Skipped) != 0 || !reflect.DeepEqual(got.Spaces, []string{"health", "topics"}) {
		t.Fatalf("bringing it in did %+v", got)
	}

	again, _ := two.write()
	for _, kind := range []string{kindSpace, kindSource, kindWords, kindFact, kindCore} {
		if have, want := plain(again.Items[kind]), plain(b.Items[kind]); !reflect.DeepEqual(have, want) {
			t.Errorf("%s:\n%s\nwant\n%s", kind, strings.Join(have, "\n"), strings.Join(want, "\n"))
		}
	}

	// What was replaced is not given as current, and what it was is kept.
	old, err := facts.Replaced(ctx, two.s, builtin.Name)
	if err != nil || len(old) != 1 || old[0].Fact != "The bins go out on Tuesday." || old[0].Now != "The bins go out on Friday." {
		t.Errorf("what was replaced: %+v, %v", old, err)
	}
	// A private group is private before anybody marks it.
	knee, err := two.ks.Search(ctx, knowledge.Query{Text: "knee"})
	if err != nil || len(knee) != 2 || !knee[0].Label.Sensitive() || !knee[1].Label.Sensitive() {
		t.Errorf("the knee is found as %+v, %v", knee, err)
	}

	// Brought in twice, nothing changes.
	if got := two.take(b); got.Added+got.Changed+got.Sources+got.Facts != 0 || got.Same != 2 || len(got.Skipped) != 0 {
		t.Errorf("a second time did %+v", got)
	}
}

// plain sorts records, for a comparison that does not rest on their order.
func plain(list []json.RawMessage) []string {
	out := make([]string, len(list))
	for i, r := range list {
		out[i] = string(r)
	}
	slices.Sort(out)
	return out
}

func TestWhatIsNewerHereStays(t *testing.T) {
	who := people(t, "Copy Person One", "Copy Person Two")
	one, two := who[0], who[1]
	one.fill()
	b, _ := one.write()
	two.take(b)
	mine := two.page(knowledge.NewPage{Space: "topics", Path: "house/bins", Title: "The bins", Kind: "topic", Body: "Saturday now."})
	if _, err := personmap.SetProfile(ctx, two.s, "I keep bees.", 4000); err != nil {
		t.Fatal(err)
	}
	got := two.take(b)
	if got.Kept != 1 || got.Changed != 0 || got.Profile || len(got.Skipped) != 1 {
		t.Errorf("bringing an older copy in did %+v", got)
	}
	if p, err := two.ks.ReadPage(ctx, mine.ID); err != nil || p.Body != "Saturday now." {
		t.Errorf("the page here reads %q, %v", p.Body, err)
	}
	// A page the copy has newer is changed, and keeps its id.
	for i, raw := range b.Items[kindPage] {
		b.Items[kindPage][i] = json.RawMessage(strings.Replace(string(raw), `"modified":"20`, `"modified":"21`, 1))
	}
	if got := two.take(b); got.Changed != 1 {
		t.Errorf("a newer copy did %+v", got)
	}
	if p, err := two.ks.ReadPage(ctx, mine.ID); err != nil || !strings.Contains(p.Body, "Friday") || len(p.Sources) != 2 {
		t.Errorf("the page reads %+v, %v", p, err)
	}
}

// What came with a copy is forgotten as anything else is, and what was
// forgotten is in no later copy.
func TestWhatCameWithACopyCanBeForgotten(t *testing.T) {
	who := people(t, "Copy Person One", "Copy Person Two")
	one, two := who[0], who[1]
	one.fill()
	b, _ := one.write()
	two.take(b)
	list, total, err := memory.Remembered(ctx, two.s, 0)
	if err != nil || total != 3 {
		t.Fatalf("what is remembered: %d, %v", total, err)
	}
	src := list[slices.IndexFunc(list, func(p memory.Pass) bool { return slices.Contains(p.Facts, "The gate sticks.") })]
	ch, err := memory.Apply(ctx, two.s, two.ks, builtin.Name, memory.Edit{SourceID: src.SourceID, Fact: "The gate sticks."}, 500)
	if err != nil || !ch.Removed || !reflect.DeepEqual(ch.Facts, []string{"The bins go out on Tuesday."}) {
		t.Fatalf("forgetting did %+v, %v", ch, err)
	}
	if err := facts.Moved(ctx, two.s, builtin.Name, src.SourceID, ch.NewSourceID, "The gate sticks.", ""); err != nil {
		t.Fatal(err)
	}
	// The older copy does not bring it back.
	if got := two.take(b); got.Sources != 0 || got.Facts != 0 || len(got.Skipped) != 1 {
		t.Errorf("the older copy did %+v", got)
	}
	later, _ := two.write()
	raw, _ := json.Marshal(later.Items)
	if strings.Contains(string(raw), "The gate sticks.") || !strings.Contains(string(raw), "The gate sticks in the rain.") {
		t.Errorf("a later copy holds %s", raw)
	}
}

// noLabels is a store that labels its own spaces and lists no sources, as
// Waymarks does.
type noLabels struct{ knowledge.Store }

func (s noLabels) Capabilities() knowledge.Capabilities {
	c := s.Store.Capabilities()
	c.SetLabel, c.ListSources, c.WritePage = false, false, false
	return c
}

// Fixed rule 3: a private thing goes nowhere that is not private.
func TestAPrivateGroupIsHeldBackFromAStoreWithoutOne(t *testing.T) {
	who := people(t, "Copy Person One", "Copy Person Two")
	one, two := who[0], who[1]
	one.fill()
	b, _ := one.write()
	got, err := Take(ctx, two.s, noLabels{two.ks}, builtin.Name, b, at, 4000)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sources != 3 || got.Added != 0 || slices.Contains(got.Spaces, "health") || len(got.Skipped) != 2 {
		t.Errorf("bringing it in did %+v", got)
	}
	if hits, _ := two.ks.Search(ctx, knowledge.Query{Text: "knee"}); len(hits) != 0 {
		t.Errorf("the knee went in: %+v", hits)
	}
	// And a copy of such a store holds what Keystone put there.
	back, n, err := Write(ctx, two.s, noLabels{two.ks}, builtin.Name, at)
	if err != nil || n.Sources != 2 || len(back.Items[kindFact]) != 5 {
		t.Errorf("a copy of it holds %+v, %v", n, err)
	}
}

// Another assistant's file, as the format's own sample has it: its
// memories come in as facts, what it marks as private to a private group,
// and what was deleted does not.
func TestAnotherAssistantsMemory(t *testing.T) {
	p := people(t, "Copy Person One")[0]
	b := memfile.Bundle{Generator: "some-assistant/2", Items: map[string][]json.RawMessage{}, Gone: []memfile.Tombstone{{TargetKind: "episode", TargetID: "ep_3"}}}
	for kind, rows := range map[string][]string{
		"episode": {
			`{"id":"ep_1","eventTime":"2026-02-02T00:00:00Z","summary":"Rust","details":"Learns Rust\nfor a side project.","sensitivity":"low"}`,
			`{"id":"ep_2","eventTime":"2026-02-03T00:00:00Z","summary":"","details":"Sees a doctor in May.","sensitivity":"high"}`,
			`{"id":"ep_3","eventTime":"2026-02-03T00:00:00Z","details":"Was deleted there.","sensitivity":"low"}`,
		},
		"fact":     {`{"id":"fact_1","episodeID":"ep_1","text":"The person learns Rust."}`, `{"id":"fact_2","episodeID":"elsewhere","text":"Keeps two cats."}`},
		"resource": {`{"id":"r1","title":"Boat notes","modified":"2026-01-01T00:00:00Z"}`, `{"id":"r2","title":"A file with no words","modified":"2026-01-01T00:00:00Z"}`},
		"chunk":    {`{"id":"c2","resourceID":"r1","position":1,"text":"Then varnish.","sensitivity":"low"}`, `{"id":"c1","resourceID":"r1","position":0,"text":"Sand first.","sensitivity":"low"}`},
		"edge":     {`{"id":"e1"}`},
	} {
		for _, r := range rows {
			b.Items[kind] = append(b.Items[kind], json.RawMessage(r))
		}
	}
	got := p.take(b)
	if got.Sources != 3 || got.Added != 1 || len(got.Skipped) != 1 || got.Skipped[0].File != "edge" || !reflect.DeepEqual(got.Spaces, []string{SpaceBrought, SpaceBroughtPrivate}) {
		t.Fatalf("bringing it in did %+v", got)
	}
	for words, want := range map[string]bool{"Rust": false, "doctor": true, "cats": true} {
		hits, err := p.ks.Search(ctx, knowledge.Query{Text: words})
		if err != nil || len(hits) != 1 || hits[0].Label.Sensitive() != want {
			t.Errorf("%s is found as %+v, %v", words, hits, err)
		}
	}
	if hits, _ := p.ks.Search(ctx, knowledge.Query{Text: "varnish"}); len(hits) != 1 || hits[0].Title != "Boat notes" {
		t.Errorf("the page is found as %+v", hits)
	}
	if hits, _ := p.ks.Search(ctx, knowledge.Query{Text: "deleted"}); len(hits) != 0 {
		t.Errorf("what was deleted there came in: %+v", hits)
	}
	if list, _, _ := memory.Remembered(ctx, p.s, 0); len(list) != 3 {
		t.Errorf("the Memory screen lists %d of them", len(list))
	}
	if again := p.take(b); again.Sources+again.Added != 0 {
		t.Errorf("a second time did %+v", again)
	}
}

// A person who changes stores takes their memory along in a copy: what the
// memory pass kept here is listed once, in the store it is in now.
func TestAMoveBetweenStoresListsNothingTwice(t *testing.T) {
	p := people(t, "Copy Person One")[0]
	p.fill()
	b, _ := p.write()
	before, _, err := memory.Remembered(ctx, p.s, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The store it goes to is empty: the same person's, with nothing in it.
	ids, _ := p.ks.Sources(ctx)
	for _, id := range ids {
		if err := p.ks.RemoveSource(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := p.take(b); got.Sources != 4 || len(got.Skipped) != 0 {
		t.Errorf("the move did %+v", got)
	}
	after, _, err := memory.Remembered(ctx, p.s, 0)
	if err != nil || len(after) != len(before) {
		t.Fatalf("%d are listed after the move, and %d before: %v", len(after), len(before), err)
	}
	for _, one := range after {
		if _, err := p.ks.ReadSource(ctx, one.SourceID); err != nil {
			t.Errorf("%v is listed at a source that is not here: %v", one.Facts, err)
		}
	}
}
