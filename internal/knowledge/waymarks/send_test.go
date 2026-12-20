package waymarks

import (
	"errors"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/tenant"
)

// A whole text goes to Waymarks as a source, unchanged, under the intake
// token (P12-01). real_more_test.go runs the same against a real Waymarks.
func TestADocumentIsSentAsASource(t *testing.T) {
	f := newFake(t)
	ts := setUp(t, f, readerToken, intakeToken)
	f.received()
	documentsAreSent(t, ts)
	for _, c := range f.received() {
		want := "reader"
		if c.method == "POST" {
			want = "intake"
		}
		if c.role != want {
			t.Errorf("%s %s went out as %q, want the %s", c.method, c.path, c.role, want)
		}
	}

	// Without the intake token there is nothing to send with.
	if _, err := OpenIntake(bg, setUp(t, f, readerToken)); !errors.Is(err, knowledge.ErrUnavailable) {
		t.Errorf("OpenIntake with no intake token: error %v, want ErrUnavailable", err)
	}
}

func documentsAreSent(t *testing.T, ts *tenant.Store) {
	t.Helper()
	in, err := OpenIntake(bg, ts)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	if in.Address() == "" {
		t.Error("the intake has no address")
	}
	const text = "# Raised beds\n\nThe raised beds get tomatoes and basil.\n\n- north bed: tomatoes\n- south bed: basil\n"
	doc := Document{Space: "home", Name: "garden/beds.md", Origin: "an invented store, the page home/garden/beds", Dated: "2026-02-14", Text: text}
	id, label, err := in.Send(bg, doc)
	if err != nil || id == "" || label != knowledge.LabelNormal {
		t.Fatalf("Send: id %q, label %q, error %v", id, label, err)
	}
	s := openStore(t, ts)
	got, err := s.ReadSource(bg, id)
	if err != nil || got.Text != text || got.Name != doc.Name || got.Origin != doc.Origin || got.Dated != doc.Dated || got.Space != "home" {
		t.Errorf("the source reads back as %+v, error %v; the text must be as it was sent", got, err)
	}
	spaces, err := in.Spaces(bg)
	if err != nil || spaces["home"] != knowledge.LabelNormal {
		t.Errorf("Spaces: %v, error %v, want home as a normal space", spaces, err)
	}

	// A corrected text replaces the first, once.
	doc.Text, doc.Replaces = text+"\nThe south bed moved to the fence.\n", id
	second, _, err := in.Send(bg, doc)
	if err != nil || second == "" || second == id {
		t.Fatalf("Send of a replacement: id %q, error %v", second, err)
	}
	if got, err := s.ReadSource(bg, second); err != nil || got.Text != doc.Text {
		t.Errorf("the replacement reads back as %+v, error %v", got, err)
	}
	if _, _, err := in.Send(bg, doc); !errors.Is(err, knowledge.ErrInvalid) {
		t.Errorf("replacing a source a second time: error %v, want ErrInvalid", err)
	}
	doc.Replaces = "99999"
	if _, _, err := in.Send(bg, doc); !errors.Is(err, knowledge.ErrNotFound) {
		t.Errorf("replacing a source that is not there: error %v, want ErrNotFound", err)
	}
	doc.Replaces, doc.Space = second, "elsewhere"
	if _, _, err := in.Send(bg, doc); !errors.Is(err, knowledge.ErrInvalid) {
		t.Errorf("replacing a source from another space: error %v, want ErrInvalid", err)
	}

	for name, bad := range map[string]Document{
		"no space":               {Name: "a.md", Text: "words"},
		"no name":                {Space: "home", Text: "words"},
		"no text":                {Space: "home", Name: "a.md", Text: " \n"},
		"a replaced id of p":     {Space: "home", Name: "a.md", Text: "words", Replaces: "s12"},
		"a space it cannot name": {Space: "Home Notes", Name: "a.md", Text: "words"},
	} {
		if _, _, err := in.Send(bg, bad); !errors.Is(err, knowledge.ErrInvalid) {
			t.Errorf("Send with %s: error %v, want ErrInvalid", name, err)
		}
	}
}
