package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// A second store of the ordinary person's (P28-03): a built-in store that
// is another tenant's, under a name of its own. Every word is invented.
const shelfStore = "test-shelf"

var (
	shelfOf    = map[string]*tenant.Store{} // by the person's id
	shelfTwins map[string]string
)

func init() {
	knowledge.Register(shelfStore, func(ctx context.Context, t *tenant.Store) (knowledge.Store, error) {
		return knowledge.Open(ctx, builtin.Name, shelfOf[t.TenantID()])
	})
	knowledge.Describe(shelfStore, knowledge.About{Holds: func(_ context.Context, t *tenant.Store) (bool, error) { return shelfOf[t.TenantID()] != nil, nil }})
	knowledge.RegisterCopies(func(_ context.Context, _ *tenant.Store, main, other string) (map[string]string, error) {
		if other == shelfStore {
			return shelfTwins, nil
		}
		return nil, nil
	})
}

// shelve gives the ordinary person a shelf, and returns it.
func (g *rig) shelve() *tenant.Store {
	g.t.Helper()
	p, err := g.install.Create("Their shelf")
	if err != nil {
		g.t.Fatal(err)
	}
	s, err := g.install.Store(p.ID)
	if err != nil {
		g.t.Fatal(err)
	}
	shelfOf[g.ordinary.ID], shelfTwins = s, nil
	g.t.Cleanup(func() { delete(shelfOf, g.ordinary.ID); s.Close() })
	g.set(tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	return s
}

func TestAChatReadsThePersonsOtherStore(t *testing.T) {
	g := newRig(t)
	shelf, ctx := g.shelve(), context.Background()
	page, err := builtin.WritePage(ctx, shelf, builtin.NewPage{Space: "garden", Path: "peas", Title: "Peas", Body: "Peas go by the south wall."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := builtin.WritePage(ctx, shelf, builtin.NewPage{Space: "health", Path: "sleep", Title: "Sleep", Body: "Peas before bed did not help."}); err != nil {
		t.Fatal(err)
	}
	if err := builtin.SetLabel(ctx, shelf, "health", knowledge.LabelSensitive); err != nil {
		t.Fatal(err)
	}
	sv := g.serveScreens()

	var see MemoryOverview
	sv.call(g.ordinary.ID, "GET", "memory", "", http.StatusOK, &see)
	if len(see.Store.Also) != 1 || see.Store.Also[0] != (MemoryAlso{Adapter: shelfStore, Pages: 2}) || len(see.Spaces) != 0 {
		t.Errorf("the Memory screen says %+v", see.Store.Also)
	}
	var view MemoryPageView
	id := shelfStore + ":" + page.ID
	sv.call(g.ordinary.ID, "GET", "memory/pages/"+url.PathEscape(id), "", http.StatusOK, &view)
	if view.ID != id || view.Title != "Peas" || view.CanChange {
		t.Errorf("the page opened as %+v", view)
	}
	sv.call(g.ordinary.ID, "DELETE", "memory/pages/"+url.PathEscape(id), "", http.StatusNotFound, nil)

	found := func() string {
		var got string
		g.with(g.ordinary.ID, func(s *tenant.Store) {
			ks, err := sv.runner.openStores(ctx, s, builtin.Name)
			if err != nil {
				t.Fatal(err)
			}
			defer ks.Close()
			hits, err := ks.Search(ctx, knowledge.Query{Text: "peas"})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(hits)
			got = string(raw)
		})
		return got
	}
	if got := found(); !strings.Contains(got, id) {
		t.Errorf("a chat finds %s", got)
	}
	g.set(tenantsettings.Person, knowledge.SettingReadOthers, "false")
	if got := found(); strings.Contains(got, id) {
		t.Errorf("switched off, a chat finds %s", got)
	}
}

// A fact is forgotten where it is kept, and from the main store too when it
// was sent there.
func TestAFactIsForgottenInEveryStoreThatHoldsIt(t *testing.T) {
	g := newRig(t)
	shelf, ctx := g.shelve(), context.Background()
	open := func(s *tenant.Store) knowledge.Store {
		ks, err := knowledge.Open(ctx, builtin.Name, s)
		if err != nil {
			t.Fatal(err)
		}
		return ks
	}
	learn := func(s *tenant.Store) string {
		src, err := open(s).AddSource(ctx, knowledge.NewSource{Space: "memory", Name: "Facts", Facts: []knowledge.Fact{{Text: "The gate squeaks."}, {Text: "The hose leaks."}}})
		if err != nil {
			t.Fatal(err)
		}
		return src.ID
	}
	held := learn(shelf)
	var sent string
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		// Two things came first, so no id means one thing in both.
		learn(s)
		sent = learn(s)
		if _, err := s.DB().ExecContext(ctx, `INSERT INTO memory_brought(copy_id, source_id, space, sensitive, facts, created_at)
			VALUES('c1', ?, 'memory', 0, '["The gate squeaks.","The hose leaks."]', '2026-12-20T09:00:00.000Z')`, held); err != nil {
			t.Fatal(err)
		}
		if ks := open(s); held != "s1" || ks.RemoveSource(ctx, "s1") != nil {
			t.Fatalf("the shelf's source is %s", held)
		}
	})
	shelfTwins = map[string]string{knowledge.Key(knowledge.HitSource, held): sent}
	sv := g.serveScreens()
	sv.call(g.ordinary.ID, "POST", "memory/forget", `{"source_id":"`+held+`","fact":"The gate squeaks."}`, http.StatusOK, nil)

	g.with(g.ordinary.ID, func(s *tenant.Store) {
		ks, err := sv.runner.openStores(ctx, s, builtin.Name)
		if err != nil {
			t.Fatal(err)
		}
		defer ks.Close()
		if hits, err := ks.Search(ctx, knowledge.Query{Text: "gate"}); err != nil || len(hits) != 0 {
			t.Errorf("what was forgotten is still found: %+v, %v", hits, err)
		}
		if hits, err := ks.Search(ctx, knowledge.Query{Text: "hose"}); err != nil || len(hits) != 1 {
			t.Errorf("the fact beside it is found %d times: %v", len(hits), err)
		}
	})
}
