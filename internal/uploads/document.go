package uploads

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"keystone/internal/pdftext"
)

// DocumentLimits bound the reading of a document's text (P9-07).
type DocumentLimits struct {
	// Pages is the most pages read (uploads.document_max_pages).
	Pages int
	// Time is the longest one may take (uploads.document_read_time).
	Time time.Duration
}

// The install settings ReadDocumentLimits reads.
const (
	SettingDocumentMaxPages = "uploads.document_max_pages"
	SettingDocumentReadTime = "uploads.document_read_time"
)

// maxDocumentChars is the most text kept of one document: some three
// thousand full pages. It keeps the database in bounds, and is not a limit
// a person tunes: how much goes into a call is uploads.text_max_chars.
const maxDocumentChars = 8 << 20

// ReadDocumentLimits reads the limits from wherever setting values are kept.
func ReadDocumentLimits(get func(key string) (string, bool)) (DocumentLimits, error) {
	pages, ok := get(SettingDocumentMaxPages)
	wait, ok2 := get(SettingDocumentReadTime)
	if !ok || !ok2 {
		return DocumentLimits{}, fmt.Errorf("the %s or the %s setting is missing", SettingDocumentMaxPages, SettingDocumentReadTime)
	}
	var l DocumentLimits
	var err error
	if l.Pages, err = strconv.Atoi(strings.TrimSpace(pages)); err != nil || l.Pages < 1 {
		return DocumentLimits{}, fmt.Errorf("%s must be a number of 1 or more", SettingDocumentMaxPages)
	}
	if l.Time, err = time.ParseDuration(strings.TrimSpace(wait)); err != nil || l.Time <= 0 {
		return DocumentLimits{}, fmt.Errorf("%s must be a time such as 30s", SettingDocumentReadTime)
	}
	return l, nil
}

// IsPDF reports whether data is a PDF by its first bytes.
func IsPDF(data []byte) bool { return bytes.HasPrefix(data, []byte("%PDF-")) }

// ReadDocument returns the text of a document, or why there is none, in
// words a person can read.
func ReadDocument(ctx context.Context, data []byte, l DocumentLimits) (text, unread string) {
	ctx, cancel := context.WithTimeout(ctx, l.Time)
	defer cancel()
	t, err := pdftext.Read(ctx, data, pdftext.Limits{Pages: l.Pages, Chars: maxDocumentChars})
	if err != nil {
		return "", err.Error()
	}
	return t.Text, ""
}
