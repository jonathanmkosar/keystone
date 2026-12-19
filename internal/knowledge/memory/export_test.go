package memory

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
)

// Every person, place and fact in these tests is invented.

// written writes a store's export and reads it back as a zip.
func written(t *testing.T, ks knowledge.Store) (*zip.Reader, Exported) {
	t.Helper()
	var buf bytes.Buffer
	done, err := WriteExport(context.Background(), ks, &buf)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr, done
}

// filled is a store with the seed's two pages and the export's eight.
func filled(t *testing.T) knowledge.Store {
	t.Helper()
	ks := seed(t, store(t))
	pages, skipped, err := ReadExport(export(t, anExport()), limits())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Import(context.Background(), ks, pages, skipped); err != nil {
		t.Fatal(err)
	}
	return ks
}

// whole reads every page of a store, by its space and path.
func whole(t *testing.T, ks knowledge.Store) map[string]knowledge.Page {
	t.Helper()
	ctx := context.Background()
	entries, err := ks.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]knowledge.Page{}
	for _, e := range entries {
		p, err := ks.ReadPage(ctx, e.ID)
		if err != nil {
			t.Fatal(err)
		}
		out[p.Space+" | "+p.Path] = p
	}
	return out
}

func TestAStoreIsWrittenOutAsTheExportItWouldReadBack(t *testing.T) {
	ks := filled(t)
	zr, done := written(t, ks)
	var names []string
	files := map[string]string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		b.ReadFrom(rc)
		rc.Close()
		files[f.Name] = b.String()
	}
	sort.Strings(names)
	want := []string{
		"keystone-memory/areas/workshop-api.md",
		"keystone-memory/garden/plants/borage.md",
		"keystone-memory/health/notes/sleep.md", // a sensitive space is written too
		"keystone-memory/people/dana-whitlow.md",
		"keystone-memory/profile.md",
		"keystone-memory/projects/Boat Shed/ios_app-notes.md",
		"keystone-memory/projects/Boat Shed/overview.md",
		"keystone-memory/projects/Boat Shed/people/marek.md",
		"keystone-memory/recipes/rye.md",
		"keystone-memory/topics/bee-keeping.md",
	}
	if strings.Join(names, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the export holds\n%s\nwant\n%s", strings.Join(names, "\n"), strings.Join(want, "\n"))
	}
	if done.Pages != 10 || len(done.Left) != 0 || strings.Join(done.Spaces, ",") != "Boat Shed,areas,garden,health,people,recipes,topics,you" {
		t.Errorf("writing it said %+v", done)
	}
	if got, want := files["keystone-memory/topics/bee-keeping.md"], "---\nname: \"Bee Keeping\"\ndescription: \"Robin's two hives and what they need\"\nkind: topic\n---\n\n- Keeps two hives\n- Feeds syrup in October\n"; got != want {
		t.Errorf("a page is written as\n%q, want\n%q", got, want)
	}
	if got := files["keystone-memory/areas/workshop-api.md"]; !strings.Contains(got, `description: "The order API \"Plane\" the workshop uses"`) {
		t.Errorf("a quotation mark in an opening line is written as\n%s", got)
	}

	// Read back into the store it came from, nothing changes.
	pages, skipped, err := ReadExport(zr, limits())
	if err != nil || len(skipped) != 0 {
		t.Fatalf("reading the written export: %v, skipped %+v", err, skipped)
	}
	again, err := Import(context.Background(), ks, pages, skipped)
	if err != nil || again.Added != 0 || again.Changed != 0 || again.Same != 10 {
		t.Fatalf("bringing a store's own export back in: %+v, %v", again, err)
	}

	// Read into an empty store, every page is where it was, as it was.
	other, err := knowledge.Open(context.Background(), builtin.Name, store(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Close() })
	moved, err := Import(context.Background(), other, pages, nil)
	if err != nil || moved.Added != 10 {
		t.Fatalf("bringing the export into an empty store: %+v, %v", moved, err)
	}
	was, now := whole(t, ks), whole(t, other)
	if len(now) != len(was) {
		t.Fatalf("%d pages came back of %d", len(now), len(was))
	}
	for place, p := range was {
		q := now[place]
		if q.Title != p.Title || q.Kind != p.Kind || q.Body != p.Body {
			t.Errorf("%s came back as\n%+v, was\n%+v", place, q, p)
		}
	}
	// A label is the person's to set, and an export carries none.
	if now["health | notes/sleep"].Label.Sensitive() {
		t.Error("a page came back sensitive: an export marks nothing")
	}
}

func TestAnExportOfOneFolderIsNotReadBackAsPagesAboutThePerson(t *testing.T) {
	ctx := context.Background()
	ks, err := knowledge.Open(ctx, builtin.Name, store(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ks.Close() })
	if _, err := NewPage(ctx, ks, SpaceTopics, KindTopic, Draft{Title: "Sourdough", Summary: "The starter and the loaf.", Body: "- Fed on Fridays"}, limits()); err != nil {
		t.Fatal(err)
	}
	zr, _ := written(t, ks)
	pages, _, err := ReadExport(zr, limits())
	if err != nil || len(pages) != 1 || pages[0].Space != SpaceTopics || pages[0].Path != "sourdough" || pages[0].Kind != KindTopic {
		t.Fatalf("read back as %+v, %v", pages, err)
	}
}

func TestWhereAPageIsWrittenAndWhatItsFileSays(t *testing.T) {
	for _, c := range []struct{ space, where, kind, want string }{
		{"you", "profile", "you", "profile.md"},
		{"you", "notes/health", "you", "you/notes/health.md"},
		{"topics", "wine/reds", "topic", "topics/wine/reds.md"},
		{"Boat Shed", "overview", "project", "projects/Boat Shed/overview.md"},
		{"Boat Shed", "people/marek", "person", "projects/Boat Shed/people/marek.md"},
		{"Boat Shed", "notes", "", "Boat Shed/notes.md"},
		{"memory", "garden/beehives", "topic", "memory/garden/beehives.md"},
		// What could not be read back to where it was is not written.
		{"Topics", "wine", "topic", ""},
		{"projects", "a/b", "", ""},
		{"garden", "../up", "", ""},
		{"garden", "", "", ""},
		{"", "page", "", ""},
		{"garden", "a//b", "", ""},
		{`gar\den`, "a", "", ""},
	} {
		if got := FileOf(c.space, c.where, c.kind); got != c.want {
			t.Errorf("FileOf(%q, %q, %q) = %q, want %q", c.space, c.where, c.kind, got, c.want)
		}
	}
	// A page with no opening line has no description, and one with only an
	// opening line has no words after it.
	if got := PageFile("Lists", "", "- One\n- Two"); got != "---\nname: \"Lists\"\n---\n\n- One\n- Two\n" {
		t.Errorf("a page that opens with a list is written as %q", got)
	}
	if got := PageFile("Short", "note", "Only a line."); got != "---\nname: \"Short\"\ndescription: \"Only a line.\"\nkind: note\n---\n" {
		t.Errorf("a page of one line is written as %q", got)
	}
	// A title with a colon and quotation marks comes back as it was, and a
	// kind that is not one plain word is not written or read.
	file := PageFile(`Plan: the "big" one`, "two words", "What is planned.\n\n- Step one")
	name, description, kind, body := frontMatter(file)
	if name != `Plan: the "big" one` || description != "What is planned." || kind != "" || strings.TrimSpace(body) != "- Step one" {
		t.Errorf("read back as %q, %q, %q, %q", name, description, kind, body)
	}
	if _, _, kind, _ := frontMatter("---\nname: x\nkind: not a word\n---\nwords"); kind != "" {
		t.Errorf("a kind of several words was read as %q", kind)
	}
}

func TestAnExportStopsWhenTheStoreCannotBeReadOrTheCallIsOver(t *testing.T) {
	ks := filled(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := WriteExport(ctx, ks, &bytes.Buffer{}); err == nil {
		t.Error("a call that was over wrote an export")
	}
	if _, err := WriteExport(context.Background(), broken{ks}, &bytes.Buffer{}); !errors.Is(err, knowledge.ErrUnavailable) {
		t.Errorf("a store whose catalog cannot be read gave %v", err)
	}
}
