package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/adminapi"
	"github.com/jonathanmkosar/keystone/internal/adminview"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/web"
)

// The web search screens' routes on the real handler (P7-08): the admin
// adds a provider for the test tenant and one for everyone, the person adds
// their own; four searches go through the web tools; the person sees the
// admin's by name and state, the admin sees each provider and each
// person's use, and the admin's figures equal the searches each provider
// answered in the person's audit log. A provider kept for a person who is
// gone is listed so and removed only by the admin. No reply or file holds a
// key. Invented keys; every stand-in is on this machine.

const (
	searchKeyOwn     = "an invented key the person typed for their own search"
	searchKeyHarbour = "an invented key the admin wrote for the harbour search"
	searchKeyTown    = "an invented key the admin wrote for the town search"
	searchKeyKept    = "an invented key the admin wrote for a person who left"
)

// searchStandIn answers searches in Tavily's shape, or refuses the key
// while refusing is set.
func searchStandIn(t *testing.T, name string, refusing *atomic.Bool) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refusing != nil && refusing.Load() {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"detail":{"error":"Unauthorized: missing or invalid API key."}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"results":[{"title":"Tide tables from %s","url":"https://tides.example/%s","content":"High water at noon."}]}`, name, name)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// answeredCounts reads the person's audit log: how many web searches each
// provider answered.
func answeredCounts(t *testing.T, s *tenant.Store) map[string]int {
	t.Helper()
	entries, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindTool})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, e := range entries {
		if e.Action != web.SearchName || e.Outcome != audit.OutcomeOK {
			continue
		}
		var rec struct {
			Result seam.Block `json:"result"`
		}
		if err := json.Unmarshal([]byte(e.Received), &rec); err != nil {
			t.Fatal(err)
		}
		if a, ok := web.Answered(seam.Text(seam.Message{Blocks: rec.Result.Content})); ok {
			out[a.By]++
		}
	}
	return out
}

func TestTheWebSearchScreensRoutes(t *testing.T) {
	g := newAdminRig(t)
	var said []string
	call := func(method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		rec := g.call(method, path, body, cookie)
		said = append(said, rec.Body.String())
		return rec
	}
	const (
		admin = api.AdminPrefix + "web-search"
		mine  = api.Prefix + "web-search"
	)
	var refusing atomic.Bool
	ownSrv := searchStandIn(t, "own", &refusing)
	harbourSrv := searchStandIn(t, "harbour", nil)
	townSrv := searchStandIn(t, "town", nil)

	// The admin adds one for the test tenant and one for everyone.
	rec := call("POST", admin, adminapi.AddSearchBody{Name: "harbour", Kind: web.KindTavily, Endpoint: harbourSrv.URL, MonthlyQuota: 500, For: g.person, Key: searchKeyHarbour}, g.adminCookie)
	var added adminapi.SearchProviderReply
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &added) != nil {
		t.Fatalf("adding the admin's provider answered %d: %s", rec.Code, rec.Body)
	}
	if p := added.Provider; !p.KeySet || p.ForName == "" || p.Gone || p.State != "ready" || p.KindTitle != "Tavily" {
		t.Errorf("the added provider is %+v", p)
	}
	if rec := call("POST", admin, adminapi.AddSearchBody{Name: "town", Kind: web.KindTavily, Endpoint: townSrv.URL, Key: searchKeyTown}, g.adminCookie); rec.Code != http.StatusCreated {
		t.Fatalf("adding a general provider answered %d: %s", rec.Code, rec.Body)
	}
	if rec := call("POST", admin, adminapi.AddSearchBody{Name: "town", Kind: web.KindTavily}, g.adminCookie); rec.Code != http.StatusConflict {
		t.Errorf("a second town answered %d", rec.Code)
	}
	if rec := call("POST", admin, adminapi.AddSearchBody{Name: "odd", Kind: web.KindTavily, For: "0000000000000000"}, g.adminCookie); rec.Code != http.StatusBadRequest {
		t.Errorf("a provider for nobody on the install answered %d", rec.Code)
	}
	// A person's session is refused on the admin's routes.
	if rec := call("GET", admin, nil, g.personCookie); rec.Code != http.StatusForbidden {
		t.Errorf("a person's session on the admin's route answered %d", rec.Code)
	}
	// The person adds their own.
	if rec := call("POST", mine+"/providers", web.AddBody{Name: "mine", Kind: web.KindTavily, Endpoint: ownSrv.URL, Key: searchKeyOwn}, g.personCookie); rec.Code != http.StatusCreated {
		t.Fatalf("the person's own answered %d: %s", rec.Code, rec.Body)
	}
	// The admin's name is not the person's to take, nor theirs to change.
	if rec := call("POST", mine+"/providers", web.AddBody{Name: "town", Kind: web.KindTavily}, g.personCookie); rec.Code != http.StatusConflict {
		t.Errorf("the person taking town answered %d", rec.Code)
	}
	if rec := call("DELETE", mine+"/providers/harbour", nil, g.personCookie); rec.Code != http.StatusNotFound {
		t.Errorf("the person removing harbour answered %d", rec.Code)
	}

	// Four searches through the web tools: the person's own answers; then,
	// with its key refused, harbour after it; then harbour first; then, with
	// harbour switched off by the admin, town.
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	o := c.Web
	o.Install = g.in
	reg := tools.New()
	if err := web.Add(reg, o); err != nil {
		t.Fatal(err)
	}
	s, err := g.in.Store(g.person)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	search := func(n int) string {
		t.Helper()
		res := reg.Run(context.Background(), tools.Call{Store: s, RequestID: fmt.Sprintf("req-search-%d", n), Actor: "person", ID: "call_1", Name: web.SearchName, Input: json.RawMessage(`{"query":"tides at the harbour"}`)})
		text := seam.Text(seam.Message{Blocks: res.Block.Content})
		said = append(said, text)
		a, ok := web.Answered(text)
		if res.Status != tools.StatusOK || !ok {
			t.Fatalf("search %d gave %s: %s", n, res.Status, text)
		}
		return a.By
	}
	if by := search(1); by != "mine" {
		t.Errorf("search 1 was answered by %s", by)
	}
	refusing.Store(true)
	res := reg.Run(context.Background(), tools.Call{Store: s, RequestID: "req-search-2", Actor: "person", ID: "call_1", Name: web.SearchName, Input: json.RawMessage(`{"query":"tides at the harbour"}`)})
	text := seam.Text(seam.Message{Blocks: res.Block.Content})
	said = append(said, text)
	if !strings.HasSuffix(strings.TrimSpace(text), "Answered by harbour, after mine (key refused).") {
		t.Errorf("search 2's record line: %q", text)
	}
	if by := search(3); by != "harbour" {
		t.Errorf("search 3 was answered by %s", by)
	}
	off := false
	if rec := call("PUT", admin+"/harbour", adminview.SearchChange{Enabled: &off}, g.adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("switching harbour off answered %d: %s", rec.Code, rec.Body)
	}
	if by := search(4); by != "town" {
		t.Errorf("search 4 was answered by %s", by)
	}

	// The person: their own with its state, and the admin's they get, by name.
	var view web.SearchReply
	rec = call("GET", mine, nil, g.personCookie)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &view) != nil {
		t.Fatalf("the person's view answered %d: %s", rec.Code, rec.Body)
	}
	if len(view.Own) != 1 || view.Own[0].State != web.StateRefused || view.Own[0].Searches != 1 {
		t.Errorf("the person's own: %+v", view.Own)
	}
	if len(view.Offered) != 1 || view.Offered[0].Name != "town" || view.Offered[0].Searches != 1 {
		t.Errorf("the admin's the person gets (harbour is off): %+v", view.Offered)
	}
	if strings.Contains(rec.Body.String(), townSrv.URL) || strings.Contains(rec.Body.String(), "search.town") {
		t.Errorf("the person is shown the admin's address or key name: %s", rec.Body)
	}

	// The admin's figures equal the audit log's.
	logged := answeredCounts(t, s)
	if logged["mine"] != 1 || logged["harbour"] != 2 || logged["town"] != 1 {
		t.Fatalf("the person's log counts %v", logged)
	}
	var list adminview.SearchList
	rec = call("GET", admin, nil, g.adminCookie)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Providers) != 2 || len(list.Kinds) == 0 {
		t.Fatalf("the admin's list answered %d: %s", rec.Code, rec.Body)
	}
	for _, p := range list.Providers {
		person := 0
		for _, u := range p.Use {
			if u.Person == g.person {
				person = u.Searches
			}
		}
		if person != logged[p.Name] || p.Searches != logged[p.Name] {
			t.Errorf("the admin sees %s searched %d times by the person (%d in all); their log says %d", p.Name, person, p.Searches, logged[p.Name])
		}
	}
	var use adminapi.SearchUseReply
	rec = call("GET", admin+"/use", nil, g.adminCookie)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &use) != nil {
		t.Fatalf("the use answered %d: %s", rec.Code, rec.Body)
	}
	found := false
	for _, u := range use.People {
		if u.Person != g.person {
			continue
		}
		found = true
		if u.OwnProviders != 1 || u.Own.Searches != logged["mine"] || u.Problem != "" {
			t.Errorf("the person's own, as counts: %+v", u)
		}
		for _, a := range u.Admin {
			if a.Searches != logged[a.Provider] {
				t.Errorf("the use says %s %d, the log %d", a.Provider, a.Searches, logged[a.Provider])
			}
		}
		if len(u.Admin) != 2 {
			t.Errorf("the person's use of the admin's: %+v", u.Admin)
		}
	}
	if !found {
		t.Errorf("the use has no row for the person: %s", rec.Body)
	}
	if strings.Contains(rec.Body.String(), `"mine"`) {
		t.Errorf("the admin is shown the person's own provider by name: %s", rec.Body)
	}
	// The admin's changes for the person are in their own log.
	rec = call("GET", api.Prefix+"audit/admin", nil, g.personCookie)
	for _, want := range []string{"search provider harbour", "added", "changed: enabled false", "search_counts"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("the person's admin entries do not say %q: %s", want, rec.Body)
		}
	}
	if strings.Contains(rec.Body.String(), "search provider town") {
		t.Errorf("a general provider's change is in the person's log: %s", rec.Body)
	}

	// Order: the admin's named take their places, the rest stay.
	rec = call("PUT", admin, adminapi.SearchOrderBody{Order: []string{"town", "harbour"}}, g.adminCookie)
	list = adminview.SearchList{}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || list.Providers[0].Name != "town" {
		t.Errorf("the order answered %d: %s", rec.Code, rec.Body)
	}

	// A provider kept for a person who is gone: listed so, refused a change,
	// removed with its key only by the admin.
	gone, err := g.in.Create("Test Person Leaving")
	if err != nil {
		t.Fatal(err)
	}
	if rec := call("POST", admin, adminapi.AddSearchBody{Name: "kept", Kind: web.KindTavily, Endpoint: "https://search.example", For: gone.ID, Key: searchKeyKept}, g.adminCookie); rec.Code != http.StatusCreated {
		t.Fatalf("adding kept answered %d: %s", rec.Code, rec.Body)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(g.in.AdminFolder(), "search.db")))
	if err != nil {
		t.Fatal(err)
	}
	// As if the person were no longer on the install.
	if _, err := db.Exec("UPDATE search_providers SET for_whom = ? WHERE name = 'kept'", "fedcba9876543210"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	rec = call("GET", admin, nil, g.adminCookie)
	list = adminview.SearchList{}
	json.Unmarshal(rec.Body.Bytes(), &list)
	var kept *adminview.AdminSearchProvider
	for i := range list.Providers {
		if list.Providers[i].Name == "kept" {
			kept = &list.Providers[i]
		}
	}
	if kept == nil || !kept.Gone || kept.ForName != "" || !kept.KeySet {
		t.Fatalf("the provider of a person who is gone: %+v", kept)
	}
	if rec := call("PUT", admin+"/kept", adminview.SearchChange{Enabled: &off}, g.adminCookie); rec.Code != http.StatusBadRequest {
		t.Errorf("changing a gone person's provider answered %d", rec.Code)
	}
	if _, ok, _ := g.in.InstallVault().Get(web.KeyFor("kept")); !ok {
		t.Error("the gone person's key went by itself")
	}
	if rec := call("DELETE", admin+"/kept", nil, g.adminCookie); rec.Code != http.StatusOK {
		t.Errorf("removing kept answered %d: %s", rec.Code, rec.Body)
	}
	if _, ok, _ := g.in.InstallVault().Get(web.KeyFor("kept")); ok {
		t.Error("the removed provider's key is still in the install vault")
	}

	// No reply, result or file holds a key.
	keys := []string{searchKeyOwn, searchKeyHarbour, searchKeyTown, searchKeyKept}
	for _, s := range said {
		for _, k := range keys {
			if strings.Contains(s, k) {
				t.Fatalf("a reply holds a key: %s", s)
			}
		}
	}
	filepath.Walk(g.in.Dir(), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			raw, _ := os.ReadFile(path)
			for _, k := range keys {
				if strings.Contains(string(raw), k) {
					t.Errorf("%s holds a key", path)
				}
			}
		}
		return nil
	})
}
