package wikijobs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// read returns a setting as the person has it.
func (g *rig) read(key string) string {
	g.t.Helper()
	var out string
	g.with(func(s *tenant.Store) {
		v, err := tenantsettings.Get(context.Background(), s, g.settings, key)
		if err != nil {
			g.t.Fatalf("reading %s: %v", key, err)
		}
		out = v
	})
	return out
}

// waymarksSecrets lists the Waymarks tokens the person's vault holds.
func (g *rig) waymarksSecrets() []string {
	g.t.Helper()
	var out []string
	g.with(func(s *tenant.Store) {
		names, err := s.Secrets().Names()
		if err != nil {
			g.t.Fatal(err)
		}
		for _, n := range names {
			if strings.HasPrefix(n, "knowledge.waymarks.") {
				out = append(out, n)
			}
		}
	})
	slices.Sort(out)
	return out
}

// A person with no knowledge store, no address and no token gives the
// address and an administrator's token once, and is on Waymarks (P12-01,
// decision 1071).
func TestOneStepConnectsWaymarks(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	admin := f.token("keeper")
	g.serve()
	if got := g.read(knowledge.SettingAdapter); got != "none" {
		t.Fatalf("before, the store is %q", got)
	}

	var got ConnectReply
	raw := g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: " " + f.server.URL + "/ ", AdminToken: admin}, http.StatusOK, &got)
	if strings.Contains(raw, admin) || strings.Contains(raw, "invented-issued-token") {
		t.Fatalf("a token was sent back: %s", raw)
	}
	if got.Address != f.server.URL || got.Adapter != StoreWaymarks || !got.Switched {
		t.Errorf("the reply says address %q, adapter %q, switched %v", got.Address, got.Adapter, got.Switched)
	}
	if !got.Store.Answers || got.Store.Pages != 1 || got.Store.Problem != "" {
		t.Errorf("the store's check reads %+v, want an answer with the one page a fresh Waymarks holds", got.Store)
	}
	if len(got.Roles) != 2 || len(got.Jobs) != 0 {
		t.Fatalf("%d roles and %d jobs answered, want the reader and the intake and no job: %s", len(got.Roles), len(got.Jobs), raw)
	}
	for _, role := range got.Roles {
		if !role.Made || !role.Stored || role.Problem != "" {
			t.Errorf("%s: %+v", role.Name, role)
		}
	}
	if got.Search == nil || got.Search.Stored || got.Search.Problem != "" {
		t.Errorf("with no embedding model, search by meaning reads %+v", got.Search)
	}
	if a := g.read("knowledge.waymarks_address"); a != f.server.URL {
		t.Errorf("the address kept is %q", a)
	}
	if a := g.read(knowledge.SettingAdapter); a != StoreWaymarks {
		t.Errorf("the store is %q", a)
	}
	if kept := g.waymarksSecrets(); !slices.Equal(kept, []string{"knowledge.waymarks.intake", "knowledge.waymarks.reader"}) {
		t.Errorf("the vault holds %v, want the reader's and the intake's tokens alone", kept)
	}
	g.with(func(s *tenant.Store) {
		names, _ := s.Secrets().Names()
		for _, n := range names {
			if v, _, _ := s.Secrets().Get(n); v == admin {
				t.Errorf("the administrator's token was kept, as %s", n)
			}
		}
	})
	// Each is a principal of its own with the least grant its work needs.
	f.mu.Lock()
	reader, intake := slices.Clone(f.made["keystone-reader"]), slices.Clone(f.made["keystone-intake"])
	made := len(f.made)
	f.mu.Unlock()
	slices.Sort(reader)
	if !slices.Equal(reader, []string{"read", "search"}) || !slices.Equal(intake, []string{"add_sources"}) || made != 2 {
		t.Errorf("Waymarks was given a reader that may %v and an intake that may %v, %d principals in all", reader, intake, made)
	}

	// The store works at once: a fact told in chat goes in under the intake.
	g.tell(beehiveMessage)
	g.waitFor("the memory pass to add the fact", func() bool { return len(f.sourceList()) == 1 })
	for _, e := range f.entries() {
		if e.Action == "sources.add" && e.Actor != "keystone-intake" {
			t.Errorf("the source was added by %s", e.Actor)
		}
	}

	// Again, with the jobs: what is there is left, and the four are added.
	got = ConnectReply{}
	raw = g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: f.server.URL, AdminToken: admin, Jobs: true}, http.StatusOK, &got)
	if strings.Contains(raw, admin) || strings.Contains(raw, "invented-issued-token") {
		t.Fatalf("a token was sent back: %s", raw)
	}
	if got.Switched || got.Adapter != StoreWaymarks || !got.Store.Answers {
		t.Errorf("the second time the reply says adapter %q, switched %v, store %+v", got.Adapter, got.Switched, got.Store)
	}
	for _, role := range got.Roles {
		if role.Made || role.Stored {
			t.Errorf("%s had a token Waymarks knows, and it was changed: %+v", role.Name, role)
		}
	}
	if len(got.Jobs) != 4 {
		t.Fatalf("%d jobs answered, want four", len(got.Jobs))
	}
	for _, j := range got.Jobs {
		if !j.Made || !j.Stored || j.Problem != "" {
			t.Errorf("%s: %+v", j.Name, j)
		}
	}
	if kept := g.waymarksSecrets(); len(kept) != 6 {
		t.Errorf("the vault holds %v", kept)
	}
}

// Nothing is kept, and nothing changes, until the Waymarks at the address
// has answered that the token is an administrator's.
func TestConnectingWaymarksChangesNothingUntilAnAdministratorAnswers(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	admin, reader := f.token("keeper"), f.token("keystone-reader")
	// Nothing listens here.
	gone := httptest.NewServer(http.NotFoundHandler())
	nowhere := gone.URL
	gone.Close()
	// Something that is not Waymarks.
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>It works!</html>"))
	}))
	t.Cleanup(other.Close)
	g.set("knowledge.adapter", "built-in")
	g.serve()

	for name, c := range map[string]struct {
		body ConnectBody
		want int
		code string
	}{
		"no address":               {ConnectBody{AdminToken: admin}, http.StatusBadRequest, "bad_address"},
		"an address with no scheme": {ConnectBody{Address: "127.0.0.1:7878", AdminToken: admin}, http.StatusBadRequest, "bad_address"},
		"a file address":            {ConnectBody{Address: "file:///etc/hosts", AdminToken: admin}, http.StatusBadRequest, "bad_address"},
		"a token in the address":    {ConnectBody{Address: strings.Replace(f.server.URL, "://", "://keeper:"+admin+"@", 1), AdminToken: admin}, http.StatusBadRequest, "bad_address"},
		"a query in the address":    {ConnectBody{Address: f.server.URL + "?token=" + admin, AdminToken: admin}, http.StatusBadRequest, "bad_address"},
		"no token":                  {ConnectBody{Address: f.server.URL}, http.StatusBadRequest, "bad_token"},
		"two words":                 {ConnectBody{Address: f.server.URL, AdminToken: "invented token"}, http.StatusBadRequest, "bad_token"},
		"a reader's token":          {ConnectBody{Address: f.server.URL, AdminToken: reader}, http.StatusConflict, "not_admin"},
		"a token nobody has":        {ConnectBody{Address: f.server.URL, AdminToken: "invented-token-nobody-has"}, http.StatusConflict, "not_admin"},
		"nothing at the address":    {ConnectBody{Address: nowhere, AdminToken: admin}, http.StatusBadGateway, "waymarks"},
		"something else there":      {ConnectBody{Address: other.URL, AdminToken: admin}, http.StatusBadGateway, "waymarks"},
	} {
		raw := g.call("POST", "knowledge/waymarks/connect", c.body, c.want, nil)
		if !strings.Contains(raw, `"`+c.code+`"`) {
			t.Errorf("%s: the answer is %s, want the code %s", name, raw, c.code)
		}
		for _, token := range []string{admin, reader, "invented-token-nobody-has"} {
			if strings.Contains(raw, token) {
				t.Errorf("%s: a token is in the answer: %s", name, raw)
			}
		}
	}
	if a := g.read("knowledge.waymarks_address"); a != "" {
		t.Errorf("an address was kept: %q", a)
	}
	if a := g.read(knowledge.SettingAdapter); a != "built-in" {
		t.Errorf("the store was changed to %q", a)
	}
	if kept := g.waymarksSecrets(); len(kept) != 0 {
		t.Errorf("tokens were kept: %v", kept)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.made) != 0 {
		t.Errorf("principals were made: %v", f.made)
	}
}

// A Waymarks that makes the tokens and then does not answer the reader
// leaves the person on the store they had.
func TestConnectingWaymarksKeepsTheOldStoreWhenTheReaderIsNotAnswered(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	admin := f.token("keeper")
	g.set("knowledge.adapter", "built-in")
	g.serve()
	// The reader's agent is there already with a grant that cannot read.
	f.mu.Lock()
	f.made["keystone-reader"] = []string{"add_sources"}
	f.mu.Unlock()

	var got ConnectReply
	raw := g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: f.server.URL, AdminToken: admin}, http.StatusOK, &got)
	if got.Store.Answers || got.Store.Problem == "" || got.Switched || got.Adapter != "built-in" {
		t.Errorf("the reply is %s", raw)
	}
	if a := g.read(knowledge.SettingAdapter); a != "built-in" {
		t.Errorf("the store was changed to %q", a)
	}
	if strings.Contains(raw, admin) || strings.Contains(raw, "invented-issued-token") {
		t.Errorf("a token is in the answer: %s", raw)
	}
}
