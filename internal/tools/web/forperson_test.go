package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/settings"
)

// The proof of the admin's providers for one person (P7-09): the three
// groups in order, a provider for one person never offered to another, a
// general provider switched off for a person never tried for them, the
// admin's state shared across people in data/admin/, and no key of the
// admin's in anything a person is shown. Every provider is a stand-in on
// this machine; every name and key is invented.

// another adds a second person to the world and returns their store.
func (w *world) another(name string) *tenant.Store {
	w.t.Helper()
	made, err := w.in.Create(name)
	if err != nil {
		w.t.Fatal(err)
	}
	s, err := w.in.Store(made.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { s.Close() })
	return s
}

// searchAs runs web_search as a turn of the person whose store s is would.
func (w *world) searchAs(s *tenant.Store, query string) (string, tools.Result) {
	w.t.Helper()
	res := w.reg.Run(context.Background(), tools.Call{Store: s, RequestID: "req-" + query, Actor: "person", ID: "call_1", Name: SearchName, Input: json.RawMessage(fmt.Sprintf(`{"query":%q}`, query))})
	return seam.Text(seam.Message{Blocks: res.Block.Content}), res
}

// answeredAs is answered for the person whose store s is.
func (w *world) answeredAs(s *tenant.Store, query string) string {
	w.t.Helper()
	text, res := w.searchAs(s, query)
	if res.Status != tools.StatusOK {
		return ""
	}
	a, ok := Answered(text)
	if !ok {
		w.t.Fatalf("a search's result has no line that says who answered: %q", text)
	}
	return a.By
}

// forPerson adds one of the admin's providers for one person only.
func (w *world) forPerson(name, personID string, h http.HandlerFunc) *standProvider {
	return w.installProvider(name, kindPlain, h, func(p *Provider) { p.For = personID })
}

// kindPlain is the test kind with no free check, so a provider's
// soft test is a real search.
const kindPlain = "plain"

// setOff sets web.general_off for the person whose store s is, as the admin.
func setOff(t *testing.T, s *tenant.Store, value string) {
	t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Admin, KeyGeneralOff, value); err != nil {
		t.Fatal(err)
	}
}

func offered(t *testing.T, s *tenant.Store, in *Install) []Offer {
	t.Helper()
	list, err := Offered(context.Background(), s, in)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func offerNames(list []Offer) []string {
	var out []string
	for _, o := range list {
		out = append(out, o.Group+":"+o.Name)
	}
	return out
}

func TestTheThreeGroupsAreTriedInOrder(t *testing.T) {
	for _, strategy := range []string{StrategyFreeFirst, StrategyOrder, StrategyWeighted} {
		t.Run(strategy, func(t *testing.T) {
			w := newWorld(t, withRotation(func(r *Rotation) { r.Strategy = strategy }))
			// The admin's general provider comes first in the admin's own
			// order, before the one for this person: the groups still keep
			// theirs.
			gen := w.installProvider("gen", kindPlain, status(503))
			mine := w.forPerson("mine", w.s.TenantID(), status(503))
			own := w.provider("own", kindPlain, status(503))
			if text, res := w.search("harbour"); res.Status == tools.StatusOK {
				t.Fatalf("every provider failed, and the search answered: %q", text)
			}
			if got := w.hitsSoFar(); !slices.Equal(got, []string{"own", "mine", "gen"}) {
				t.Fatalf("the providers were tried in the order %v, want own, mine, gen", got)
			}
			for _, sp := range []*standProvider{gen, mine, own} {
				sp.set(ok(sp.name))
			}
			if by := w.answered("harbour"); by != "own" {
				t.Errorf("with every provider ready %s answered, want the person's own", by)
			}
			own.set(status(432))
			if by := w.answered("harbour"); by != "mine" {
				t.Errorf("with the person's own out of quota %s answered, want the admin's for them", by)
			}
			mine.set(status(432))
			if by := w.answered("harbour"); by != "gen" {
				t.Errorf("with the admin's for them out too %s answered, want the general one", by)
			}
		})
	}
}

func TestAProviderForOnePersonIsNeverOfferedToAnother(t *testing.T) {
	w := newWorld(t, testRotation)
	two := w.another("Test Person Two")
	forOne := w.forPerson("for-one", w.s.TenantID(), ok("for-one"))

	// Alone, it is not set up for person two, and nothing is sent.
	text, res := w.searchAs(two, "harbour")
	if res.Status == tools.StatusOK || !strings.Contains(text, NotSetUp) {
		t.Errorf("person two's search with only person one's provider gave %s %q, want not set up", res.Status, text)
	}
	if strings.Contains(text, "for-one") || forOne.calls.Load() != 0 {
		t.Errorf("person two's search named or reached person one's provider: %q, %d searches", text, forOne.calls.Load())
	}
	if by := w.answered("harbour"); by != "for-one" {
		t.Errorf("person one's search was answered by %q, want their provider", by)
	}

	// With a general provider failing, person two's search names only it.
	gen := w.installProvider("gen", kindPlain, status(503))
	text, _ = w.searchAs(two, "harbour")
	if strings.Contains(text, "for-one") {
		t.Errorf("person two's failed search names person one's provider: %q", text)
	}
	if n := forOne.calls.Load(); n != 1 {
		t.Errorf("person one's provider had %d searches, want person one's one", n)
	}

	// Out of quota with its soft test due, it is tested only by person
	// one's search.
	forOne.set(status(432))
	gen.set(ok("gen"))
	if by := w.answered("harbour"); by != "gen" {
		t.Fatalf("with person one's provider out, %q answered, want gen", by)
	}
	if v := w.view(w.inst.Providers, "for-one"); v.State != StateOut {
		t.Fatalf("person one's provider is %s, want out", v.State)
	}
	w.clock.add(31 * time.Minute)
	before := forOne.calls.Load()
	if by := w.answeredAs(two, "harbour"); by != "gen" {
		t.Errorf("person two's search was answered by %q, want gen", by)
	}
	if forOne.calls.Load() != before {
		t.Error("person two's search was person one's provider's soft test")
	}
	forOne.set(ok("for-one"))
	if by := w.answered("harbour"); by != "for-one" {
		t.Errorf("person one's search after the test was due was answered by %q, want their provider, let through first", by)
	}

	// What each is shown.
	if got := offerNames(offered(t, two, w.inst)); !slices.Equal(got, []string{"general:gen"}) {
		t.Errorf("person two is offered %v, want only the general provider", got)
	}
	if got := offerNames(offered(t, w.s, w.inst)); !slices.Equal(got, []string{"person:for-one", "general:gen"}) {
		t.Errorf("person one is offered %v, want their own provider of the admin's, then the general one", got)
	}
	// One name space still: person two cannot name a provider of their own
	// as the admin's for person one.
	if err := Own(two, w.inst).Add(context.Background(), Provider{Name: "for-one", Kind: kindPlain, Endpoint: "http://127.0.0.1:9", Enabled: true}, "k"); err == nil {
		t.Error("person two's own provider took the name of the admin's provider for person one")
	}
}

func TestAGeneralProviderSwitchedOffIsNeverTriedForThatPerson(t *testing.T) {
	w := newWorld(t, testRotation)
	two := w.another("Test Person Two")
	g1 := w.installProvider("g1", kindPlain, ok("g1"))
	w.installProvider("g2", kindPlain, status(503))
	setOff(t, w.s, "g1")

	for range 4 {
		text, res := w.search("harbour")
		if res.Status == tools.StatusOK || strings.Contains(text, "g1") {
			t.Fatalf("person one's search with g1 switched off gave %s %q, want g2's failure alone", res.Status, text)
		}
	}
	if g1.calls.Load() != 0 {
		t.Fatalf("g1, switched off for person one, had %d of their searches", g1.calls.Load())
	}
	if by := w.answeredAs(two, "harbour"); by != "g1" {
		t.Errorf("person two's search was answered by %q, want g1, which is on for them", by)
	}
	if got := offerNames(offered(t, w.s, w.inst)); !slices.Equal(got, []string{"general:g2"}) {
		t.Errorf("person one is offered %v, want g2 only", got)
	}

	ctx := context.Background()
	reg, _ := settings.Registry()
	if err := tenantsettings.Set(ctx, w.s, reg, tenantsettings.Person, KeyGeneralOff, ""); !errors.Is(err, tenantsettings.ErrNotAllowed) {
		t.Errorf("a person switched the admin's providers back on for themselves: %v", err)
	}
	if err := w.inst.SetGeneralOff(ctx, w.s, []string{"nothing-here"}); err == nil {
		t.Error("SetGeneralOff took a name that is no general provider")
	}

	// A name that is the admin's provider for this person changes nothing:
	// only general providers are switched off.
	w.forPerson("mine", w.s.TenantID(), ok("mine"))
	setOff(t, w.s, " mine , g1 ,")
	if by := w.answered("harbour"); by != "mine" {
		t.Errorf("person one's search was answered by %q, want their provider of the admin's, which web.general_off does not touch", by)
	}
	if err := w.inst.SetGeneralOff(ctx, w.s, []string{"mine"}); err == nil {
		t.Error("SetGeneralOff took the name of a provider for one person")
	}

	// Switched back on.
	if err := w.inst.SetGeneralOff(ctx, w.s, nil); err != nil {
		t.Fatal(err)
	}
	if off, _ := GeneralOff(ctx, w.s); len(off) != 0 {
		t.Errorf("after switching every general provider back on, %v are off", off)
	}
	if err := w.inst.Update(ctx, Provider{Name: "mine", Kind: kindPlain, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if by := w.answered("harbour"); by != "g1" {
		t.Errorf("with g1 back on, %q answered, want g1", by)
	}
}

func TestTheAdminsProvidersShareTheirStateAcrossPeople(t *testing.T) {
	w := newWorld(t, testRotation)
	two := w.another("Test Person Two")
	gen := w.installProvider("gen", kindPlain, status(432))
	w.installProvider("next", kindPlain, ok("next"), func(p *Provider) { p.CostPerSearch = 0.01 })
	if by := w.answered("harbour"); by != "next" {
		t.Fatalf("person one's search was answered by %q, want next", by)
	}
	if by := w.answeredAs(two, "harbour"); by != "next" {
		t.Fatalf("person two's search was answered by %q, want next", by)
	}
	if n := gen.calls.Load(); n != 1 {
		t.Errorf("gen, spent at person one's search, had %d searches, want 1: person two's went straight past it", n)
	}
	w.answeredAs(two, "harbour")
	counts, err := w.inst.PersonCounts(context.Background(), w.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	if counts["next"][w.s.TenantID()].Searches != 1 || counts["next"][two.TenantID()].Searches != 2 || counts["next"][two.TenantID()].CostMicros != 20000 {
		t.Errorf("the counts by person are %+v, want next: one for person one and two for person two, at a cent each", counts)
	}
	if len(counts["gen"]) != 0 {
		t.Errorf("gen, which answered nobody, has counts %+v", counts["gen"])
	}
	if v := w.view(w.inst.Providers, "next"); v.Searches != 3 {
		t.Errorf("next has %d searches this month, want 3 across both", v.Searches)
	}
	for _, o := range offered(t, two, w.inst) {
		if o.Name == "next" && o.Searches != 2 {
			t.Errorf("person two is shown %d searches of next, want their own 2", o.Searches)
		}
		if o.Name == "gen" && o.State != StateOut {
			t.Errorf("person two is shown gen as %s, want out, as person one's search left it", o.State)
		}
	}
	if other, err := w.inst.PersonCounts(context.Background(), w.clock.now().AddDate(0, 1, 0)); err != nil || len(other) != 0 {
		t.Errorf("next month's counts are %+v, %v, want none", other, err)
	}
}

func TestForIsChecked(t *testing.T) {
	w := newWorld(t, testRotation)
	two := w.another("Test Person Two")
	ctx := context.Background()
	if err := w.own.Add(ctx, Provider{Name: "own-for", Kind: kindPlain, Endpoint: "http://127.0.0.1:9", Enabled: true, For: w.s.TenantID()}, "k"); !errors.Is(err, errOwnFor) {
		t.Errorf("a person's own provider with a for gave %v, want it refused", err)
	}
	if err := w.inst.Add(ctx, Provider{Name: "nobody", Kind: kindPlain, Endpoint: "http://127.0.0.1:9", Enabled: true, For: "no-such-person"}, "k"); err == nil {
		t.Error("an install provider for a person who is not there was kept")
	}
	sp := w.installProvider("plain-one", kindPlain, ok("plain-one"))
	if v := w.view(w.inst.Providers, "plain-one"); v.For != ForEveryone {
		t.Errorf("an install provider added with no for is for %q, want everyone", v.For)
	}
	w.forPerson("moved", w.s.TenantID(), ok("moved"))
	// An update that does not say who it is for keeps it.
	if err := w.inst.Update(ctx, Provider{Name: "moved", Endpoint: sp.URL, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if v := w.view(w.inst.Providers, "moved"); v.For != w.s.TenantID() {
		t.Errorf("an update with no for made the provider for %q, want still person one", v.For)
	}
	if got, err := w.inst.For(ctx, w.s.TenantID()); err != nil || len(got) != 1 || got[0].Name != "moved" {
		t.Errorf("the admin's providers for person one are %+v, %v, want moved", got, err)
	}
	if got := offerNames(offered(t, two, w.inst)); !slices.Equal(got, []string{"general:plain-one"}) {
		t.Errorf("person two is offered %v before the move", got)
	}
	if err := w.inst.Update(ctx, Provider{Name: "moved", Endpoint: sp.URL, Enabled: true, For: two.TenantID()}); err != nil {
		t.Fatal(err)
	}
	if got := offerNames(offered(t, two, w.inst)); !slices.Equal(got, []string{"person:moved", "general:plain-one"}) {
		t.Errorf("person two is offered %v after the move, want moved for them, then plain-one", got)
	}
	if got := offerNames(offered(t, w.s, w.inst)); !slices.Equal(got, []string{"general:plain-one"}) {
		t.Errorf("person one is offered %v after the move, want plain-one only", got)
	}
	if err := w.inst.Update(ctx, Provider{Name: "moved", Endpoint: sp.URL, Enabled: true, For: "no-such-person"}); err == nil {
		t.Error("an update for a person who is not there was kept")
	}
}

func TestASearchDatabaseFromBeforeReadsEveryProviderAsForEveryone(t *testing.T) {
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
	defer s.Close()
	// data/admin/search.db as P7-07 left it: its tables and trusted, with
	// one provider.
	path := filepath.Join(in.AdminFolder(), installFile)
	if err := os.MkdirAll(in.AdminFolder(), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{installSchema, "ALTER TABLE search_providers ADD COLUMN trusted INTEGER NOT NULL DEFAULT 0",
		"INSERT INTO search_providers(name, position, kind, endpoint, key_name, added_at) VALUES('house', 0, 'tavily', 'http://127.0.0.1:9', 'search.house', '2026-11-28T00:00:00.000Z')"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	inst, err := OpenInstall(in)
	if err != nil {
		t.Fatal(err)
	}
	list, err := inst.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "house" || list[0].For != ForEveryone {
		t.Fatalf("the install's providers read %+v, want house, for everyone", list)
	}
	if got := offerNames(offered(t, s, inst)); !slices.Equal(got, []string{"general:house"}) {
		t.Errorf("the person is offered %v, want house", got)
	}
}

func TestAPersonIsNeverShownTheKeyOfTheAdminsProviders(t *testing.T) {
	w := newWorld(t, testRotation)
	refused := w.forPerson("refused-one", w.s.TenantID(), status(401))
	w.installProvider("gen", kindPlain, status(401))
	text, _ := w.search("harbour")
	for _, key := range []string{"invented-key-refused-one", "invented-key-gen"} {
		if strings.Contains(text, key) {
			t.Errorf("the result holds the key %s: %q", key, text)
		}
	}
	if !strings.Contains(text, "the admin stored") {
		t.Errorf("a refused key of the admin's is not said to be the admin's: %q", text)
	}
	raw, err := json.Marshal(offered(t, w.s, w.inst))
	if err != nil {
		t.Fatal(err)
	}
	for _, never := range []string{"invented-key", "search.", refused.URL, "127.0.0.1", "key", "endpoint", "kind", "cost"} {
		if strings.Contains(string(raw), never) {
			t.Errorf("what the person is shown holds %q: %s", never, raw)
		}
	}
	if !strings.Contains(string(raw), `"state":"refused"`) {
		t.Errorf("what the person is shown does not say the key was refused: %s", raw)
	}
}
