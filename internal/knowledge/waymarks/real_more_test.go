package waymarks

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/knowledgetest"
)

// What this package's own tests hold of the fake, held of a real Waymarks
// too (P12-01). Each test here has a twin in waymarks_test.go that runs
// against the fake on every run; where the two disagree, the fake misread
// Waymarks, and the adapter and the fake are put right together. Like the
// contract in real_test.go they run only with KEYSTONE_WAYMARKS_BIN set.

// realStore starts an instance and opens the adapter on it with all three
// tokens.
func realStore(t *testing.T) (knowledge.Store, *real) {
	t.Helper()
	r := startReal(t, realBinary(t))
	ts := newTenant(t)
	setSetting(t, ts, SettingAddress, r.address)
	for name, secret := range realSecretOf {
		if err := ts.Secrets().Set(secret, r.tokens[name]); err != nil {
			t.Fatal(err)
		}
	}
	return openStore(t, ts), r
}

// auditRow is one line of Waymarks' own audit log.
type auditRow struct {
	Actor   string `json:"actor"`
	Action  string `json:"action"`
	Outcome string `json:"outcome"`
	Space   string `json:"space"`
	Target  string `json:"target"`
}

func (r *real) audit() []auditRow {
	r.t.Helper()
	var rows []auditRow
	r.call("GET", "/v1/audit?limit=1000", r.owner, nil, &rows)
	return rows
}

// Each call goes out under the token of its role: Waymarks' own audit log
// names the principal behind every call it took.
func TestEachCallUsesTheTokenOfItsRoleOnARealWaymarks(t *testing.T) {
	s, r := realStore(t)
	r.seed(knowledgetest.Content{
		Sensitive: []string{"health"},
		Sources:   []knowledgetest.SeedSource{{Space: "home", Name: "tide-table.txt", Text: "High water is at noon."}},
		Pages: []knowledgetest.SeedPage{
			{Space: "home", Path: "boat", Title: "Boat", Body: "The boat is launched at high water.", Cites: []string{"tide-table.txt"}},
			{Space: "health", Path: "knee", Title: "Knee", Body: "The knee is rested after rowing."},
		},
	})
	before := len(r.audit())
	for call, err := range everyCall(bg, s) {
		if err != nil {
			t.Errorf("%s: %v", call, err)
		}
	}
	rows := r.audit()
	rows = rows[:len(rows)-before] // newest first
	// Every call is one line, api.<the call>. What a call stored is a line
	// of its own under the same principal: source.add, vector.put.
	want := map[string]string{
		"api.catalog.get":    realReader,
		"api.spaces.list":    realReader + " " + realEmbedder,
		"api.search":         realReader,
		"api.search.hybrid":  realReader,
		"api.pages.get":      realReader,
		"api.sources.text":   realReader,
		"api.sources.add":    realIntake,
		"source.add":         realIntake,
		"api.vectors.needed": realEmbedder,
		"api.vectors.put":    realEmbedder,
		"vector.put":         realEmbedder,
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if row.Actor == "keeper" {
			continue // this test's own reads of the audit log
		}
		seen[row.Action] = true
		actors, ok := want[row.Action]
		if !ok {
			t.Errorf("a call the adapter is not known to make: %s as %s", row.Action, row.Actor)
			continue
		}
		if !slices.Contains(strings.Fields(actors), row.Actor) {
			t.Errorf("%s went out as %s, want %s", row.Action, row.Actor, actors)
		}
		if row.Outcome != "ok" {
			t.Errorf("%s as %s was %s", row.Action, row.Actor, row.Outcome)
		}
	}
	for action := range want {
		if !seen[action] {
			t.Errorf("Waymarks' audit log has no %s", action)
		}
	}
}

// A sensitive space the reader's grant does not name is not in the store.
func TestASensitiveSpaceTheGrantDoesNotNameOnARealWaymarks(t *testing.T) {
	s, r := realStore(t)
	r.seed(knowledgetest.Content{
		Sources: []knowledgetest.SeedSource{{Space: "ledger", Name: "receipt.txt", Text: "The kiln was paid for in March."}},
		Pages:   []knowledgetest.SeedPage{{Space: "ledger", Path: "kiln", Title: "Kiln", Body: "The kiln fires on Fridays.", Cites: []string{"receipt.txt"}}},
	})
	entries, err := s.Catalog(bg)
	if err != nil {
		t.Fatalf("Catalog: %v", err)
	}
	fresh := len(entries) - 1 // what a fresh instance holds by itself
	kiln, ok := knowledge.Entry{}, false
	for _, e := range entries {
		if e.Space == "ledger" {
			kiln, ok = e, true
		}
	}
	if !ok || kiln.Label != knowledge.LabelNormal {
		t.Fatalf("the kiln page before its space was marked: %+v in %+v", kiln, entries)
	}
	page, err := s.ReadPage(bg, kiln.ID)
	if err != nil || len(page.Sources) != 1 {
		t.Fatalf("ReadPage: %+v, error %v", page, err)
	}

	// The owner marks the space and names it in no agent's grant.
	r.call("PUT", "/v1/spaces/ledger", r.owner, map[string]string{"label": "sensitive", "title": "ledger"}, nil)

	if entries, err := s.Catalog(bg); err != nil || len(entries) != fresh {
		t.Errorf("the catalog lists %d pages, error %v, want the %d a fresh instance holds", len(entries), err, fresh)
	}
	if _, err := s.ReadPage(bg, kiln.ID); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("ReadPage of a page the grant does not reach: error %v, want ErrNotFound", err)
	}
	if _, err := s.ReadSource(bg, page.Sources[0]); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("ReadSource of a source the grant does not reach: error %v, want ErrNotFound", err)
	}
	for _, q := range []knowledge.Query{{Text: "kiln"}, {Text: "kiln", Space: "ledger"}} {
		if hits, err := s.Search(bg, q); err != nil || len(hits) != 0 {
			t.Errorf("Search(%+v): %d hits, error %v, want none and no error", q, len(hits), err)
		}
	}
	if err := s.PutVector(bg, knowledge.PageVector{PageID: kiln.ID, Revision: page.Revision, Model: knowledgetest.VectorModel, Vector: []float32{1, 0, 0, 0}}); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("PutVector for a page the grant does not reach: error %v, want ErrNotFound", err)
	}
	if _, err := s.AddSource(bg, knowledge.NewSource{Space: "ledger", Name: "chat-facts", Facts: []knowledge.Fact{{Text: "The kiln needs a new shelf."}}}); !errors.Is(err, knowledge.ErrUnavailable) {
		t.Errorf("AddSource in a space the grant does not reach: error %v, want ErrUnavailable", err)
	}
}

// What Waymarks refuses, and what each refusal becomes here.
func TestWhatIsRefusedOnARealWaymarks(t *testing.T) {
	s, r := realStore(t)
	r.seed(knowledgetest.Content{Pages: []knowledgetest.SeedPage{{Space: "home", Path: "well", Title: "Well", Body: "The well is tested each spring."}}})
	entries, err := s.Catalog(bg)
	if err != nil {
		t.Fatal(err)
	}
	well := ""
	for _, e := range entries {
		if e.Path == "well" {
			well = e.ID
		}
	}
	page, err := s.ReadPage(bg, well)
	if err != nil {
		t.Fatalf("ReadPage: %v", err)
	}

	if _, err := s.Search(bg, knowledge.Query{Vector: []float32{1, 0, 0, 0}, Model: "another-embed"}); !errors.Is(err, knowledge.ErrInvalid) {
		t.Errorf("Search with a vector of a model the instance does not take: error %v, want ErrInvalid", err)
	}
	for name, v := range map[string]knowledge.PageVector{
		"another model": {PageID: well, Revision: page.Revision, Model: "another-embed", Vector: []float32{1, 0, 0, 0}},
		"another size":  {PageID: well, Revision: page.Revision, Model: knowledgetest.VectorModel, Vector: []float32{1, 0}},
		"all zeros":     {PageID: well, Revision: page.Revision, Model: knowledgetest.VectorModel, Vector: []float32{0, 0, 0, 0}},
	} {
		if err := s.PutVector(bg, v); !errors.Is(err, knowledge.ErrInvalid) {
			t.Errorf("PutVector with %s: error %v, want ErrInvalid", name, err)
		}
	}
	if err := s.PutVector(bg, knowledge.PageVector{PageID: well, Revision: "7", Model: knowledgetest.VectorModel, Vector: []float32{1, 0, 0, 0}}); !errors.Is(err, knowledge.ErrStale) {
		t.Errorf("PutVector for a revision the page is not at: error %v, want ErrStale", err)
	}
	if err := s.PutVector(bg, knowledge.PageVector{PageID: "99999", Revision: "1", Model: knowledgetest.VectorModel, Vector: []float32{1, 0, 0, 0}}); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("PutVector for a page that is not there: error %v, want ErrNotFound", err)
	}
	for _, id := range []string{"99999"} {
		if _, err := s.ReadPage(bg, id); !errors.Is(err, knowledge.ErrNotFound) {
			t.Errorf("ReadPage(%q): error %v, want ErrNotFound", id, err)
		}
		if _, err := s.ReadSource(bg, id); !errors.Is(err, knowledge.ErrNotFound) {
			t.Errorf("ReadSource(%q): error %v, want ErrNotFound", id, err)
		}
	}

	// An instance that takes no vectors says so, as a call it will not take.
	r.call("DELETE", "/v1/settings/search.embedding_model", r.owner, nil, nil)
	r.call("DELETE", "/v1/settings/search.vector_size", r.owner, nil, nil)
	if _, err := s.VectorsNeeded(bg, "", 0); !errors.Is(err, knowledge.ErrInvalid) {
		t.Errorf("VectorsNeeded on an instance that takes no vectors: error %v, want ErrInvalid", err)
	}

	// A token Waymarks no longer knows stops the store, and says so as
	// unavailable: a chat carries on without it.
	r.call("DELETE", "/v1/principals/"+realReader+"/tokens", r.owner, nil, nil)
	if _, err := s.Catalog(bg); !errors.Is(err, knowledge.ErrUnavailable) {
		t.Errorf("Catalog under a revoked token: error %v, want ErrUnavailable", err)
	} else if strings.Contains(err.Error(), r.tokens[realReader]) {
		t.Error("the error of a revoked token holds the token")
	}
	// A suspended agent is refused with 403, which for a call that names
	// no page is the store being unavailable too.
	r.call("POST", "/v1/principals/"+realIntake+"/suspend", r.owner, map[string]string{"reason": "the contract suite"}, nil)
	if _, err := s.AddSource(bg, knowledge.NewSource{Space: "home", Name: "chat-facts", Facts: []knowledge.Fact{{Text: "The well has a new lid."}}}); !errors.Is(err, knowledge.ErrUnavailable) {
		t.Errorf("AddSource by a suspended agent: error %v, want ErrUnavailable", err)
	}
}

// A search finds what holds any of its words, on Waymarks' own scores. The
// scores are logged: `go test -v` shows what a real instance gives, which
// is what knowledge.recall_min_score_waymarks is set by.
func TestASearchFindsWhatHoldsAnyOfItsWordsOnARealWaymarks(t *testing.T) {
	s, r := realStore(t)
	r.seed(knowledgetest.Content{Pages: []knowledgetest.SeedPage{
		{Space: "home", Path: "aquarium", Title: "Aquarium visit", Body: "The aquarium opens at nine and tickets are cheaper online."},
		{Space: "home", Path: "dentist", Title: "Dentist", Body: "The dentist moved the appointment to Tuesday."},
		{Space: "home", Path: "parking", Title: "Parking", Body: "Parking near the aquarium fills by ten."},
	}})
	paths := func(hits []knowledge.Hit) string {
		var out []string
		for _, h := range hits {
			out = append(out, h.Path)
		}
		return strings.Join(out, " ")
	}
	scores := func(hits []knowledge.Hit) string {
		var out []string
		for _, h := range hits {
			out = append(out, fmt.Sprintf("%s %.3g", h.Path, h.Score))
		}
		return strings.Join(out, ", ")
	}

	const message = "aquarium tickets waitlist"
	hits, err := s.Search(bg, knowledge.Query{Text: message})
	if err != nil || paths(hits) != "aquarium parking" {
		t.Errorf("a search for %q finds %q, error %v; it must find the page with two of the words, then the page with one", message, paths(hits), err)
	}
	t.Logf("scores for %q: %s", message, scores(hits))
	if len(hits) == 2 && hits[0].Score <= hits[1].Score {
		t.Errorf("the page with two of the words scores %v and the page with one %v", hits[0].Score, hits[1].Score)
	}
	for _, h := range hits {
		if h.Score <= 0 {
			t.Errorf("%s scores %v: a hit's score is above 0, so a threshold of 0 keeps it", h.Path, h.Score)
		}
	}
	// A word alone is matched as the start of a longer one: Waymarks does
	// not stem, and "ticket" still finds "tickets".
	hits, err = s.Search(bg, knowledge.Query{Text: "ticket"})
	if err != nil || paths(hits) != "aquarium" {
		t.Errorf("a search for ticket finds %q, error %v, want the page that says tickets", paths(hits), err)
	}
	t.Logf("scores for ticket: %s", scores(hits))
	hits, err = s.Search(bg, knowledge.Query{Text: "aquarium"})
	t.Logf("scores for aquarium: %s (error %v)", scores(hits), err)
	if hits, err := s.Search(bg, knowledge.Query{Text: message, Limit: 1}); err != nil || paths(hits) != "aquarium" {
		t.Errorf("with a limit of 1 the search finds %q, error %v", paths(hits), err)
	}
	if hits, err := s.Search(bg, knowledge.Query{Text: message, Space: "no-such-space"}); err != nil || len(hits) != 0 {
		t.Errorf("in a space the store does not hold the search finds %d, error %v", len(hits), err)
	}
	// A message as a person writes it, with marks Waymarks' search would
	// read as its own syntax.
	for _, text := range []string{`what's "on" at the aquarium?`, "aquarium -tickets", "aquarium AND (tickets", "tickets: aquarium*", "a"} {
		if _, err := s.Search(bg, knowledge.Query{Text: text}); err != nil {
			t.Errorf("a search for %q: error %v, want none", text, err)
		}
	}
}

// The marker follows the catalog and the labels, and nothing else.
func TestTheMarkerOnARealWaymarks(t *testing.T) {
	s, r := realStore(t)
	page := knowledgetest.SeedPage{Space: "home", Path: "well", Title: "Well", Kind: "note", Body: "The well is tested each spring."}
	r.seed(knowledgetest.Content{Pages: []knowledgetest.SeedPage{page}})
	marker := func() string {
		t.Helper()
		m, err := s.CatalogMarker(bg)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	first := marker()
	page.Body = "The well was tested and is clean."
	r.seed(knowledgetest.Content{Pages: []knowledgetest.SeedPage{page}})
	if marker() != first {
		t.Error("the marker changed when only a page's body did")
	}
	page.Title = "The well"
	r.seed(knowledgetest.Content{Pages: []knowledgetest.SeedPage{page}})
	if marker() == first {
		t.Error("the marker did not change when a page's title did")
	}
	r.call("PUT", "/v1/spaces/attic", r.owner, map[string]string{"label": "normal", "title": "attic"}, nil)
	withSpace := marker()
	r.seed(knowledgetest.Content{Sensitive: []string{"attic"}})
	if marker() == withSpace {
		t.Error("the marker did not change when an empty space was made sensitive")
	}
}

// A space's name is Waymarks' to rule on, and a space it can name and does
// not hold yet is made by the first source for it.
func TestASourceForASpaceWaymarksCannotNameOnARealWaymarks(t *testing.T) {
	s, r := realStore(t)
	spaceNamesAreWaymarks(t, s)
	var sources []struct {
		ID int64 `json:"id"`
	}
	r.call("GET", "/v1/sources", r.owner, nil, &sources)
	if len(sources) != 1 {
		t.Errorf("the instance holds %d sources, want the one whose space it could name", len(sources))
	}
}

// A whole text goes to a real Waymarks as a source, unchanged, and a
// corrected one replaces it once.
func TestADocumentIsSentAsASourceOnARealWaymarks(t *testing.T) {
	r := startReal(t, realBinary(t))
	ts := newTenant(t)
	setSetting(t, ts, SettingAddress, r.address)
	for _, name := range []string{realReader, realIntake} {
		if err := ts.Secrets().Set(realSecretOf[name], r.tokens[name]); err != nil {
			t.Fatal(err)
		}
	}
	documentsAreSent(t, ts)
	for _, row := range r.audit() {
		if row.Action == "source.add" && row.Actor != realIntake {
			t.Errorf("a source was added by %s", row.Actor)
		}
	}
}
