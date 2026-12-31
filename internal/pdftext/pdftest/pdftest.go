// Package pdftest makes small PDFs of invented words, for tests.
package pdftest

import (
	"bytes"
	"fmt"
	"strings"
)

// Page returns a PDF of one page with these lines.
func Page(lines ...string) []byte {
	var draw strings.Builder
	draw.WriteString("BT /F 12 Tf 72 720 Td 14 TL ")
	for _, l := range lines {
		l = strings.NewReplacer(`\`, `\\`, "(", `\(`, ")", `\)`).Replace(l)
		fmt.Fprintf(&draw, "(%s) Tj T* ", l)
	}
	draw.WriteString("ET")
	return file(draw.String())
}

// Scan returns a PDF whose one page is a picture, with no words.
func Scan() []byte { return file("q 612 0 0 792 0 0 cm Q") }

func file(draw string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n% invented test document\n")
	var at []int
	for i, o := range []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Resources<</Font<</F 4 0 R>>>>/Contents 5 0 R>>",
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>",
		fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(draw), draw),
	} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	start := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<</Size 6/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", start)
	return b.Bytes()
}
