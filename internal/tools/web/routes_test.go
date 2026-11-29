package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The proof of a person's web search routes (P7-08): a person manages only
// the providers they added, sees the admin's by name only, and no reply
// holds a key or a key's name. Every provider is a stand-in on this
// machine; every name and key is invented.

const routeKey = "an invented key typed on the web search screen"

// routeCall calls one of a person's web search routes as the shell would,
// with the store of the person whose session it is.
func (w *world) routeCall(s *tenant.Store, method, path string, body any) *httptest.ResponseRecorder {
	w.t.Helper()
	var text string
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		text = string(raw)
	}
	o := RouteOptions{Install: w.in, Now: w.clock.now}
	for _, rt := range Routes(o) {
		pattern := strings.TrimSuffix(rt.Path, "/{name}")
		name, isOne := strings.CutPrefix(path, pattern+"/")
		switch {
		case rt.Method != method:
			continue
		case rt.Path == path:
		case strings.HasSuffix(rt.Path, "/{name}") && isOne && !strings.Contains(name, "/"):
		default:
			continue
		}
		r := httptest.NewRequest(method, path, strings.NewReader(text))
		r.Header.Set("Content-Type", "application/json")
		if strings.HasSuffix(rt.Path, "/{name}") {
			r.SetPathValue("name", name)
		}
		rec := httptest.NewRecorder()
		rt.Handle(rec, r, api.Call{Store: s, RequestID: "req-routes"})
		return rec
	}
	w.t.Fatalf("no route %s %s", method, path)
	return nil
}

func codeOf(rec *httptest.ResponseRecorder) string {
	var e api.ErrorBody
	json.Unmarshal(rec.Body.Bytes(), &e)
	return e.Code
}

func readReply(t *testing.T, rec *httptest.ResponseRecorder) SearchReply {
	t.Helper()
	var out SearchReply
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("the web search route answered %d: %s", rec.Code, rec.Body)
	}
	return out
}

func rowNames(rows []Row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out
}

func TestAPersonManagesOnlyTheProvidersTheyAdded(t *testing.T) {
	w := newWorld(t, testRotation)
	two := w.another("Test Person Two")
	w.installProvider("house", kindPlain, ok("tides"))
	w.forPerson("for-two", two.TenantID(), ok("tides"))
	var said []string
	call := func(s *tenant.Store, method, path string, body any) *httptest.ResponseRecorder {
		rec := w.routeCall(s, method, path, body)
		said = append(said, rec.Body.String())
		return rec
	}
	const all = api.Prefix + "web-search"

	// Person one adds two of their own, with keys.
	for _, name := range []string{"mine", "spare"} {
		rec := call(w.s, "POST", all+"/providers", AddBody{Name: name, Kind: KindTavily, Endpoint: "https://search.example", MonthlyQuota: 1000, FreeQuota: 1000, Resets: "1", Key: routeKey})
		var added ProviderReply
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &added) != nil {
			t.Fatalf("adding %s answered %d: %s", name, rec.Code, rec.Body)
		}
		if p := added.Provider; p.Name != name || !p.KeySet || !p.TakesKey || !p.Enabled || p.State != StateReady || p.KindTitle != "Tavily" || p.MonthlyQuota != 1000 {
			t.Errorf("the added provider is %+v", p)
		}
	}
	got := readReply(t, call(w.s, "GET", all, nil))
	if !slices.Equal(rowNames(got.Own), []string{"mine", "spare"}) {
		t.Errorf("person one's own providers are %v", rowNames(got.Own))
	}
	if len(got.Offered) != 1 || got.Offered[0].Name != "house" || got.Offered[0].Group != OfferGeneral {
		t.Errorf("person one is offered %+v", got.Offered)
	}
	if len(got.Kinds) == 0 || got.Kinds[0].Name != KindTavily {
		t.Errorf("the kinds are %+v", got.Kinds)
	}
	// Person two sees none of person one's, and the admin's for them.
	theirs := readReply(t, call(two, "GET", all, nil))
	if len(theirs.Own) != 0 || !slices.Equal(offerNames(theirs.Offered), []string{"person:for-two", "general:house"}) {
		t.Errorf("person two sees %+v and %+v", theirs.Own, theirs.Offered)
	}

	// The admin's, and another person's own, are not theirs to change.
	for _, name := range []string{"house", "for-two"} {
		if rec := call(w.s, "PUT", all+"/providers/"+name, map[string]any{"enabled": false}); rec.Code != http.StatusNotFound {
			t.Errorf("person one's change of the admin's %s answered %d", name, rec.Code)
		}
		if rec := call(w.s, "DELETE", all+"/providers/"+name, nil); rec.Code != http.StatusNotFound {
			t.Errorf("person one's removal of the admin's %s answered %d", name, rec.Code)
		}
	}
	if rec := call(two, "PUT", all+"/providers/mine", map[string]any{"key": "another invented key"}); rec.Code != http.StatusNotFound {
		t.Errorf("person two's change of person one's own answered %d", rec.Code)
	}
	if rec := call(two, "DELETE", all+"/providers/mine", nil); rec.Code != http.StatusNotFound {
		t.Errorf("person two's removal of person one's own answered %d", rec.Code)
	}
	if rec := call(w.s, "POST", all+"/providers", AddBody{Name: "house", Kind: KindTavily}); rec.Code != http.StatusConflict || codeOf(rec) != "exists" {
		t.Errorf("taking the admin's name answered %d %s", rec.Code, codeOf(rec))
	}
	if rec := call(w.s, "POST", all+"/providers", AddBody{Name: "mine", Kind: KindTavily}); rec.Code != http.StatusConflict {
		t.Errorf("a second mine answered %d", rec.Code)
	}
	for what, body := range map[string]AddBody{
		"a kind that is none":       {Name: "odd", Kind: "nope"},
		"a bad name":                {Name: "Not A Name", Kind: KindTavily},
		"a SearXNG given a key":     {Name: "local", Kind: KindSearXNG, Endpoint: "http://192.168.1.20:8080", Key: routeKey},
		"a SearXNG off the network": {Name: "far", Kind: KindSearXNG, Endpoint: "https://searx.example"},
		"more free than monthly":    {Name: "free", Kind: KindTavily, MonthlyQuota: 10, FreeQuota: 20},
	} {
		if rec := call(w.s, "POST", all+"/providers", body); rec.Code != http.StatusBadRequest || codeOf(rec) != "bad_provider" {
			t.Errorf("%s answered %d %s", what, rec.Code, codeOf(rec))
		}
	}

	// Change, key, order, remove.
	rec := call(w.s, "PUT", all+"/providers/mine", map[string]any{"enabled": false, "monthly_quota": 2000, "resets": "rolling"})
	var changed ProviderReply
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &changed) != nil || changed.Provider.Enabled || changed.Provider.MonthlyQuota != 2000 || changed.Provider.Resets != ResetsRolling || changed.Provider.FreeQuota != 1000 {
		t.Errorf("the change answered %d: %s", rec.Code, rec.Body)
	}
	if rec := call(w.s, "PUT", all+"/providers/mine", map[string]any{"free_quota": 5000}); rec.Code != http.StatusBadRequest {
		t.Errorf("more free than monthly in a change answered %d", rec.Code)
	}
	if rec := call(w.s, "PUT", all+"/providers/mine", map[string]any{"key": "   "}); rec.Code != http.StatusBadRequest {
		t.Errorf("an empty key answered %d", rec.Code)
	}
	if rec := call(w.s, "PUT", all+"/providers/mine", map[string]any{"key": "a second invented key"}); rec.Code != http.StatusOK {
		t.Errorf("a new key answered %d: %s", rec.Code, rec.Body)
	}
	if k, ok, _ := w.s.Secrets().Get(KeyFor("mine")); !ok || k != "a second invented key" {
		t.Error("the new key is not in person one's vault")
	}
	got = readReply(t, call(w.s, "PUT", all+"/providers", OrderBody{Order: []string{"spare", "mine"}}))
	if !slices.Equal(rowNames(got.Own), []string{"spare", "mine"}) {
		t.Errorf("after the order: %v", rowNames(got.Own))
	}
	if rec := call(w.s, "PUT", all+"/providers", OrderBody{Order: []string{"spare", "house"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("an order naming the admin's answered %d", rec.Code)
	}
	if rec := call(w.s, "DELETE", all+"/providers/spare", nil); rec.Code != http.StatusOK {
		t.Errorf("removing spare answered %d", rec.Code)
	}
	if _, ok, _ := w.s.Secrets().Get(KeyFor("spare")); ok {
		t.Error("the removed provider's key is still in the vault")
	}
	// The admin's providers are as they were.
	if v := w.view(w.inst.Providers, "house"); !v.Enabled || !v.KeySet {
		t.Errorf("the admin's house after the person's calls: %+v", v)
	}

	// No reply holds a key or a key's name.
	for _, s := range said {
		for _, secret := range []string{routeKey, "a second invented key", "invented-key-", "search.mine", "search.house", "search.for-two"} {
			if strings.Contains(s, secret) {
				t.Fatalf("a reply holds %q: %s", secret, s)
			}
		}
	}
}

func TestTheScreenSeesTheMovedTavilyKey(t *testing.T) {
	w := newWorld(t, testRotation)
	if err := w.s.Secrets().Set(KeyName, routeKey); err != nil {
		t.Fatal(err)
	}
	got := readReply(t, w.routeCall(w.s, "GET", api.Prefix+"web-search", nil))
	if len(got.Own) != 1 || got.Own[0].Name != "tavily" || !got.Own[0].KeySet {
		t.Fatalf("a person with provider.tavily sees %+v", got.Own)
	}
	if strings.Contains(w.routeCall(w.s, "GET", api.Prefix+"web-search", nil).Body.String(), KeyName) {
		t.Error("the reply names the key")
	}
}

func TestTheScreenShowsStateQuotaAndTheNextTest(t *testing.T) {
	w := newWorld(t, testRotation)
	w.provider("first", kindPlain, status(503), func(p *Provider) { p.MonthlyQuota = 100 })
	w.provider("second", kindPlain, ok("tides"), func(p *Provider) { p.MonthlyQuota = 100 })
	for i := 0; i < testRotation.FailAfter; i++ {
		w.answered("tides")
		w.clock.add(time.Second)
	}
	got := readReply(t, w.routeCall(w.s, "GET", api.Prefix+"web-search", nil))
	first, second := got.Own[0], got.Own[1]
	if first.State != StateFailing || first.TestDue.IsZero() || first.Why == "" {
		t.Errorf("the failing provider reads %+v", first)
	}
	if second.State != StateReady || second.Searches != testRotation.FailAfter || second.Left == nil || *second.Left != 100-testRotation.FailAfter || second.LeftFrom != "count" {
		t.Errorf("the provider that answered reads %+v", second)
	}
}

// The person's folder holds no key in the clear after the routes wrote one.
func TestTheRoutesLeaveNoKeyInTheFolder(t *testing.T) {
	w := newWorld(t, testRotation)
	if rec := w.routeCall(w.s, "POST", api.Prefix+"web-search/providers", AddBody{Name: "mine", Kind: KindTavily, Key: routeKey}); rec.Code != http.StatusCreated {
		t.Fatalf("adding answered %d: %s", rec.Code, rec.Body)
	}
	filepath.Walk(w.in.Dir(), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			if raw, _ := os.ReadFile(path); strings.Contains(string(raw), routeKey) {
				t.Errorf("%s holds the key", path)
			}
		}
		return nil
	})
}
