package knowledge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"keystone/internal/tenant"
)

// Several stores (P28-03). A person writes to one store, the one their
// knowledge.adapter names, and may hold things in another: they began on
// one and changed, or the older one is still being sent across. OpenAll
// hands back the first with the others read beside it. Everything that
// writes goes to the first alone.
//
// What comes from another store carries its adapter in its id, as in
// "built-in:p12", so an id still means one thing. Each store is read as
// Open hands it back, so what the person withdrew there stays out, and each
// thing keeps the label its own store gave it (fixed rule 3).

// SettingReadOthers says whether a person's other stores are read too.
const SettingReadOthers = "knowledge.read_others"

// Holds says whether a person has anything in one adapter's store, or a way
// to reach one. It must be cheap, and call nothing outside this machine.
type Holds func(ctx context.Context, t *tenant.Store) (bool, error)

// Copies lists what one adapter's store holds that was sent there from the
// main store, or sent to the main store from there: the same thing twice.
// Each key is Key(type, id) by the other store's ids, and its value is the
// id of the same thing in the main store.
type Copies func(ctx context.Context, t *tenant.Store, main, other string) (map[string]string, error)

var (
	abouts = map[string]About{}
	copies []Copies
)

// About is what an adapter says of itself, so nothing outside it has to
// know its name.
type About struct {
	// Holds tells whether a person has something in this store. A store that
	// does not say is never read beside another.
	Holds Holds
	// VectorsHow tells a person what to do so the store takes page vectors,
	// when it can and does not yet.
	VectorsHow string
}

// Describe keeps what an adapter says of itself. It calls it beside Register.
func Describe(name string, a About) {
	mu.Lock()
	defer mu.Unlock()
	abouts[name] = a
}

// Described is what an adapter said of itself.
func Described(name string) About {
	mu.RLock()
	defer mu.RUnlock()
	return abouts[name]
}

// RegisterCopies adds one way things are sent between two stores.
func RegisterCopies(c Copies) {
	mu.Lock()
	defer mu.Unlock()
	copies = append(copies, c)
}

// Key names one page or source in a set.
func Key(hitType, id string) string { return hitType + " " + id }

// Twins lists what is in both the main store and another, as Copies does.
func Twins(ctx context.Context, t *tenant.Store, main, other string) (map[string]string, error) {
	mu.RLock()
	sent := slices.Clone(copies)
	mu.RUnlock()
	out := map[string]string{}
	for _, c := range sent {
		same, err := c(ctx, t, main, other)
		if err != nil {
			return nil, fmt.Errorf("what is in both %s and %s: %w", main, other, err)
		}
		for key, id := range same {
			out[key] = id
		}
	}
	return out, nil
}

// Elsewhere splits an id that names a thing in another store than the main
// one: the adapter and the id it has there.
func Elsewhere(id string) (adapter, inside string, ok bool) {
	adapter, inside, ok = strings.Cut(id, ":")
	if !ok || inside == "" {
		return "", id, false
	}
	mu.RLock()
	defer mu.RUnlock()
	if _, known := openers[adapter]; !known {
		return "", id, false
	}
	return adapter, inside, true
}

// Others are the adapters of the stores a person holds something in beside
// the main one, sorted.
func Others(ctx context.Context, t *tenant.Store, main string) ([]string, error) {
	if t == nil || main == "" || main == None {
		return nil, nil
	}
	mu.RLock()
	var ask []string
	asked := map[string]Holds{}
	for name, a := range abouts {
		if name != main && a.Holds != nil {
			ask = append(ask, name)
			asked[name] = a.Holds
		}
	}
	mu.RUnlock()
	sort.Strings(ask)
	var out []string
	var problems error
	for _, name := range ask {
		has, err := asked[name](ctx, t)
		if err != nil {
			problems = errors.Join(problems, fmt.Errorf("whether there is anything in %s: %w", name, err))
			continue
		}
		if has {
			out = append(out, name)
		}
	}
	return out, problems
}

// Beside says how other stores are read.
type Beside struct {
	// Bar is the relevance bar of one adapter's search, by words or by
	// meaning. Scores are on each store's own scale, so another store's hits
	// are held to its own bar here. Nil leaves none out.
	Bar func(adapter string, meaning bool) float64
	// Logf hears of another store that did not answer. It never stops the
	// main one.
	Logf func(format string, args ...any)
	// Failed is told the adapter of another store that did not answer.
	Failed func(adapter string)
}

// OpenAll opens the person's main store with their others read beside it.
// With no other it is Open. Another store that does not open is left out,
// and heard of.
func OpenAll(ctx context.Context, name string, t *tenant.Store, b Beside) (Store, error) {
	main, err := Open(ctx, name, t)
	if err != nil {
		return nil, err
	}
	if b.Logf == nil {
		b.Logf = func(string, ...any) {}
	}
	names, err := Others(ctx, t, name)
	if err != nil {
		b.Logf("knowledge: reading other stores beside %s: %v", name, err)
	}
	all := &together{Store: main, b: b}
	for _, other := range names {
		ks, err := Open(ctx, other, t)
		if err != nil {
			b.Logf("knowledge: %s is not read beside %s: %v", other, name, err)
			if b.Failed != nil {
				b.Failed(other)
			}
			continue
		}
		twins, err := Twins(ctx, t, name, other)
		if err != nil {
			b.Logf("knowledge: %v", err) // each thing in both is then found twice, and none is missed
		}
		all.others = append(all.others, otherStore{name: other, ks: ks, twins: twins})
	}
	if len(all.others) == 0 {
		return main, nil
	}
	return all, nil
}

type otherStore struct {
	name  string
	ks    Store
	twins map[string]string
}

// twice says the main store has this too.
func (o otherStore) twice(hitType, id string) bool {
	_, ok := o.twins[Key(hitType, id)]
	return ok
}

// id is the id a thing of this store has outside it.
func (o otherStore) id(inside string) string { return o.name + ":" + inside }

// together is the main store with others read beside it. Every call it does
// not name goes to the main store alone.
type together struct {
	Store
	others []otherStore
	b      Beside
}

func (a *together) Capabilities() Capabilities {
	c := a.Store.Capabilities()
	for _, o := range a.others {
		other := o.ks.Capabilities()
		c.CatalogMarker = c.CatalogMarker && other.CatalogMarker
	}
	return c
}

func (a *together) Close() error {
	err := a.Store.Close()
	for _, o := range a.others {
		err = errors.Join(err, o.ks.Close())
	}
	return err
}

// at finds the store an id names.
func (a *together) at(id string) (otherStore, string, bool) {
	name, inside, ok := Elsewhere(id)
	if !ok {
		return otherStore{}, "", false
	}
	for _, o := range a.others {
		if o.name == name {
			return o, inside, true
		}
	}
	return otherStore{}, "", false
}

// spare is how long another store may take: half of the time there is, so
// one that is slow or down never costs the main store's answer.
func spare(ctx context.Context) (context.Context, context.CancelFunc) {
	if at, ok := ctx.Deadline(); ok {
		return context.WithTimeout(ctx, time.Until(at)/2)
	}
	return context.WithCancel(ctx)
}

// beside asks every other store at once, while main is asked, and returns
// what each said, in order. One that fails is heard of and has no answer.
func beside[T any](ctx context.Context, a *together, main func() error, ask func(ctx context.Context, o otherStore) (T, error)) ([]T, error) {
	octx, stop := spare(ctx)
	defer stop()
	got := make([]*T, len(a.others))
	failed := make([]bool, len(a.others))
	var wg sync.WaitGroup
	for i, o := range a.others {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := ask(octx, o)
			if err != nil {
				if ctx.Err() == nil {
					a.b.Logf("knowledge: %s did not answer, so what is there is left out: %v", o.name, err)
				}
				failed[i] = true
				return
			}
			got[i] = &v
		}()
	}
	err := main()
	if err != nil {
		stop()
	}
	wg.Wait()
	if err != nil {
		return nil, err
	}
	var out []T
	for i, v := range got {
		if v != nil {
			out = append(out, *v)
		}
		if failed[i] && a.b.Failed != nil {
			a.b.Failed(a.others[i].name)
		}
	}
	return out, nil
}

func (a *together) Catalog(ctx context.Context) ([]Entry, error) {
	var out []Entry
	more, err := beside(ctx, a, func() (err error) { out, err = a.Store.Catalog(ctx); return err },
		func(ctx context.Context, o otherStore) ([]Entry, error) {
			list, err := o.ks.Catalog(ctx)
			var mine []Entry
			for _, e := range list {
				if !o.twice(HitPage, e.ID) {
					e.ID = o.id(e.ID)
					mine = append(mine, e)
				}
			}
			return mine, err
		})
	if err != nil {
		return nil, err
	}
	// A page kept at the same place in both is the main store's.
	at := map[string]bool{}
	for _, e := range out {
		at[e.Space+"\x00"+e.Path] = true
	}
	out = slices.Clone(out)
	for _, list := range more {
		for _, e := range list {
			if !at[e.Space+"\x00"+e.Path] {
				at[e.Space+"\x00"+e.Path] = true
				out = append(out, e)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Space != out[j].Space {
			return out[i].Space < out[j].Space
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

func (a *together) CatalogMarker(ctx context.Context) (string, error) {
	if !a.Capabilities().CatalogMarker {
		return "", ErrNotSupported
	}
	mark, err := a.Store.CatalogMarker(ctx)
	if err != nil {
		return "", err
	}
	for _, o := range a.others {
		m, err := o.ks.CatalogMarker(ctx)
		if err != nil {
			m = "unread" // its pages are left out until it answers
		}
		mark += "|" + o.name + "=" + m
	}
	return mark, nil
}

// Search asks every store and takes the best of each in turn: the first of
// the main store's, the first of the next's, and so on. Two stores' scores
// are on two scales, so places are merged and never scores.
func (a *together) Search(ctx context.Context, q Query) ([]Hit, error) {
	var first []Hit
	more, err := beside(ctx, a, func() (err error) { first, err = a.Store.Search(ctx, q); return err },
		func(ctx context.Context, o otherStore) ([]Hit, error) { return a.searchOther(ctx, o, q) })
	if err != nil {
		return nil, err
	}
	lists := [][]Hit{first}
	for _, hits := range more {
		lists = append(lists, a.newTo(ctx, first, hits))
	}
	var out []Hit
	for at := 0; ; at++ {
		left := false
		for _, l := range lists {
			if at < len(l) {
				left = true
				out = append(out, l[at])
			}
		}
		if !left {
			break
		}
	}
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func (a *together) searchOther(ctx context.Context, o otherStore, q Query) ([]Hit, error) {
	meaning := len(q.Vector) > 0
	if meaning && !o.ks.Capabilities().VectorSearch {
		if q.Text == "" {
			return nil, nil
		}
		q.Vector, q.Model, meaning = nil, "", false
	}
	hits, err := o.ks.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	bar := 0.0
	if a.b.Bar != nil {
		bar = a.b.Bar(o.name, meaning)
	}
	var out []Hit
	for _, h := range hits {
		if o.twice(h.Type, h.ID) || h.Score < bar {
			continue
		}
		h.ID, h.Passed = o.id(h.ID), true
		out = append(out, h)
	}
	return out, nil
}

// newTo leaves out of another store's hits what the main store found too: a
// copy of a memory that was brought from one to the other (P28-01) is in
// both. Two of one kind, title and space are read, and the same words are
// the same thing.
func (a *together) newTo(ctx context.Context, first, hits []Hit) []Hit {
	words := func(h Hit) (string, bool) {
		if h.Type == HitPage {
			p, err := a.ReadPage(ctx, h.ID)
			return strings.TrimSpace(p.Body), err == nil
		}
		s, err := a.ReadSource(ctx, h.ID)
		return strings.TrimSpace(s.Text), err == nil
	}
	return slices.DeleteFunc(hits, func(h Hit) bool {
		return slices.ContainsFunc(first, func(m Hit) bool {
			if m.Type != h.Type || m.Space != h.Space || m.Title != h.Title {
				return false
			}
			if h.Type == HitPage && m.Path == h.Path {
				return true // the main store's is the one that is written to
			}
			mine, ok := words(m)
			theirs, also := words(h)
			return ok && also && mine == theirs
		})
	})
}

func (a *together) ReadPage(ctx context.Context, id string) (Page, error) {
	o, inside, ok := a.at(id)
	if !ok {
		return a.Store.ReadPage(ctx, id)
	}
	p, err := o.ks.ReadPage(ctx, inside)
	if err != nil {
		return p, err
	}
	p.ID = id
	p.Sources = slices.Clone(p.Sources)
	for i, s := range p.Sources {
		p.Sources[i] = o.id(s)
	}
	return p, nil
}

func (a *together) ReadSource(ctx context.Context, id string) (Source, error) {
	o, inside, ok := a.at(id)
	if !ok {
		return a.Store.ReadSource(ctx, id)
	}
	s, err := o.ks.ReadSource(ctx, inside)
	if err != nil {
		return s, err
	}
	s.ID = id
	return s, nil
}
