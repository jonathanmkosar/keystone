package turn

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/memory"
	"keystone/internal/tenantsettings"
)

// Every person, place and fact in these tests is invented.

// zipped makes an export of Markdown pages, one folder around them all.
func zipped(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, text := range files {
		w, err := zw.Create("memory-2026-03-10/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func exported(name, description, body string) string {
	return "---\nname: \"" + name + "\"\ndescription: \"" + description + "\"\n---\n\n" + body + "\n"
}

// An export is brought in, its pages are listed by group with their opening
// lines, and one is read, changed and removed. Another person sees none.
func TestAPersonsOwnPagesAreBroughtInReadChangedAndRemoved(t *testing.T) {
	g := newRig(t)
	g.setFor(g.test.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	g.setFor(g.ordinary.ID, tenantsettings.Person, knowledge.SettingAdapter, builtin.Name)
	sv := g.serveScreens()
	export := zipped(t, map[string]string{
		"profile.md":                      exported("profile", "Who Robin is: the workshop and the town", "- Runs a joinery workshop"),
		"topics/bee-keeping.md":           exported("bee-keeping", "Robin's two hives and what they need", "- Keeps two hives\n- Feeds syrup in October"),
		"people/dana-whitlow.md":          exported("dana-whitlow", "Neighbour who shares the school run", "- Has a daughter, Wren"),
		"projects/Boat Shed/overview.md":  exported("overview", "The boat shed rebuild", "- Roof first, then the doors"),
		"projects/Boat Shed/mcp-notes.md": exported("mcp-notes", "Notes on the shed's MCP server", "- One tool so far"),
		"notes.txt":                       "Not a page.",
	})

	var in memory.Imported
	sv.call(g.test.ID, "POST", "memory/import", export, http.StatusOK, &in)
	if in.Added != 5 || in.Changed != 0 || in.Same != 0 || len(in.Skipped) != 1 || in.Skipped[0].File != "notes.txt" ||
		strings.Join(in.Spaces, ",") != "Boat Shed,people,topics,you" {
		t.Fatalf("the import answered %+v", in)
	}
	sv.call(g.test.ID, "POST", "memory/import", export, http.StatusOK, &in)
	if in.Added != 0 || in.Changed != 0 || in.Same != 5 {
		t.Fatalf("the same export again answered %+v", in)
	}

	var over MemoryOverview
	sv.call(g.test.ID, "GET", "memory", "", http.StatusOK, &over)
	if !over.Store.CanWritePages {
		t.Errorf("the built-in store is said to take no pages: %+v", over.Store)
	}
	find := func(space, path string) MemoryPage {
		t.Helper()
		at := slices.IndexFunc(over.Spaces, func(sp MemorySpace) bool { return sp.Name == space })
		if at < 0 {
			t.Fatalf("the overview has no space %q: %+v", space, over.Spaces)
		}
		pg := slices.IndexFunc(over.Spaces[at].Pages, func(p MemoryPage) bool { return p.Path == path })
		if pg < 0 {
			t.Fatalf("the space %q has no page at %q: %+v", space, path, over.Spaces[at].Pages)
		}
		return over.Spaces[at].Pages[pg]
	}
	bees := find("topics", "bee-keeping")
	if bees.Title != "Bee Keeping" || bees.Kind != "topic" || bees.Summary != "Robin's two hives and what they need" || bees.Updated == "" {
		t.Errorf("the page is listed as %+v", bees)
	}
	if notes := find("Boat Shed", "mcp-notes"); notes.Title != "MCP Notes" || notes.Kind != "project" {
		t.Errorf("the project's page is listed as %+v", notes)
	}
	if you := find("you", "profile"); you.Title != "Profile" || you.Kind != "you" {
		t.Errorf("the person's own page is listed as %+v", you)
	}

	var page MemoryPageView
	sv.call(g.test.ID, "GET", "memory/pages/"+bees.ID, "", http.StatusOK, &page)
	if page.ID != bees.ID || page.Space != "topics" || page.Sensitive || page.Title != "Bee Keeping" || page.Summary != "Robin's two hives and what they need" ||
		page.Body != "- Keeps two hives\n- Feeds syrup in October" || page.Updated == "" || !page.CanChange {
		t.Fatalf("the page reads as %+v", page)
	}

	change, _ := json.Marshal(MemoryPageDraft{Title: "Beekeeping", Summary: "Robin's three hives", Body: "- Keeps three hives"})
	sv.call(g.test.ID, "PUT", "memory/pages/"+bees.ID, string(change), http.StatusOK, &page)
	if page.ID != bees.ID || page.Path != "bee-keeping" || page.Kind != "topic" || page.Title != "Beekeeping" || page.Summary != "Robin's three hives" || page.Body != "- Keeps three hives" {
		t.Fatalf("the changed page reads as %+v", page)
	}

	fresh, _ := json.Marshal(MemoryPageNew{Space: "topics", Title: "Rye bread", Summary: "The loaf Robin bakes on Saturdays", Body: "- 70 percent rye"})
	var made MemoryPageView
	sv.call(g.test.ID, "POST", "memory/pages", string(fresh), http.StatusCreated, &made)
	if made.ID == "" || made.Path != "rye-bread" || made.Kind != "topic" || made.Space != "topics" {
		t.Fatalf("the new page reads as %+v", made)
	}
	sv.call(g.test.ID, "POST", "memory/pages", string(fresh), http.StatusConflict, nil)

	for name, tc := range map[string]struct {
		method, path, body string
		want               int
	}{
		"a new page with no group":   {"POST", "memory/pages", `{"title":"Tea","body":"- Green"}`, http.StatusBadRequest},
		"a new page with no words":   {"POST", "memory/pages", `{"space":"topics","title":"Tea"}`, http.StatusBadRequest},
		"a change with no title":     {"PUT", "memory/pages/" + made.ID, `{"body":"- words"}`, http.StatusBadRequest},
		"a change of a missing page": {"PUT", "memory/pages/page-999999", `{"title":"Tea","body":"- Green"}`, http.StatusNotFound},
		"a page too long":            {"PUT", "memory/pages/" + made.ID, `{"title":"Tea","body":"` + strings.Repeat("words ", 5000) + `"}`, http.StatusRequestEntityTooLarge},
		"an export that is no zip":   {"POST", "memory/import", "these are not a zip's bytes", http.StatusBadRequest},
		"a missing page":             {"GET", "memory/pages/page-999999", "", http.StatusNotFound},
		"an id that is no page's":    {"GET", "memory/pages/source-1", "", http.StatusNotFound},
	} {
		resp := sv.request(g.test.ID, tc.method, tc.path, tc.body, nil)
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s: answered %d, want %d", name, resp.StatusCode, tc.want)
		}
	}

	// Another person's store holds none of it: the same id is not theirs.
	sv.call(g.ordinary.ID, "GET", "memory/pages/"+bees.ID, "", http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "DELETE", "memory/pages/"+bees.ID, "", http.StatusNotFound, nil)
	var theirs MemoryOverview
	sv.call(g.ordinary.ID, "GET", "memory", "", http.StatusOK, &theirs)
	for _, sp := range theirs.Spaces {
		if len(sp.Pages) > 0 {
			t.Errorf("another person's Memory screen lists pages: %+v", sp)
		}
	}

	// The pages are written out as a zip to save, and another person's
	// export holds none of them.
	resp := sv.request(g.test.ID, "GET", "memory/export", "", nil)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/zip" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), `attachment; filename=keystone-memory-`) || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("the export answered %d with %v", resp.StatusCode, resp.Header)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"keystone-memory/profile.md", "keystone-memory/topics/bee-keeping.md", "keystone-memory/people/dana-whitlow.md", "keystone-memory/projects/Boat Shed/overview.md"} {
		if !names[want] {
			t.Errorf("the export has no %s: %v", want, names)
		}
	}
	back, _, err := memory.ReadExport(zr, memory.Limits{PageMaxChars: 20000, TitleMaxChars: 200, ImportMaxPages: 100})
	if err != nil || len(back) != len(zr.File) {
		t.Errorf("the export reads back as %d pages of %d: %v", len(back), len(zr.File), err)
	}
	sv.call(g.ordinary.ID, "GET", "memory/export", "", http.StatusConflict, nil)

	var gone MemoryPageGone
	sv.call(g.test.ID, "DELETE", "memory/pages/"+bees.ID, "", http.StatusOK, &gone)
	if !gone.Removed {
		t.Errorf("the removal answered %+v", gone)
	}
	sv.call(g.test.ID, "GET", "memory/pages/"+bees.ID, "", http.StatusNotFound, nil)
	sv.call(g.test.ID, "DELETE", "memory/pages/"+bees.ID, "", http.StatusNotFound, nil)
}

// With no store there are no pages, and nothing is brought in.
func TestWithNoStoreThereAreNoPages(t *testing.T) {
	g := newRig(t)
	g.setFor(g.test.ID, tenantsettings.Person, knowledge.SettingAdapter, knowledge.None)
	sv := g.serveScreens()
	export := zipped(t, map[string]string{"topics/tea.md": exported("tea", "Tea", "- Green")})
	for _, call := range [][3]string{
		{"POST", "memory/import", export},
		{"GET", "memory/export", ""},
		{"GET", "memory/pages/page-1", ""},
		{"POST", "memory/pages", `{"space":"topics","title":"Tea","body":"- Green"}`},
		{"DELETE", "memory/pages/page-1", ""},
	} {
		resp := sv.request(g.test.ID, call[0], call[1], call[2], nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Errorf("%s %s with no store answered %d, want 409", call[0], call[1], resp.StatusCode)
		}
	}
	var over MemoryOverview
	sv.call(g.test.ID, "GET", "memory", "", http.StatusOK, &over)
	if over.Store.CanWritePages {
		t.Errorf("no store, and pages are said to be taken: %+v", over.Store)
	}
}
