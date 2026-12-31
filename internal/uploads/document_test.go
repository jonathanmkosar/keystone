package uploads

import (
	"strings"
	"testing"
	"time"

	"keystone/internal/pdftext/pdftest"
	"keystone/internal/seam"
)

var docLimits = DocumentLimits{Pages: 10, Time: 10 * time.Second}

// A PDF goes whole to a model that takes files, and as its text to any
// other. One with no text is withheld, and the person is told why.
func TestAPDFsTextGoesToAModelThatTakesNoFiles(t *testing.T) {
	_, s, _ := stores(t)
	chatID := newChat(t, s)
	o := testOptions()
	o.Documents = docLimits
	keep := func(name string, data []byte) Upload {
		up, _, err := Add(bg, s, o, chatID, name, data)
		if err != nil {
			t.Fatal(err)
		}
		return up
	}
	ferry, scan := keep("ferry.pdf", pdftest.Page("The ferry leaves at nine.")), keep("scan.pdf", pdftest.Scan())
	if ferry.Kind != KindDocument || ferry.Text() != "The ferry leaves at nine." || ferry.Chars != 25 || ferry.Unread != "" {
		t.Errorf("kept as %+v %q", ferry, ferry.Text())
	}
	if scan.Text() != "" || !strings.Contains(scan.Unread, "pictures of pages") {
		t.Errorf("the scan was kept as %+v", scan)
	}
	branch := []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{BlockOf(ferry), BlockOf(scan)}}}
	src := ChatSource(bg, s, chatID, docLimits)

	whole := Prepare(branch, 0, Route{Files: true}, testWords, src)
	for _, b := range whole.Messages[0].Blocks {
		if b.Type != seam.BlockFile || len(b.Data) == 0 {
			t.Errorf("a model that takes files was given %+v", b)
		}
	}
	read := Prepare(branch, 0, Route{}, testWords, src)
	if len(read.Attached) != 1 || read.Attached[0].Text != "File ferry.pdf:\n\nThe ferry leaves at nine." || read.Messages[0].Blocks[0].Text != "[file ferry.pdf attached]" {
		t.Errorf("a model that takes none was given %+v and %+v", read.Attached, read.Messages[0].Blocks[0])
	}
	w := read.Call.Withheld()
	if len(w) != 1 || w[0].Name != "scan.pdf" || !strings.Contains(withheldText(w[0]), "pictures of pages and no text") {
		t.Errorf("withheld: %+v", w)
	}
}

// A PDF kept before Keystone read them is read when a call first wants it.
func TestAnOlderPDFIsReadWhenItIsWanted(t *testing.T) {
	_, s, _ := stores(t)
	chatID := newChat(t, s)
	o := testOptions()
	o.Documents = docLimits
	up, _, err := Add(bg, s, o, chatID, "old.pdf", pdftest.Page("The lamp is out."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec("UPDATE uploads SET text = '', text_read = 0"); err != nil {
		t.Fatal(err)
	}
	branch := []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{BlockOf(up)}}}
	if out := Prepare(branch, 0, Route{}, testWords, ChatSource(bg, s, chatID, DocumentLimits{})); len(out.Attached) != 0 {
		t.Error("it was read with no time to")
	}
	if out := Prepare(branch, 0, Route{}, testWords, ChatSource(bg, s, chatID, docLimits)); len(out.Attached) != 1 {
		t.Errorf("it was not read: %+v", out.Call)
	}
	if kept, _ := Get(bg, s, chatID, up.ID); kept.Text() != "The lamp is out." || !kept.read {
		t.Errorf("what was read was not kept: %+v", kept)
	}
}
