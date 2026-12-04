package wikijobs

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/embedding"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Every name and token here is invented.

func TestAGrantIsReadAsTheKitWritesIt(t *testing.T) {
	got, err := parseGrant("*:read,search,write_pages;health:read")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Space != "*" || strings.Join(got[0].Actions, " ") != "read search write_pages" || got[1].Space != "health" || strings.Join(got[1].Actions, " ") != "read" {
		t.Fatalf("read as %+v", got)
	}
	for _, j := range Jobs() {
		if j.Grant == "" {
			continue
		}
		if _, err := parseGrant(j.Grant); err != nil {
			t.Errorf("%s: %v", j.Name, err)
		}
	}
	for _, bad := range []string{"", "read,search", "*:", ":read", "*:read,,search"} {
		if _, err := parseGrant(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

// One administrator's token sets every Waymarks job up: a principal with
// the kit's grant where there was none, a token of its own in the vault,
// and nothing changed for a job that had its token. No token leaves.
func TestOneStepSetsTheWaymarksJobsUp(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	// The compile job was set up by hand before, and lint's principal is
	// there with no token kept.
	had := f.token("keystone-compile")
	g.secret("knowledge.waymarks.compile", had)
	f.mu.Lock()
	f.made["keystone-lint"] = fakeGrants["keystone-lint"]
	f.mu.Unlock()
	admin := f.token("keeper")
	g.serve()

	if st := g.state(JobUpkeep); st.Problem == "" || st.HasToken {
		t.Fatalf("the upkeep job before its setup: %+v", st)
	}

	var got SetupReply
	raw := g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &got)
	if strings.Contains(raw, admin) || strings.Contains(raw, "invented-issued-token") {
		t.Fatalf("a token was sent back: %s", raw)
	}
	by := map[string]SetupJob{}
	for _, j := range got.Jobs {
		by[j.Name] = j
		if j.Problem != "" {
			t.Errorf("%s: %s", j.Name, j.Problem)
		}
	}
	if len(got.Jobs) != 4 {
		t.Fatalf("%d jobs answered, want the four Waymarks jobs: %+v", len(got.Jobs), got.Jobs)
	}
	if j := by[JobCompile]; j.Made || j.Stored {
		t.Errorf("the compile job had its token and was changed: %+v", j)
	}
	if j := by[JobLint]; j.Made || !j.Stored {
		t.Errorf("the lint job's principal was there: %+v", j)
	}
	for _, name := range []string{JobUpkeep, JobFixIssues} {
		if j := by[name]; !j.Made || !j.Stored {
			t.Errorf("the %s job: %+v", name, j)
		}
	}

	// Each job's own token is in the vault, and Waymarks knows it as the
	// job's principal with the kit's grant.
	g.with(func(s *tenant.Store) {
		if tok, _, _ := s.Secrets().Get("knowledge.waymarks.compile"); tok != had {
			t.Error("the compile job's token was replaced")
		}
		for _, j := range Jobs() {
			if j.Secret == "" || j.Name == JobCompile {
				continue
			}
			tok, _, err := s.Secrets().Get(j.Secret)
			if err != nil || tok == "" {
				t.Fatalf("%s has no token kept: %v", j.Name, err)
			}
			f.mu.Lock()
			p, ok := f.principals[tok]
			f.mu.Unlock()
			if !ok || p.name != j.Principal {
				t.Errorf("%s keeps a token of %q", j.Name, p.name)
			}
			want, _ := parseGrant(j.Grant)
			for _, a := range want[0].Actions {
				if !p.actions[a] {
					t.Errorf("%s's principal may not %s", j.Name, a)
				}
			}
			if len(p.actions) != len(want[0].Actions) {
				t.Errorf("%s's principal has %d actions, want %d", j.Name, len(p.actions), len(want[0].Actions))
			}
		}
	})
	for _, name := range []string{JobCompile, JobLint, JobUpkeep, JobFixIssues} {
		if st := g.state(name); st.Problem != "" || !st.HasToken {
			t.Errorf("the %s job after the setup: %q, token %v", name, st.Problem, st.HasToken)
		}
	}
	// Waymarks' audit names the administrator for each principal and token.
	var made, issued int
	for _, e := range f.entries() {
		if e.Actor != "keeper" {
			continue
		}
		switch e.Action {
		case "principals.create":
			made++
		case "principals.token":
			issued++
		}
	}
	// Two jobs' principals and the store's reader and intake were made, and
	// a token issued for each of those and for lint (decision 1018).
	if made != 4 || issued != 5 {
		t.Errorf("the administrator made %d principals and issued %d tokens, want 4 and 5", made, issued)
	}
	if len(got.Roles) != 2 || got.Roles[0].Name != TokenReader || got.Roles[1].Name != TokenIntake {
		t.Fatalf("the roles answered: %+v", got.Roles)
	}
	g.with(func(s *tenant.Store) {
		for _, k := range roles() {
			tok, _, err := s.Secrets().Get(k.Secret)
			if err != nil || tok == "" {
				t.Fatalf("%s has no token kept: %v", k.Name, err)
			}
			f.mu.Lock()
			p := f.principals[tok]
			f.mu.Unlock()
			want, _ := parseGrant(k.Grant)
			if p.name != k.Principal || len(p.actions) != len(want[0].Actions) {
				t.Errorf("%s keeps a token of %q with %d actions, want %s with %d", k.Name, p.name, len(p.actions), k.Principal, len(want[0].Actions))
			}
		}
	})

	// A second time changes nothing.
	g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &got)
	for _, j := range append(got.Jobs, got.Roles...) {
		if j.Made || j.Stored || j.Problem != "" {
			t.Errorf("the second setup changed %s: %+v", j.Name, j)
		}
	}
}

// A token that is not an administrator's, or that Waymarks does not know,
// sets nothing up and is not repeated.
func TestSetupWantsAnAdministratorsToken(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	reader := f.token("keystone-reader")
	g.serve()

	for name, c := range map[string]struct {
		token string
		want  int
	}{
		"a reader's":     {reader, http.StatusConflict},
		"an unknown one": {"invented-token-nobody-has", http.StatusConflict},
		"none":           {"", http.StatusBadRequest},
		"two words":      {"invented token", http.StatusBadRequest},
	} {
		raw := g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: c.token}, c.want, nil)
		if c.token != "" && strings.Contains(raw, c.token) {
			t.Errorf("%s: the token is in the answer: %s", name, raw)
		}
	}
	g.with(func(s *tenant.Store) {
		names, err := s.Secrets().Names()
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if strings.HasPrefix(n, "knowledge.waymarks.") {
				t.Errorf("the secret %s was kept", n)
			}
		}
	})
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.made) != 0 {
		t.Errorf("principals were made: %v", f.made)
	}
}

// The same step connects search by meaning (decision 1017): Waymarks is
// told the model and size the person's embedding model answered with, and
// the embedder gets a principal and a token of its own, kept in the vault
// and never sent back.
func TestOneStepConnectsSearchByMeaning(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	admin := f.token("keeper")
	g.serve()
	asked := 0
	g.wiki.probe = func(context.Context, *tenant.Store, string) (string, int, error) {
		asked++
		return "invented-embed", 8, nil
	}

	var got SetupReply
	raw := g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &got)
	if strings.Contains(raw, admin) || strings.Contains(raw, "invented-issued-token") {
		t.Fatalf("a token was sent back: %s", raw)
	}
	s := got.Search
	if s == nil || s.Problem != "" || !s.Stored || s.Model != "invented-embed" || s.Size != 8 || s.Principal != "keystone-embedder" {
		t.Fatalf("search by meaning after the setup: %+v", s)
	}
	f.mu.Lock()
	model, size := f.settings["search.embedding_model"], f.settings["search.vector_size"]
	f.mu.Unlock()
	if model != "invented-embed" || size != "8" {
		t.Errorf("Waymarks was told the model %q and the size %q", model, size)
	}
	g.with(func(st *tenant.Store) {
		tok, _, err := st.Secrets().Get("knowledge.waymarks.embedder")
		if err != nil || tok == "" {
			t.Fatalf("the embedder has no token kept: %v", err)
		}
		f.mu.Lock()
		p, ok := f.principals[tok]
		f.mu.Unlock()
		if !ok || p.name != "keystone-embedder" {
			t.Fatalf("the embedder keeps a token of %q", p.name)
		}
		// Its grant lists and writes vectors and nothing more.
		if len(p.actions) != 2 || !p.actions["read"] || !p.actions["write_pages"] {
			t.Errorf("the embedder's principal may %v, want read and write_pages alone", p.actions)
		}
	})

	// A second time issues no second token, and keeps Waymarks in step.
	g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &got)
	if got.Search == nil || got.Search.Stored || got.Search.Problem != "" {
		t.Errorf("the second setup of search by meaning: %+v", got.Search)
	}
	if asked != 2 {
		t.Errorf("the embedding model was asked %d times, want once for each setup", asked)
	}
}

// With no embedding model, the step changes nothing in Waymarks and says so.
func TestSearchByMeaningWaitsForAnEmbeddingModel(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	admin := f.token("keeper")
	g.serve()

	var got SetupReply
	g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &got)
	if got.Search == nil || got.Search.Problem != "" || got.Search.Stored || !strings.Contains(got.Search.Said, "no embedding model") {
		t.Fatalf("search by meaning with no model: %+v", got.Search)
	}
	f.mu.Lock()
	n := len(f.settings)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("Waymarks had %d settings changed", n)
	}
	g.with(func(st *tenant.Store) {
		if tok, _, _ := st.Secrets().Get("knowledge.waymarks.embedder"); tok != "" {
			t.Error("an embedder token was kept with no model")
		}
	})
}

// A model that does not answer sets nothing up, and the reason is said.
func TestSearchByMeaningSaysWhenTheModelDoesNotAnswer(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	admin := f.token("keeper")
	g.serve()
	g.wiki.probe = func(context.Context, *tenant.Store, string) (string, int, error) {
		return "", 0, errors.New("the engine is still loading")
	}

	var got SetupReply
	g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &got)
	if got.Search == nil || !strings.Contains(got.Search.Problem, "still loading") || got.Search.Stored {
		t.Fatalf("search by meaning with a silent model: %+v", got.Search)
	}
	f.mu.Lock()
	n := len(f.settings)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("Waymarks had %d settings changed", n)
	}
}

// The list says how search by meaning stands for a person whose store is
// Waymarks, so the Scheduled screen can offer the connection: the model
// there is to connect, and whether the embedder's token is kept. It says
// nothing for another store, and never the token.
func TestTheListSaysHowSearchByMeaningStands(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.serve()
	g.wiki.named = func(context.Context, *tenant.Store) (string, error) { return "invented-embed", nil }

	var got JobsReply
	g.call("GET", "wiki-jobs", nil, http.StatusOK, &got)
	if got.Search != nil {
		t.Fatalf("search by meaning with no Waymarks store: %+v", got.Search)
	}

	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	g.call("GET", "wiki-jobs", nil, http.StatusOK, &got)
	if got.Search == nil || got.Search.Connected || got.Search.Model != "invented-embed" {
		t.Fatalf("search by meaning before the connection: %+v", got.Search)
	}

	g.secret("knowledge.waymarks.embedder", "invented-embedder-token")
	raw := g.call("GET", "wiki-jobs", nil, http.StatusOK, &got)
	if got.Search == nil || !got.Search.Connected {
		t.Fatalf("search by meaning after the connection: %+v", got.Search)
	}
	if strings.Contains(raw, "invented-embedder-token") {
		t.Fatalf("the embedder's token was sent back: %s", raw)
	}

	// With no embedding model there is nothing to connect, and it says so
	// by naming none.
	g.wiki.named = func(context.Context, *tenant.Store) (string, error) { return "", embedding.ErrNoModel }
	got = JobsReply{}
	g.call("GET", "wiki-jobs", nil, http.StatusOK, &got)
	if got.Search == nil || got.Search.Model != "" {
		t.Fatalf("search by meaning with no model: %+v", got.Search)
	}
}
