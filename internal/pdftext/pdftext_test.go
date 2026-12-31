package pdftext

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/md5"
	"encoding/ascii85"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

var plenty = Limits{Pages: 100, Chars: 1 << 20}

// file writes a PDF from its objects' bodies, the first being the catalog.
// Every word in these tests is invented.
func file(trailer string, objects ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	var at []int
	for i, o := range objects {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R%s>>\nstartxref\n%d\n%%%%EOF", len(objects)+1, trailer, start)
	return b.Bytes()
}

func packed(dict, body string) string {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte(body))
	w.Close()
	return fmt.Sprintf("<<%s/Filter/FlateDecode/Length %d>>\nstream\n%s\nendstream", dict, z.Len(), z.String())
}

const helvetica = "<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>"

// one is a PDF of one page with this drawing, and font F.
func one(font, drawing string, more ...string) []byte {
	return file("", append([]string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Resources<</Font<</F 4 0 R>>/XObject<</X 6 0 R>>>>/Contents 5 0 R>>",
		font, packed("", drawing),
	}, more...)...)
}

func read(t *testing.T, data []byte) string {
	t.Helper()
	got, err := Read(context.Background(), data, plenty)
	if err != nil {
		t.Fatal(err)
	}
	return got.Text
}

func want(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestWordsLinesAndParagraphs(t *testing.T) {
	want(t, read(t, one(helvetica, `BT /F 12 Tf 72 700 Td 14 TL (The lamp was) Tj T* [(tr)10(immed)-300(by)-300(hand.)] TJ
		0 -40 Td (A new day \(Tuesday\), caf\351.) Tj ET`)),
		"The lamp was\ntrimmed by hand.\n\nA new day (Tuesday), café.")
}

func TestATableKeepsItsRows(t *testing.T) {
	// Drawn column by column, as some statements are.
	var b strings.Builder
	b.WriteString("BT /F 10 Tf ")
	for x, column := range map[int][]string{72: {"Date", "3 Jan", "9 Jan"}, 200: {"What", "Lamp oil", "Rope"}, 420: {"Paid", "148.20", "36.00"}} {
		for i, s := range column {
			fmt.Fprintf(&b, "1 0 0 1 %d %d Tm (%s) Tj ", x, 700-14*i, s)
		}
	}
	want(t, read(t, one(helvetica, b.String()+"ET")), "Date\tWhat\tPaid\n3 Jan\tLamp oil\t148.20\n9 Jan\tRope\t36.00")
}

func TestColumnsOfProseAreReadOneByOne(t *testing.T) {
	left := []string{"The keeper climbed the steps", "before dawn and trimmed the", "lamp by hand as the keepers", "before had always done it", "in every kind of weather"}
	right := []string{"A new bakery opened on Pier", "Street with rye and sourdough", "and a bun the size of a plate", "which was gone by a quarter", "past ten in the morning too"}
	var b strings.Builder
	b.WriteString("BT /F 10 Tf 1 0 0 1 72 740 Tm (One line that goes the whole way across the page above the two of them, and then some more) Tj ")
	for i := range left { // line by line, across both
		fmt.Fprintf(&b, "1 0 0 1 72 %d Tm (%s) Tj 1 0 0 1 320 %d Tm (%s) Tj ", 700-12*i, left[i], 700-12*i, right[i])
	}
	b.WriteString("1 0 0 1 72 600 Tm (Rope) Tj 1 0 0 1 320 600 Tm (36.00) Tj 1 0 0 1 72 588 Tm (Oil) Tj 1 0 0 1 320 588 Tm (9.00) Tj ET")
	want(t, read(t, one(helvetica, b.String())),
		"One line that goes the whole way across the page above the two of them, and then some more\n\n"+
			strings.Join(left, "\n")+"\n\n"+strings.Join(right, "\n")+"\n\nRope\t36.00\nOil\t9.00")
}

func TestAFontsOwnTableOfLetters(t *testing.T) {
	cmap := packed("", `/CIDInit /ProcSet findresource begin begincmap
		1 begincodespacerange <0000> <FFFF> endcodespacerange
		2 beginbfchar <0001> <0066006C> <0005> <D83DDEA2> endbfchar
		2 beginbfrange <0002> <0003> <0061> <0010> <0011> [<006F> <0077>] endbfrange endcmap`)
	want(t, read(t, one("<</Type/Font/Subtype/Type0/BaseFont/ABCDEF+Some/Encoding/Identity-H/ToUnicode 7 0 R/DescendantFonts[<</Type/Font/Subtype/CIDFontType2/DW 500/W[1[600 500]]>>]>>",
		"BT /F 12 Tf 72 700 Td <000100100011> Tj 24 0 Td <000200030005> Tj ET", "null", cmap)), "flow ab🚢")
}

func TestGlyphNames(t *testing.T) {
	font := "<</Type/Font/Subtype/Type1/BaseFont/Odd/FirstChar 1/Widths[500 500 500 500 500 500]/Encoding<</Differences[1/fi/Eacute/uni0142/f_f/a.sc/u1F6A2]>>>>"
	want(t, read(t, one(font, "BT /F 12 Tf 72 700 Td <010203040506> Tj ET")), "fiÉłffa🚢")
	for name, s := range map[string]string{"A": "A", "quoteright": "’", "space": " ", "Zcaron": "Ž", "grave": "`", "g12": "", ".notdef": "", "uniZZZZ": ""} {
		if got := glyphText(name); got != s {
			t.Errorf("%s is %q, want %q", name, got, s)
		}
	}
}

func TestDrawingsInsideAndFields(t *testing.T) {
	data := one(helvetica, "q 1 0 0 1 0 100 cm /X Do Q BT /F 12 Tf 72 700 Td (Below) Tj ET BI /W 1 /H 1 ID (not words) EI",
		packed("/Subtype/Form/Matrix[1 0 0 1 0 0]/Resources<</Font<</F 4 0 R>>>>", "BT /F 12 Tf 72 660 Td (Above) Tj ET /X Do"))
	want(t, read(t, data), "Above\n\nBelow")

	field := packed("/Subtype/Form/BBox[0 0 100 20]/Resources<</Font<</F 4 0 R>>>>", "BT /F 12 Tf 2 5 Td (Test Person) Tj ET")
	data = file("", "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Resources<</Font<</F 4 0 R>>>>>>",
		"<</Type/Page/Contents 5 0 R/Annots[<</Subtype/Widget/Rect[150 695 250 715]/AP<</N 6 0 R>>>>]>>", helvetica,
		packed("", "BT /F 12 Tf 72 700 Td (Name:) Tj ET"), field)
	want(t, read(t, data), "Name:\tTest Person")
}

func TestTurnedText(t *testing.T) {
	want(t, read(t, one(helvetica, "BT /F 12 Tf 0 1 -1 0 300 100 Tm (Up the page) Tj 0 1 -1 0 314 100 Tm (and on) Tj ET")), "Up the page\nand on")
}

func TestLineReadFromTheRight(t *testing.T) {
	want(t, turned("macOS 12 רובע םכסה"), "הסכם עבור macOS 12")
}

func TestPagesAreNumberedAndCut(t *testing.T) {
	data := file("", "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R 4 0 R 3 0 R 7 0 R]/Resources<</Font<</F 5 0 R>>>>>>",
		"<</Type/Page/Contents 6 0 R>>", "<</Type/Page>>", helvetica, packed("", "BT /F 12 Tf 72 700 Td (First) Tj ET"), "<</Type/Page/Contents 8 0 R>>", packed("", "BT /F 12 Tf 72 700 Td (Last) Tj ET"))
	got, err := Read(context.Background(), data, Limits{Pages: 2, Chars: 1000})
	if err != nil || got.Pages != 3 || got.Read != 2 || got.Empty != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	want(t, got.Text, "[page 1]\nFirst\n\n[page 2]\n(no text on this page)\n\n[1 more pages were not read]")
	if got, _ := Read(context.Background(), data, Limits{Pages: 9, Chars: 12}); len(got.Text) > 12 {
		t.Errorf("%d characters came back of 12", len(got.Text))
	}
}

func TestATableOfPlacesThatIsWrong(t *testing.T) {
	good := one(helvetica, "BT /F 12 Tf 72 700 Td (Still here) Tj ET")
	for what, data := range map[string][]byte{
		"no table":     good[:bytes.LastIndex(good, []byte("xref\n0"))],
		"moved":        bytes.Replace(good, []byte("%PDF-1.7\n"), []byte("%PDF-1.7\n% a line put in later\n"), 1),
		"junk before":  append([]byte("HTTP/1.1 200\r\n\r\n"), good...),
		"wrong length": bytes.Replace(good, []byte("/Length "), []byte("/Length 9"), 1),
	} {
		if got, err := Read(context.Background(), data, plenty); err != nil || got.Text != "Still here" {
			t.Errorf("%s: %q %v", what, got.Text, err)
		}
	}
}

// TestPackedObjects reads a file as newer programs write it: the objects in
// a stream, and their places in another, packed row by row.
func TestPackedObjects(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("%PDF-1.5\n")
	inner := []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]>>", "<</Type/Page/Contents 6 0 R/Resources<</Font<</F 4 0 R>>>>>>", helvetica}
	head, body := "", ""
	for i, o := range inner {
		head += fmt.Sprintf("%d %d ", i+1, len(body))
		body += o + " "
	}
	at5 := b.Len()
	fmt.Fprintf(&b, "5 0 obj\n%s\nendobj\n", packed(fmt.Sprintf("/Type/ObjStm/N 4/First %d", len(head)), head+body))
	at6 := b.Len()
	fmt.Fprintf(&b, "6 0 obj\n%s\nendobj\n", packed("", "BT /F 12 Tf 72 700 Td (Packed) Tj ET"))
	at7 := b.Len()
	rows := [][]byte{{0, 0, 0, 0}, {2, 0, 5, 0}, {2, 0, 5, 1}, {2, 0, 5, 2}, {2, 0, 5, 3},
		{1, byte(at5 >> 8), byte(at5), 0}, {1, byte(at6 >> 8), byte(at6), 0}, {1, byte(at7 >> 8), byte(at7), 0}}
	var table []byte
	above := make([]byte, 4)
	for _, r := range rows {
		table = append(table, 2) // each as its difference from the row above
		for i := range r {
			table = append(table, r[i]-above[i])
		}
		above = r
	}
	fmt.Fprintf(&b, "7 0 obj\n%s\nendobj\nstartxref\n%d\n%%%%EOF", packed("/Type/XRef/Size 8/W[1 2 1]/Root 1 0 R/DecodeParms<</Predictor 12/Columns 4>>", string(table)), at7)
	want(t, read(t, b.Bytes()), "Packed")
	// And with its table of places cut off.
	want(t, read(t, b.Bytes()[:b.Len()-20]), "Packed")
}

func TestOtherPackings(t *testing.T) {
	d := &doc{ctx: context.Background()}
	var a bytes.Buffer
	w := ascii85.NewEncoder(&a)
	w.Write([]byte("the harbour"))
	w.Close()
	for what, s := range map[string]*stream{
		"ascii85": {dict: dict{"Filter": name("ASCII85Decode")}, raw: []byte(a.String() + "~>")},
		"hex":     {dict: dict{"Filter": []any{name("AHx")}}, raw: []byte(hex.EncodeToString([]byte("the harbour")) + ">")},
		"run":     {dict: dict{"Filter": name("RL")}, raw: append([]byte{10}, "the harbour\x80"...)},
	} {
		if got, ok := d.decode(s, false); !ok || string(got) != "the harbour" {
			t.Errorf("%s: %q %v", what, got, ok)
		}
	}
	// The example of the PDF format's own description.
	got, ok := d.unlzw([]byte{0x80, 0x0B, 0x60, 0x50, 0x22, 0x0C, 0x0C, 0x85, 0x01}, 1)
	if !ok || !bytes.Equal(got, []byte{45, 45, 45, 45, 45, 65, 45, 45, 45, 66}) {
		t.Errorf("lzw: %v %v", got, ok)
	}
	if _, ok := d.decode(&stream{dict: dict{"Filter": name("DCTDecode")}}, false); ok {
		t.Error("a photo was read as text")
	}
}

// TestALockWithNoPassword reads a file locked as many statements are, and
// refuses one whose lock has a password.
func TestALockWithNoPassword(t *testing.T) {
	lock := func(password string) []byte {
		o, id, perms := strings.Repeat("o", 32), "0123456789abcdef", []byte{0xFC, 0xFF, 0xFF, 0xFF}
		pw := append([]byte(password), pad...)[:32]
		sum := md5.Sum(bytes.Join([][]byte{pw, []byte(o), perms, []byte(id)}, nil))
		key := sum[:]
		for i := 0; i < 50; i++ {
			s := md5.Sum(key)
			key = s[:]
		}
		u5 := md5.Sum(append(bytes.Clone(pad), id...))
		u := u5[:]
		for i := 0; i < 20; i++ {
			k := bytes.Clone(key)
			for j := range k {
				k[j] ^= byte(i)
			}
			rc(k, u)
		}
		k := md5.Sum(append(bytes.Clone(key), 5, 0, 0, 0, 0))
		body := []byte("BT /F 12 Tf 72 700 Td (Unlocked) Tj ET")
		rc(k[:], body)
		return file(fmt.Sprintf("/Encrypt<</Filter/Standard/V 2/R 3/Length 128/P -4/O<%x>/U<%x%032x>>>/ID[<%x><%x>]", o, u, 0, id, id),
			"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]>>", "<</Type/Page/Contents 5 0 R/Resources<</Font<</F 4 0 R>>>>>>", helvetica,
			fmt.Sprintf("<</Length %d>>\nstream\n%s\nendstream", len(body), body))
	}
	want(t, read(t, lock("")), "Unlocked")
	if _, err := Read(context.Background(), lock("lamp"), plenty); !errors.Is(err, ErrLocked) {
		t.Errorf("a file with a password gave %v", err)
	}
}

func TestWhatCannotBeRead(t *testing.T) {
	picture := one(helvetica, "q 612 0 0 792 0 0 cm /X Do Q", "<</Subtype/Image/Filter/DCTDecode/Length 3>>\nstream\nabc\nendstream")
	secret := one("<</Type/Font/Subtype/Type0/BaseFont/Odd/Encoding/Identity-H>>", "BT /F 12 Tf 72 700 Td <000100020003> Tj ET")
	for what, c := range map[string]struct {
		data []byte
		want error
	}{
		"a scan": {picture, ErrNoText}, "no letters": {secret, ErrUnreadable},
		"not one": {[]byte("Dear all,"), ErrNotPDF}, "nothing": {nil, ErrNotPDF}, "only its start": {[]byte("%PDF-1.4\n"), ErrNotPDF},
	} {
		if _, err := Read(context.Background(), c.data, plenty); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", what, err, c.want)
		}
	}
}

// TestHostileFiles: loops, depths and bombs end, and soon.
func TestHostileFiles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	start := time.Now()
	bomb := func() string {
		body := strings.Repeat("BT ", 40<<20/3)
		return packed("", body)
	}()
	for what, data := range map[string][]byte{
		"pages in a loop":       file("", "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[2 0 R 2 0 R]>>"),
		"an object is itself":   file("", "<</Type/Catalog/Pages 2 0 R>>", "2 0 R"),
		"deep":                  file("", "<</Type/Catalog/Pages "+strings.Repeat("[", 1<<20)+">>"),
		"a length of itself":    file("", "<</Type/Catalog/Pages 2 0 R>>", "<</Length 2 0 R>>\nstream\nx\nendstream"),
		"a drawing in itself":   one(helvetica, "/X Do", packed("/Subtype/Form", strings.Repeat("/X Do ", 3))),
		"a pack in itself":      file("", "<</Type/Catalog/Pages 2 0 R>>", packed("/Type/ObjStm/N 1/First 4", "2 0 <<>>")),
		"a big page":            one(helvetica, "BT", bomb),
		"a table with no end":   []byte("%PDF-1.4\nxref\n0 999999999\ntrailer<</Prev 9>>\nstartxref\n9\n"),
		"many bytes of nothing": append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("1 0 obj "), 1<<17)...),
	} {
		at := time.Now()
		if got, err := Read(ctx, data, plenty); err == nil && len(got.Text) > 1000 {
			t.Errorf("%s gave %d characters", what, len(got.Text))
		}
		if d := time.Since(at); d > 5*time.Second {
			t.Errorf("%s took %v", what, d)
		}
	}
	if ctx.Err() != nil {
		t.Errorf("they took %v", time.Since(start))
	}
}

func TestTheTimeGivenIsKept(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Read(ctx, one(helvetica, strings.Repeat("BT (a) Tj ET ", 9999)), plenty); !errors.Is(err, ErrTooLong) {
		t.Errorf("%v", err)
	}
}

// TestBrokenFilesNeverPanic changes bytes of good files at random.
func TestBrokenFilesNeverPanic(t *testing.T) {
	good := [][]byte{
		one(helvetica, `BT /F 12 Tf 72 700 Td 14 TL (The lamp) Tj T* [(tr)10(im)] TJ ET /X Do`, packed("/Subtype/Form", "BT /F 1 Tf (x) Tj ET")),
		bytes.Replace(one(helvetica, "BT /F 12 Tf (a) Tj ET"), []byte("/Filter/FlateDecode"), []byte("/Filter/LZWDecode"), 1),
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for i := 0; i < 4000; i++ {
		b := bytes.Clone(good[i%len(good)])
		for k := 0; k < 1+rnd.IntN(6); k++ {
			b[rnd.IntN(len(b))] = byte(rnd.IntN(256))
		}
		Read(ctx, b, plenty)
	}
	if ctx.Err() != nil {
		t.Error("the broken files took more than 20 seconds")
	}
}
