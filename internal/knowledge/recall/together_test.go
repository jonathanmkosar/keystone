package recall_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

// Several stores, read as one (P28-03). The second store here is a
// built-in store of its own under another name. Every word is invented.

const shelf = "shelf"

// shelves holds what each test's person has on their shelf.
var shelves = struct {
	of    map[*tenant.Store]*tenant.Store
	twins map[string]string
	wait  time.Duration
	down  bool
}{of: map[*tenant.Store]*tenant.Store{}}

func init() {
	knowledge.Register(shelf, func(ctx context.Context, t *tenant.Store) (knowledge.Store, error) {
		ks, err := knowledge.Open(ctx, builtin.Name, shelves.of[t])
		return slow{ks}, err
	})
	knowledge.Describe(shelf, knowledge.About{Holds: func(_ context.Context, t *tenant.Store) (bool, error) { return shelves.of[t] != nil, nil }})
	knowledge.RegisterCopies(func(_ context.Context, _ *tenant.Store, main, other string) (map[string]string, error) {
		if main == builtin.Name && other == shelf {
			return shelves.twins, nil
		}
		return nil, nil
	})
}

// slow is a store that takes its time, or is down.
type slow struct{ knowledge.Store }

func (s slow) Search(ctx context.Context, q knowledge.Query) ([]knowledge.Hit, error) {
	if shelves.down {
		return nil, knowledge.ErrUnavailable
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(shelves.wait):
	}
	return s.Store.Search(ctx, q)
}

func (s slow) Catalog(ctx context.Context) ([]knowledge.Entry, error) {
	if shelves.down {
		return nil, knowledge.ErrUnavailable
	}
	return s.Store.Catalog(ctx)
}

type two struct {
	t           *testing.T
	s           *tenant.Store
	main, other knowledge.Store
}

func twoStores(t *testing.T) two {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	var stores []*tenant.Store
	for _, name := range []string{"Shelf Person", "Their shelf"} {
		p, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		stores = append(stores, s)
	}
	shelves.of[stores[0]], shelves.twins, shelves.wait, shelves.down = stores[1], nil, 0, false
	t.Cleanup(func() { delete(shelves.of, stores[0]) })
	open := func(s *tenant.Store) knowledge.Store {
		ks, err := knowledge.Open(context.Background(), builtin.Name, s)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ks.Close() })
		return ks
	}
	return two{t, stores[0], open(stores[0]), open(stores[1])}
}

func (w two) page(ks knowledge.Store, space, path, title, body string) knowledge.Page {
	w.t.Helper()
	p, err := ks.WritePage(context.Background(), knowledge.NewPage{Space: space, Path: path, Title: title, Body: body})
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w two) source(ks knowledge.Store, name string, facts ...string) knowledge.Source {
	w.t.Helper()
	n := knowledge.NewSource{Space: "memory", Name: name, Origin: "keystone://chats/invented"}
	for _, f := range facts {
		n.Facts = append(n.Facts, knowledge.Fact{Text: f})
	}
	s, err := ks.AddSource(context.Background(), n)
	if err != nil {
		w.t.Fatal(err)
	}
	return s
}

func (w two) all(b knowledge.Beside) knowledge.Store {
	w.t.Helper()
	ks, err := knowledge.OpenAll(context.Background(), builtin.Name, w.s, b)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { ks.Close() })
	return ks
}

func ids(hits []knowledge.Hit) (out []string) {
	for _, h := range hits {
		out = append(out, h.ID)
	}
	return out
}

func TestAnotherStoreIsReadBesideTheMainOne(t *testing.T) {
	w, ctx := twoStores(t), context.Background()
	here := w.page(w.main, "garden", "beans", "Beans", "Runner beans like the north bed.")
	there := w.page(w.other, "garden", "peas", "Peas", "Peas follow the beans in the north bed.")
	private := w.page(w.other, "health", "sleep", "Sleep", "Beans at night are a poor idea.")
	if err := w.other.SetLabel(ctx, "health", knowledge.LabelSensitive); err != nil {
		t.Fatal(err)
	}
	all := w.all(knowledge.Beside{})

	entries, err := all.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Space+"/"+e.Path+" "+e.ID+" "+string(e.Label))
	}
	want := []string{"garden/beans " + here.ID + " normal", "garden/peas shelf:" + there.ID + " normal", "health/sleep shelf:" + private.ID + " sensitive"}
	if !slices.Equal(got, want) {
		t.Errorf("the catalog is %q, want %q", got, want)
	}

	hits, err := all.Search(ctx, knowledge.Query{Text: "beans", Limit: 10})
	if err != nil || len(hits) != 3 || hits[0].ID != here.ID {
		t.Fatalf("the search found %v: %v", ids(hits), err)
	}
	for _, h := range hits {
		// Fixed rule 3: a thing keeps the label its own store gave it.
		if h.Label.Sensitive() != (h.ID == "shelf:"+private.ID) {
			t.Errorf("%s carries the label %q", h.ID, h.Label)
		}
		p, err := all.ReadPage(ctx, h.ID)
		if err != nil || p.ID != h.ID || p.Label != h.Label {
			t.Errorf("reading %s gave %s, %q: %v", h.ID, p.ID, p.Label, err)
		}
	}
	if hits, _ := all.Search(ctx, knowledge.Query{Text: "beans", Limit: 2}); len(hits) != 2 {
		t.Errorf("a search for 2 gave %d", len(hits))
	}

	// What writes goes to the main store, and an id of another is no page there.
	w.source(all, "Facts from a chat", "The gate squeaks.")
	if n, _ := w.other.Sources(ctx); len(n) != 0 {
		t.Error("a source was written to the store that is only read")
	}
	if err := all.RemovePage(ctx, "shelf:"+there.ID); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("removing another store's page answered %v", err)
	}
	if _, err := w.other.ReadPage(ctx, there.ID); err != nil {
		t.Errorf("another store's page went: %v", err)
	}
}

func TestAThingInBothStoresIsFoundOnce(t *testing.T) {
	w, ctx := twoStores(t), context.Background()
	// Sent across, and known to have been.
	mine := w.source(w.main, "Facts one", "The oven runs hot.")
	sent := w.source(w.other, "sent from Keystone", "The oven runs hot.")
	shelves.twins = map[string]string{knowledge.Key(knowledge.HitSource, sent.ID): mine.ID}
	// Brought over in a copy: the same words under the same name.
	w.source(w.main, "Facts two", "The oven door sticks.")
	w.source(w.other, "Facts two", "The oven door sticks.")
	// The same name, and other words.
	w.source(w.main, "Facts three", "The oven light is out.")
	w.source(w.other, "Facts three", "The oven is on the left.")
	// A page at one place in both is the one that is written to.
	w.page(w.main, "home", "oven", "The oven", "Oven: bought second hand.")
	w.page(w.other, "home", "oven", "The oven", "Oven: bought new.")

	all := w.all(knowledge.Beside{})
	hits, err := all.Search(ctx, knowledge.Query{Text: "oven", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var from []string
	for _, h := range hits {
		if strings.HasPrefix(h.ID, "shelf:") {
			from = append(from, h.Title)
		}
	}
	if len(hits) != 5 || !slices.Equal(from, []string{"Facts three"}) {
		t.Errorf("the search found %d, and from the shelf %q", len(hits), from)
	}
	entries, _ := all.Catalog(ctx)
	if len(entries) != 1 || strings.Contains(entries[0].ID, ":") {
		t.Errorf("the catalog lists %+v", entries)
	}
}

func TestAnotherStoresOwnBarHoldsItsHits(t *testing.T) {
	w := twoStores(t)
	w.page(w.other, "garden", "peas", "Peas", "Peas in the north bed.")
	for bar, want := range map[float64]int{0: 1, 1e9: 0} {
		all := w.all(knowledge.Beside{Bar: func(adapter string, meaning bool) float64 {
			if adapter != shelf || meaning {
				t.Errorf("the bar of %s was asked for, by meaning %v", adapter, meaning)
			}
			return bar
		}})
		hits, err := all.Search(context.Background(), knowledge.Query{Text: "peas", Limit: 5})
		if err != nil || len(hits) != want || (want == 1 && !hits[0].Passed) {
			t.Errorf("with a bar of %v the search found %+v: %v", bar, hits, err)
		}
	}
}

func TestAStoreThatIsSlowOrDownNeverStopsTheMainOne(t *testing.T) {
	w := twoStores(t)
	here := w.page(w.main, "garden", "beans", "Beans", "Runner beans.")
	w.page(w.other, "garden", "peas", "Peas", "Not beans.")
	var failed []string
	all := w.all(knowledge.Beside{Failed: func(name string) { failed = append(failed, name) }})
	ask := func() {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		hits, err := all.Search(ctx, knowledge.Query{Text: "beans", Limit: 5})
		if err != nil || !slices.Equal(ids(hits), []string{here.ID}) || ctx.Err() != nil {
			t.Errorf("the search gave %v: %v, and the time left is %v", ids(hits), err, ctx.Err())
		}
	}
	shelves.wait = time.Minute
	ask()
	shelves.wait, shelves.down = 0, true
	ask()
	if !slices.Equal(failed, []string{shelf, shelf}) {
		t.Errorf("told of %q", failed)
	}
}

func TestWithNothingElsewhereItIsTheOneStore(t *testing.T) {
	w := twoStores(t)
	delete(shelves.of, w.s)
	if ks := w.all(knowledge.Beside{}); knowledge.Unwrap(ks) == nil {
		t.Error("no store")
	}
	names, err := knowledge.Others(context.Background(), w.s, builtin.Name)
	if err != nil || len(names) != 0 {
		t.Errorf("others are %q: %v", names, err)
	}
	for id, ok := range map[string]bool{"shelf:p1": true, "p1": false, "nowhere:p1": false, "shelf:": false, "keystone://chats/x": false} {
		if _, _, got := knowledge.Elsewhere(id); got != ok {
			t.Errorf("Elsewhere(%q) is %v", id, got)
		}
	}
}
