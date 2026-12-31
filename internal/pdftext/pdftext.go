// Package pdftext reads the words out of a PDF, on the standard library
// alone (P9-07, decision 1127).
//
// It reads the file's objects, its fonts' tables of what each code means,
// and where each letter is put on the page, and lays the words out in
// lines, columns and rows. It draws nothing and reads no picture: a scanned
// page has no words for it to find, and Text.Scanned says so.
//
// A PDF comes from anywhere, so the reader is written for a hostile one:
// every loop, depth and size has a bound, a run stops at its deadline, and
// a panic is an error of this file and of nothing else. What it cannot read
// it leaves out and counts, and a file it mostly cannot read is refused
// with a reason, because half-read words are worse than none.
//
// docs/architecture/pdf-text.md describes it.
package pdftext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrNotPDF is returned for bytes that are not a PDF, or one so broken
	// that no page is found in it.
	ErrNotPDF = errors.New("the PDF is damaged and could not be read")
	// ErrLocked is returned for a PDF that needs a password to open.
	ErrLocked = errors.New("the PDF needs a password to open")
	// ErrNoText is returned for a PDF with no words in it: a scan.
	ErrNoText = errors.New("the PDF holds pictures of pages and no text")
	// ErrUnreadable is returned when the words are there and their fonts do
	// not say which letters they are.
	ErrUnreadable = errors.New("the PDF's fonts do not say which letters they show")
	// ErrTooLong is returned when the time given ran out.
	ErrTooLong = errors.New("the PDF took too long to read")
)

// Limits bound a reading.
type Limits struct {
	// Pages is the most pages read. The rest are left out, and the text
	// says so.
	Pages int
	// Chars is the most characters of text returned.
	Chars int
}

// Bounds no person tunes: they keep a hostile file from filling the
// machine's memory.
const (
	maxDecoded  = 512 << 20 // all streams of one file, decompressed
	maxStream   = 128 << 20 // one stream, decompressed
	maxDepth    = 64        // objects inside objects
	maxForms    = 12        // drawings inside drawings
	maxGlyphs   = 400_000   // letters on one page
	maxPageTree = 200_000   // nodes of the page tree
)

// Text is what was read.
type Text struct {
	// Text is the words, page by page. With more than one page, each
	// starts with a line [page N].
	Text string
	// Pages is how many pages the PDF has, and Read how many were read.
	Pages, Read int
	// Empty is how many of those read held no words.
	Empty int
	// Unknown is how many letters no font could name.
	Unknown int
}

// Read returns the words of a PDF. The error, when there is one, is one of
// the package's, whose text a person can read.
func Read(ctx context.Context, data []byte, l Limits) (t Text, err error) {
	defer func() {
		if r := recover(); r != nil {
			if r == errStop {
				t, err = Text{}, ErrTooLong
				return
			}
			t, err = Text{}, ErrNotPDF
		}
	}()
	at := bytes.Index(data[:min(len(data), 1024)], []byte("%PDF-"))
	if at < 0 {
		return Text{}, ErrNotPDF
	}
	d := &doc{ctx: ctx, data: data[at:]}
	if err := d.open(); err != nil {
		return Text{}, err
	}
	pages := d.pages()
	if len(pages) == 0 && !d.rebuilt {
		d.rebuild()
		pages = d.pages()
	}
	if len(pages) == 0 {
		return Text{}, ErrNotPDF
	}
	t.Pages = len(pages)
	var b strings.Builder
	known, chars := 0, 0
	for i, p := range pages {
		if i >= l.Pages || chars >= l.Chars {
			break
		}
		d.check()
		r := d.page(p)
		known += r.known
		t.Unknown += r.unknown
		t.Read++
		text := strings.TrimSpace(r.text)
		if text == "" {
			t.Empty++
		}
		if len(pages) > 1 {
			if text == "" {
				text = "(no text on this page)"
			}
			text = fmt.Sprintf("[page %d]\n%s", i+1, text)
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
		chars += utf8.RuneCountInString(text)
	}
	if known == 0 && t.Unknown == 0 {
		return t, ErrNoText
	}
	// More than a third unknown reads as noise.
	if t.Unknown*2 > known {
		return t, ErrUnreadable
	}
	if t.Read < t.Pages {
		fmt.Fprintf(&b, "\n\n[%d more pages were not read]", t.Pages-t.Read)
	}
	t.Text = b.String()
	if utf8.RuneCountInString(t.Text) > l.Chars {
		t.Text = string([]rune(t.Text)[:l.Chars])
	}
	return t, nil
}

// joined takes letters printed as one sign apart again, so a word is found
// by the letters a person types.
var joined = strings.NewReplacer("ﬀ", "ff", "ﬁ", "fi", "ﬂ", "fl", "ﬃ", "ffi", "ﬄ", "ffl")

// clean makes one letter's text fit to show: no control characters.
func clean(s string) string {
	if s == "" {
		return s
	}
	ok := true
	for _, r := range s {
		if unicode.IsControl(r) || r == utf8.RuneError || r == '\u00a0' || (r >= 0xFB00 && r <= 0xFB04) {
			ok = false
		}
	}
	if ok {
		return s
	}
	s = joined.Replace(s)
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == '\u00a0':
			return ' '
		case unicode.IsControl(r) || r == utf8.RuneError:
			return -1
		}
		return r
	}, s)
}
