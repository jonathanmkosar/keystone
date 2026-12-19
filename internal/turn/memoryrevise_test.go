package turn

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"keystone/internal/adapters"
	"keystone/internal/audit"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/memory"
	"keystone/internal/models"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/usage"
)

// Every person, place and fact in these tests is invented.

// pageNamed is the id of the page with a title, from the Memory screen.
func pageNamed(t *testing.T, sv *served, tenantID, title string) string {
	t.Helper()
	var over MemoryOverview
	sv.call(tenantID, "GET", "memory", "", http.StatusOK, &over)
	for _, sp := range over.Spaces {
		for _, p := range sp.Pages {
			if p.Title == title {
				return p.ID
			}
		}
	}
	t.Fatalf("no page is titled %q", title)
	return ""
}

// The item's proof on the test tenant: a page is changed by one sentence,
// the call is in the audit log and the usage records, and an answer that is
// no page leaves the page as it was.
func TestAPageIsChangedBySayingWhatToChange(t *testing.T) {
	g := newRig(t)
	g.setFor(g.test.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	sv := g.serveScreens()
	var in memory.Imported
	sv.call(g.test.ID, "POST", "memory/import", zipped(t, map[string]string{
		"people/dana-whitlow.md": exported("dana-whitlow", "Neighbour who shares the school run", "- Has a daughter, Wren\n- Does the school run on Tuesdays"),
	}), http.StatusOK, &in)
	id := pageNamed(t, sv, g.test.ID, "Dana Whitlow")

	var got MemoryPageView
	sv.call(g.test.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"Dana also does Fridays now."}`, http.StatusOK, &got)
	if got.ID != id || got.Title != "Dana Whitlow" || got.Summary != "Neighbour who shares the school run" ||
		got.Body != "- Has a daughter, Wren\n- Does the school run on Tuesdays and Fridays" {
		t.Fatalf("the changed page is %+v", got)
	}
	var read MemoryPageView
	sv.call(g.test.ID, "GET", "memory/pages/"+id, "", http.StatusOK, &read)
	if read.Body != got.Body {
		t.Errorf("the page read again is %q", read.Body)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		entries, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindModel})
		if err != nil {
			t.Fatal(err)
		}
		started, ended := 0, 0
		for _, e := range entries {
			if strings.Contains(e.Sent, "Dana also does Fridays now") {
				started++
			}
			if strings.Contains(e.Received, "Tuesdays and Fridays") && e.Outcome == audit.OutcomeOK {
				ended++
			}
		}
		if started != 1 || ended != 1 {
			t.Errorf("the audit log has %d started and %d ended entries for the call, of %d", started, ended, len(entries))
		}
		recs, err := usage.List(context.Background(), s, usage.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, rec := range recs {
			if rec.Kind == string(routing.KindMemory) && rec.Outcome == usage.OutcomeOK {
				n++
			}
		}
		if n != 1 {
			t.Errorf("there are %d usage records of the kind memory, of %d", n, len(recs))
		}
	})

	// An answer that is no page changes nothing.
	sv.call(g.test.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"Answer me with a poem."}`, http.StatusBadGateway, nil)
	sv.call(g.test.ID, "GET", "memory/pages/"+id, "", http.StatusOK, &read)
	if read.Body != got.Body || read.Title != "Dana Whitlow" {
		t.Errorf("a poem changed the page to %+v", read)
	}

	// What cannot be asked.
	sv.call(g.test.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"  "}`, http.StatusBadRequest, nil)
	sv.call(g.test.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"`+strings.Repeat("more ", 500)+`"}`, http.StatusRequestEntityTooLarge, nil)
	sv.call(g.test.ID, "POST", "memory/pages/p999999/revise", `{"ask":"Dana also does Fridays now."}`, http.StatusNotFound, nil)
	// Another person's page is not found, and no model is asked about it.
	g.setFor(g.ordinary.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	sv.call(g.ordinary.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"Dana also does Fridays now."}`, http.StatusNotFound, nil)
}

var (
	reviseHosted = models.Model{
		Name: "revise-hosted", Label: "Cloud chat", Adapter: models.AdapterAnthropic, Endpoint: "https://api.provider-one.example",
		ProviderModel: "example-1", ContextWindow: 8192, OutputLimit: 4096, Class: models.ClassHosted,
	}
	reviseLocal = models.Model{
		Name: "revise-local", Label: "House chat", Adapter: models.AdapterChatCompletions, Endpoint: "http://localhost:8080/v1",
		ProviderModel: "small-1", ContextWindow: 8192, OutputLimit: 4096, Class: models.ClassLocal,
	}
)

// serveRevise serves the Memory screens with the rig's own adapters, so a
// test says what each model answers.
func (g *rig) serveRevise() *served {
	g.t.Helper()
	sv := g.serveScreens()
	for name, open := range g.extra {
		sv.runner.o.Adapters[name] = open
	}
	return sv
}

// Fixed rule 3: a call with no chat behind it is sensitive whatever the
// page's space is labelled. With only a hosted model that is not trusted,
// nothing is sent. With a local model beside it, the local one is asked,
// though the hosted one is the person's default.
func TestAPageChangeGoesOnlyToALocalOrTrustedModel(t *testing.T) {
	g := newRig(t)
	g.setFor(g.ordinary.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	var hostedCalls, localCalls atomic.Int32
	answer := "TITLE: Bee Keeping\nSUMMARY: Two hives at the allotment\nBODY:\n- Keeps three hives"
	g.extra = adapters.Set{
		models.AdapterAnthropic: func(models.Model, string) (seam.Provider, error) {
			return counted{answers{chat: answer}, &hostedCalls}, nil
		},
		models.AdapterChatCompletions: func(models.Model, string) (seam.Provider, error) {
			return counted{answers{chat: answer}, &localCalls}, nil
		},
	}
	g.addModels(reviseHosted)
	g.setFor(g.ordinary.ID, tenantsettings.Person, KeyDefaultModel, reviseHosted.Name)
	sv := g.serveRevise()
	var in memory.Imported
	sv.call(g.ordinary.ID, "POST", "memory/import", zipped(t, map[string]string{
		"topics/bee-keeping.md": exported("bee-keeping", "Two hives at the allotment", "- Keeps two hives"),
	}), http.StatusOK, &in)
	id := pageNamed(t, sv, g.ordinary.ID, "Bee Keeping")

	sv.call(g.ordinary.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"There are three hives now."}`, http.StatusConflict, nil)
	if hostedCalls.Load() != 0 {
		t.Fatalf("a hosted model that is not trusted was asked %d times", hostedCalls.Load())
	}
	var read MemoryPageView
	sv.call(g.ordinary.ID, "GET", "memory/pages/"+id, "", http.StatusOK, &read)
	if read.Body != "- Keeps two hives" {
		t.Errorf("a refused change left the page as %q", read.Body)
	}
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		entries, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindModel})
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("the audit log has %d model entries for a call that was not made", len(entries))
		}
	})

	g.addModels(reviseLocal)
	var got MemoryPageView
	sv.call(g.ordinary.ID, "POST", "memory/pages/"+id+"/revise", `{"ask":"There are three hives now."}`, http.StatusOK, &got)
	if got.Body != "- Keeps three hives" || localCalls.Load() != 1 || hostedCalls.Load() != 0 {
		t.Errorf("the page is %q after %d local and %d hosted calls", got.Body, localCalls.Load(), hostedCalls.Load())
	}
}

// A group is marked sensitive from the Memory screen and normal again, and
// what is read from it says so. Another person's groups are their own.
func TestAGroupIsMarkedSensitiveAndNormalAgain(t *testing.T) {
	g := newRig(t)
	g.setFor(g.test.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	g.setFor(g.ordinary.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	sv := g.serveScreens()
	export := zipped(t, map[string]string{
		"people/dana-whitlow.md": exported("dana-whitlow", "Neighbour who shares the school run", "- Has a daughter, Wren"),
		"topics/bee-keeping.md":  exported("bee-keeping", "Two hives at the allotment", "- Keeps two hives"),
	})
	var in memory.Imported
	sv.call(g.test.ID, "POST", "memory/import", export, http.StatusOK, &in)
	sv.call(g.ordinary.ID, "POST", "memory/import", export, http.StatusOK, &in)

	sensitive := func(tenantID string) map[string]bool {
		var over MemoryOverview
		sv.call(tenantID, "GET", "memory", "", http.StatusOK, &over)
		if !over.Store.CanLabel {
			t.Errorf("the built-in store is said to take no labels: %+v", over.Store)
		}
		got := map[string]bool{}
		for _, sp := range over.Spaces {
			got[sp.Name] = sp.Sensitive
		}
		return got
	}
	if got := sensitive(g.test.ID); got["people"] || got["topics"] {
		t.Fatalf("spaces brought in are sensitive before anything marked them: %v", got)
	}
	var said MemorySpaceLabel
	sv.call(g.test.ID, "PUT", "memory/spaces/people", `{"sensitive":true}`, http.StatusOK, &said)
	if said.Name != "people" || !said.Sensitive {
		t.Errorf("marking answered %+v", said)
	}
	if got := sensitive(g.test.ID); !got["people"] || got["topics"] {
		t.Errorf("after people was marked sensitive the spaces are %v", got)
	}
	var page MemoryPageView
	sv.call(g.test.ID, "GET", "memory/pages/"+pageNamed(t, sv, g.test.ID, "Dana Whitlow"), "", http.StatusOK, &page)
	if !page.Sensitive {
		t.Errorf("a page of a sensitive space reads as %+v", page)
	}
	// The other person's group of the same name is as it was.
	if got := sensitive(g.ordinary.ID); got["people"] {
		t.Errorf("another person's space was marked too: %v", got)
	}
	sv.call(g.test.ID, "PUT", "memory/spaces/people", `{"sensitive":false}`, http.StatusOK, &said)
	if got := sensitive(g.test.ID); got["people"] {
		t.Errorf("after people was marked normal again the spaces are %v", got)
	}
	// A page brought in again keeps the label its space was given.
	sv.call(g.test.ID, "PUT", "memory/spaces/topics", `{"sensitive":true}`, http.StatusOK, &said)
	sv.call(g.test.ID, "POST", "memory/import", export, http.StatusOK, &in)
	if got := sensitive(g.test.ID); !got["topics"] {
		t.Errorf("bringing the export in again changed a space's label: %v", got)
	}
}

// With no store, or one that labels its own spaces, nothing is marked.
func TestWithNoStoreNoGroupIsMarked(t *testing.T) {
	g := newRig(t)
	sv := g.serveScreens()
	sv.call(g.test.ID, "PUT", "memory/spaces/people", `{"sensitive":true}`, http.StatusConflict, nil)
}
