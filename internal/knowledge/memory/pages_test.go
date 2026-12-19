package memory

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
)

// Every person, place and fact in these tests is invented.

func limits() Limits {
	return Limits{PageMaxChars: 2000, TitleMaxChars: 60, ImportMaxPages: 12, Capitals: []string{"API", "iOS"}}
}

// export zips files as another assistant's memory export is: one folder
// around everything, each page with its name and description up front.
func export(t *testing.T, files map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, text := range files {
		w, err := zw.Create(name)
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
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func page(name, description, body string) string {
	return "---\nname: \"" + name + "\"\ndescription: \"" + description + "\"\n---\n\n" + body + "\n"
}

func anExport() map[string]string {
	return map[string]string{
		"memory-2026-03-10/profile.md":                          page("profile", "Who Robin is: the workshop, the family, the town", "- Runs a joinery workshop\n- Lives by the harbour"),
		"memory-2026-03-10/topics/bee-keeping.md":               page("bee-keeping", "Robin's two hives and what they need", "- Keeps two hives\n- Feeds syrup in October"),
		"memory-2026-03-10/areas/workshop-api.md":               page("workshop-api", "The order API \\\"Plane\\\" the workshop uses", "## Calls\n\n- Orders are read by day"),
		"memory-2026-03-10/people/dana-whitlow.md":              page("dana-whitlow", "- Neighbour who shares the school run", "- Has a daughter, Wren"),
		"memory-2026-03-10/projects/Boat Shed/overview.md":      page("overview", "The boat shed rebuild: what, who and when", "- Roof first, then the doors"),
		"memory-2026-03-10/projects/Boat Shed/people/marek.md":  page("marek", "Roofer on the boat shed", "- Comes on Fridays"),
		"memory-2026-03-10/projects/Boat Shed/ios_app-notes.md": "No front matter here.\n\n- A note about the phone app",
		"memory-2026-03-10/recipes/rye.md":                      page("Saturday Rye", "The loaf Robin bakes", "- 70 percent rye"),
		"memory-2026-03-10/README.txt":                          "Exported for Robin.",
		"memory-2026-03-10/.DS_Store":                           "x",
		"memory-2026-03-10/topics/empty.md":                     "---\nname: \"empty\"\n---\n",
	}
}

func TestAnExportIsReadAsPagesPlacedByItsFolders(t *testing.T) {
	pages, skipped, err := ReadExport(export(t, anExport()), limits())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ExportPage{}
	for _, p := range pages {
		got[p.File] = p
	}
	for file, want := range map[string]ExportPage{
		"profile.md":                          {Space: "you", Path: "profile", Title: "Profile", Kind: "you", Body: "Who Robin is: the workshop, the family, the town\n\n- Runs a joinery workshop\n- Lives by the harbour"},
		"topics/bee-keeping.md":               {Space: "topics", Path: "bee-keeping", Title: "Bee Keeping", Kind: "topic", Body: "Robin's two hives and what they need\n\n- Keeps two hives\n- Feeds syrup in October"},
		"areas/workshop-api.md":               {Space: "areas", Path: "workshop-api", Title: "Workshop API", Kind: "area", Body: "The order API \"Plane\" the workshop uses\n\n## Calls\n\n- Orders are read by day"},
		"people/dana-whitlow.md":              {Space: "people", Path: "dana-whitlow", Title: "Dana Whitlow", Kind: "person", Body: "Neighbour who shares the school run\n\n- Has a daughter, Wren"},
		"projects/Boat Shed/overview.md":      {Space: "Boat Shed", Path: "overview", Title: "Overview", Kind: "project", Body: "The boat shed rebuild: what, who and when\n\n- Roof first, then the doors"},
		"projects/Boat Shed/people/marek.md":  {Space: "Boat Shed", Path: "people/marek", Title: "Marek", Kind: "person", Body: "Roofer on the boat shed\n\n- Comes on Fridays"},
		"projects/Boat Shed/ios_app-notes.md": {Space: "Boat Shed", Path: "ios_app-notes", Title: "iOS App Notes", Kind: "project", Body: "No front matter here.\n\n- A note about the phone app"},
		"recipes/rye.md":                      {Space: "recipes", Path: "rye", Title: "Saturday Rye", Kind: "", Body: "The loaf Robin bakes\n\n- 70 percent rye"},
	} {
		want.File = file
		if got[file] != want {
			t.Errorf("%s was read as\n%+v, want\n%+v", file, got[file], want)
		}
	}
	if len(pages) != 8 {
		t.Errorf("%d pages were read", len(pages))
	}
	if len(skipped) != 2 || skipped[0] != (Skipped{File: "README.txt", Why: "not a Markdown file"}) || skipped[1].File != "topics/empty.md" || skipped[1].Why != "a page needs some words" {
		t.Errorf("skipped: %+v", skipped)
	}
	// Each page's opening line is what a list shows under its title.
	if lead := knowledge.Lead(got["areas/workshop-api.md"].Body); lead != `The order API "Plane" the workshop uses` {
		t.Errorf("the opening line is %q", lead)
	}
}

func TestAnExportThatCannotBeTrustedOrIsTooLargeIsRefused(t *testing.T) {
	many := map[string]string{}
	for _, n := range strings.Fields("a b c d e f g h i j k l m") {
		many["topics/"+n+".md"] = page(n, "A page", "- One line")
	}
	long := page("long", "A long page", strings.Repeat("- words and more words\n", 200))
	for name, tc := range map[string]struct {
		files map[string]string
		want  error
	}{
		"a file that climbs out": {map[string]string{"../../etc/notes.md": page("notes", "x", "- y")}, knowledge.ErrInvalid},
		"no file":                {map[string]string{}, knowledge.ErrInvalid},
		"no Markdown":            {map[string]string{"notes.txt": "x"}, knowledge.ErrInvalid},
		"too many pages":         {many, ErrTooLarge},
	} {
		if _, _, err := ReadExport(export(t, tc.files), limits()); !errors.Is(err, tc.want) {
			t.Errorf("%s: error %v, want %v", name, err, tc.want)
		}
	}
	// One page too long is skipped, and the rest are read.
	pages, skipped, err := ReadExport(export(t, map[string]string{"topics/long.md": long, "topics/short.md": page("short", "A short page", "- One line")}), limits())
	if err != nil || len(pages) != 1 || pages[0].Path != "short" || len(skipped) != 1 || !strings.Contains(skipped[0].Why, "the longest is 2000") {
		t.Fatalf("pages %+v, skipped %+v, error %v", pages, skipped, err)
	}
	// Two files that land in one place: the first is kept.
	pages, skipped, err = ReadExport(export(t, map[string]string{"topics/tea.md": page("tea", "Tea", "- Green"), "Topics/tea.md": page("tea", "Tea again", "- Black")}), limits())
	if err != nil || len(pages) != 1 || len(skipped) != 1 || !strings.Contains(skipped[0].Why, "lands where") {
		t.Fatalf("pages %+v, skipped %+v, error %v", pages, skipped, err)
	}
}

func TestAnExportIsBroughtInOnceHoweverOftenItIsSent(t *testing.T) {
	s := store(t)
	ks := seed(t, s)
	ctx := context.Background()
	pages, skipped, err := ReadExport(export(t, anExport()), limits())
	if err != nil {
		t.Fatal(err)
	}
	got, err := Import(ctx, ks, pages, skipped)
	if err != nil {
		t.Fatal(err)
	}
	if got.Added != 8 || got.Changed != 0 || got.Same != 0 || len(got.Skipped) != 2 || strings.Join(got.Spaces, ",") != "Boat Shed,areas,people,recipes,topics,you" {
		t.Fatalf("the first import: %+v", got)
	}
	var bees knowledge.Entry
	entries, err := ks.Catalog(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Space == "topics" && e.Path == "bee-keeping" {
			bees = e
		}
	}
	if bees.Title != "Bee Keeping" || bees.Kind != "topic" || bees.Summary != "Robin's two hives and what they need" || bees.Updated == "" || bees.Label.Sensitive() {
		t.Fatalf("the catalog lists the page as %+v", bees)
	}
	if hits, err := ks.Search(ctx, knowledge.Query{Text: "syrup"}); err != nil || len(hits) == 0 || hits[0].ID != bees.ID {
		t.Fatalf("a search for the page's words gave %+v, %v", hits, err)
	}

	// Again, with one page changed: one changes, and it keeps its id.
	files := anExport()
	files["memory-2026-03-10/topics/bee-keeping.md"] = page("bee-keeping", "Robin's three hives and what they need", "- Keeps three hives")
	pages, skipped, _ = ReadExport(export(t, files), limits())
	got, err = Import(ctx, ks, pages, skipped)
	if err != nil || got.Added != 0 || got.Changed != 1 || got.Same != 7 {
		t.Fatalf("the second import: %+v, %v", got, err)
	}
	after, err := ks.ReadPage(ctx, bees.ID)
	if err != nil || after.Body != "Robin's three hives and what they need\n\n- Keeps three hives" {
		t.Fatalf("the changed page reads as %+v, %v", after, err)
	}

	// A store that takes no page of a person's own takes no export.
	if _, err := Import(ctx, knowledge.Store(readOnly{ks}), pages, nil); !errors.Is(err, knowledge.ErrNotSupported) {
		t.Fatalf("a store with no WritePage took an export: %v", err)
	}
}

// readOnly is a store that takes no page.
type readOnly struct{ knowledge.Store }

func (r readOnly) Capabilities() knowledge.Capabilities {
	c := r.Store.Capabilities()
	c.WritePage = false
	return c
}

func TestAPageOfThePersonsOwnIsWrittenChangedAndKeptInBounds(t *testing.T) {
	s := store(t)
	ks := seed(t, s)
	ctx := context.Background()
	lim := limits()

	made, err := NewPage(ctx, ks, "topics", KindTopic, Draft{Title: "  The   Kettle ", Summary: "How the kettle\nis kept", Body: "- Descale it monthly\r\n- The whistle is spare"}, lim)
	if err != nil {
		t.Fatal(err)
	}
	if made.Space != "topics" || made.Path != "the-kettle" || made.Title != "The Kettle" || made.Kind != "topic" || made.Body != "How the kettle is kept\n\n- Descale it monthly\n- The whistle is spare" {
		t.Fatalf("the new page is %+v", made)
	}
	if _, err := NewPage(ctx, ks, "topics", KindTopic, Draft{Title: "the kettle!", Body: "- Another"}, lim); !errors.Is(err, ErrTaken) {
		t.Fatalf("a second page of the same title: %v", err)
	}

	changed, err := ChangePage(ctx, ks, made.ID, Draft{Title: "The Kettle and the Pot", Summary: "", Body: "- Both went to the charity shop"}, lim)
	if err != nil {
		t.Fatal(err)
	}
	if changed.ID != made.ID || changed.Path != "the-kettle" || changed.Kind != "topic" || changed.Title != "The Kettle and the Pot" || changed.Body != "- Both went to the charity shop" || changed.Revision == made.Revision {
		t.Fatalf("the changed page is %+v", changed)
	}
	if _, err := ChangePage(ctx, ks, "page-does-not-exist", Draft{Title: "x", Body: "y"}, lim); !errors.Is(err, knowledge.ErrNotFound) {
		t.Fatalf("changing a page that is not there: %v", err)
	}

	for name, tc := range map[string]struct {
		d    Draft
		want error
	}{
		"no title":                {Draft{Body: "- words"}, knowledge.ErrInvalid},
		"no words":                {Draft{Title: "Empty"}, knowledge.ErrInvalid},
		"a title of marks":        {Draft{Title: "!!!", Body: "- words"}, knowledge.ErrInvalid},
		"a long title":            {Draft{Title: strings.Repeat("long ", 20), Body: "- words"}, ErrTooLarge},
		"a long page":             {Draft{Title: "Long", Body: strings.Repeat("words ", 400)}, ErrTooLarge},
		"an opening heading":      {Draft{Title: "Heading", Summary: "# Not a line", Body: "- words"}, knowledge.ErrInvalid},
		"a body that is not text": {Draft{Title: "Bytes", Body: "a\x00b"}, knowledge.ErrInvalid},
	} {
		if _, err := NewPage(ctx, ks, "topics", KindTopic, tc.d, lim); !errors.Is(err, tc.want) {
			t.Errorf("%s: error %v, want %v", name, err, tc.want)
		}
	}
	if _, err := NewPage(ctx, readOnly{ks}, "topics", KindTopic, Draft{Title: "Tea", Body: "- Green"}, lim); !errors.Is(err, knowledge.ErrNotSupported) {
		t.Fatalf("a store with no WritePage took a page: %v", err)
	}
	_ = builtin.Name
}

func TestAPagesOpeningLineIsItsFirstPlainParagraph(t *testing.T) {
	for body, want := range map[string][2]string{
		"What it is.\n\n- one\n- two":          {"What it is.", "- one\n- two"},
		"Two lines\nof words.\n\nThen more.":   {"Two lines of words.", "Then more."},
		"\n\n  Indented words.\n- then a list": {"Indented words.", "- then a list"},
		"- a list first\n\nWords after.":       {"", "- a list first\n\nWords after."},
		"# A heading\n\nWords.":                {"", "# A heading\n\nWords."},
		"1. numbered":                          {"", "1. numbered"},
		"1984 was a year.":                     {"1984 was a year.", ""},
		"-5 degrees at dawn.":                  {"-5 degrees at dawn.", ""},
		"| a | b |":                            {"", "| a | b |"},
		"":                                     {"", ""},
		"Only words.":                          {"Only words.", ""},
	} {
		lead, rest := knowledge.SplitLead(body)
		if lead != want[0] || rest != want[1] {
			t.Errorf("SplitLead(%q) = %q, %q; want %q, %q", body, lead, rest, want[0], want[1])
		}
		if lead != "" && knowledge.JoinLead(lead, rest) == "" {
			t.Errorf("JoinLead lost %q", body)
		}
	}
	if got := Slug("  The Kettle & the Pot (2nd)! "); got != "the-kettle-the-pot-2nd" {
		t.Errorf("Slug: %q", got)
	}
}
