package pdftext

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// font says what the codes of a text mean and how wide each is.
type font struct {
	// composite is a font whose codes may be of more than one byte.
	composite bool
	codes     *cmap // what the codes are, for a composite font
	unicode   *cmap // the font's own table of what each code means
	utf16     bool  // the codes are UTF-16 themselves
	simple    [256]string
	wide      map[int]float64
	normal    float64 // the width of what wide does not say
	guess     bool    // no width is known: one is guessed by the letter
	mono      bool
	scale     float64 // from a width to a text unit, 1/1000 but for Type 3
}

// letter is one code of a text: what it says, and how wide it is for a font
// of size 1.
type letter struct {
	text  string
	width float64
	known bool
	space bool // the one-byte code 32, which word spacing widens
}

func utf16Text(units []uint16) string { return string(utf16.Decode(units)) }

func utf16Bytes(b []byte) string {
	if len(b) == 1 {
		return string(rune(b[0]))
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, uint16(b[i])<<8|uint16(b[i+1]))
	}
	return utf16Text(units)
}

func (d *doc) font(v any) *font {
	r, isRef := v.(ref)
	if isRef {
		if f, ok := d.fonts[r]; ok {
			return f
		}
	}
	f := d.readFont(d.dict(v))
	if isRef {
		d.fonts[r] = f
	}
	return f
}

func (d *doc) readFont(t dict) *font {
	f := &font{wide: map[int]float64{}, normal: 1000, scale: 0.001}
	if t == nil {
		f.simple = baseCodes("")
		f.guess = true
		return f
	}
	if s, ok := d.get(t["ToUnicode"]).(*stream); ok {
		f.unicode = d.readCMap(s, 0)
	}
	if d.name(t["Subtype"]) == "Type0" {
		d.readComposite(f, t)
		return f
	}
	base := string(d.name(t["BaseFont"]))
	if at := strings.IndexByte(base, '+'); at == 6 {
		base = base[7:]
	}
	about := d.dict(t["FontDescriptor"])
	enc := d.get(t["Encoding"])
	var named name
	var differences []any
	switch e := enc.(type) {
	case name:
		named = e
	case dict:
		named = d.name(e["BaseEncoding"])
		differences = d.array(e["Differences"])
	}
	flags, _ := d.num(about["Flags"])
	symbolic := int(flags)&4 != 0
	switch {
	case named != "":
	case strings.HasPrefix(base, "Symbol"):
		named = "Symbol"
	case strings.HasPrefix(base, "ZapfDingbats"):
		named = "ZapfDingbats"
	case d.name(t["Subtype"]) == "Type1" && !symbolic:
		named = "StandardEncoding"
	}
	f.simple = baseCodes(named)
	if named == "" || (d.name(t["Subtype"]) == "Type1" && enc == nil) {
		if s, ok := d.get(about["FontFile"]).(*stream); ok {
			d.builtIn(f, s)
		}
	}
	if d.name(t["Subtype"]) == "Type3" {
		f.simple = [256]string{} // a drawing for each code: only its name says what it is
	}
	code := 0
	for _, v := range differences {
		switch v := d.get(v).(type) {
		case float64:
			code = int(v)
		case name:
			if code >= 0 && code < 256 {
				f.simple[code] = glyphText(string(v))
			}
			code++
		}
	}
	start, _ := d.num(t["FirstChar"])
	widths := d.array(t["Widths"])
	for i, w := range widths {
		if n, ok := d.num(w); ok && i < 256 {
			f.wide[int(start)+i] = n
		}
	}
	f.normal, _ = d.num(about["MissingWidth"])
	if len(widths) == 0 {
		f.guess = true
		f.mono = strings.Contains(base, "Courier") || strings.Contains(base, "Mono") || int(flags)&1 != 0
	}
	if d.name(t["Subtype"]) == "Type3" {
		if m := d.array(t["FontMatrix"]); len(m) == 6 {
			if n, ok := d.num(m[0]); ok && n != 0 {
				f.scale = n
			}
		}
	}
	return f
}

var builtInCode = regexp.MustCompile(`dup\s+(\d{1,3})\s*/([^\s/]+)\s+put`)

// builtIn reads the codes an embedded Type 1 font carries in its plain
// part, as the older TeX fonts do.
func (d *doc) builtIn(f *font, s *stream) {
	data, ok := d.decode(s, true)
	if !ok {
		return
	}
	if at := bytes.Index(data, []byte("eexec")); at >= 0 {
		data = data[:at]
	}
	at := bytes.Index(data, []byte("/Encoding"))
	if at < 0 {
		return
	}
	found := builtInCode.FindAllSubmatch(data[at:], 256)
	if len(found) == 0 {
		return
	}
	f.simple = [256]string{}
	for _, m := range found {
		if c, _ := strconv.Atoi(string(m[1])); c < 256 {
			f.simple[c] = glyphText(string(m[2]))
		}
	}
}

func (d *doc) readComposite(f *font, t dict) {
	f.composite = true
	switch e := d.get(t["Encoding"]).(type) {
	case name:
		f.utf16 = strings.Contains(string(e), "UCS2") || strings.Contains(string(e), "UTF16")
	case *stream:
		f.codes = d.readCMap(e, 0)
	}
	var below dict
	if a := d.array(t["DescendantFonts"]); len(a) > 0 {
		below = d.dict(a[0])
	}
	if n, ok := d.num(below["DW"]); ok {
		f.normal = n
	}
	w := d.array(below["W"])
	for i := 0; i+1 < len(w); {
		d.tick()
		from, ok := d.num(w[i])
		if !ok {
			break
		}
		if list := d.array(w[i+1]); list != nil {
			for k, x := range list {
				if n, ok := d.num(x); ok {
					f.wide[int(from)+k] = n
				}
			}
			i += 2
			continue
		}
		if i+2 >= len(w) {
			break
		}
		to, _ := d.num(w[i+1])
		n, _ := d.num(w[i+2])
		for c := int(from); c <= int(to) && c-int(from) < 1<<16; c++ {
			f.wide[c] = n
		}
		i += 3
	}
}

// letters reads a text's codes.
func (f *font) letters(s []byte, each func(letter)) {
	if !f.composite {
		for _, c := range s {
			l := letter{space: c == 32}
			if f.unicode != nil {
				l.text, l.known = f.unicode.text(uint32(c), 1)
			}
			if !l.known {
				l.text = f.simple[c]
				l.known = l.text != ""
			}
			w, ok := f.wide[int(c)]
			switch {
			case ok:
			case f.guess:
				w = guessWidth(l.text, f.mono)
			default:
				w = f.normal
			}
			l.width = w * f.scale
			each(l)
		}
		return
	}
	for len(s) > 0 {
		n := 2
		if f.codes != nil {
			n = f.codes.size(s)
		} else if f.unicode != nil && len(f.unicode.spaces) > 0 && !f.utf16 {
			n = 2
		}
		n = min(n, len(s))
		var c uint32
		for _, b := range s[:n] {
			c = c<<8 | uint32(b)
		}
		l := letter{space: n == 1 && c == 32}
		if f.unicode != nil {
			l.text, l.known = f.unicode.text(c, n)
		}
		if !l.known && f.utf16 {
			l.text, l.known = utf16Bytes(s[:n]), true
		}
		cid := int(c)
		if f.codes != nil {
			if x, ok := f.codes.cid(c, n); ok {
				cid = x
			}
		}
		w, ok := f.wide[cid]
		if !ok {
			w = f.normal
		}
		l.width = w * f.scale
		s = s[n:]
		each(l)
	}
}

// guessWidth is about how wide a letter of a common font is, for the fonts
// a PDF may name and not describe.
func guessWidth(t string, mono bool) float64 {
	if mono {
		return 600
	}
	r, _ := utf8.DecodeRuneInString(t)
	switch {
	case t == "":
		return 500
	case strings.ContainsRune(" .,:;!|'’‘ijltIf/\\[]()-", r):
		return 290
	case strings.ContainsRune("mMW@%", r):
		return 860
	case r >= 'A' && r <= 'Z':
		return 690
	}
	return 540
}

// span is codes from lo to hi, of size bytes each.
type span struct {
	lo, hi uint32
	size   int
	to     []byte   // UTF-16 of the first, counted on from there
	list   [][]byte // or one for each
	cid    int
}

// cmap is a table from codes to letters, or to a font's glyph numbers.
type cmap struct {
	spaces []span
	one    map[uint32][]byte
	ranges []span
	cids   []span
	cidOne map[uint32]int
}

func (m *cmap) text(c uint32, size int) (string, bool) {
	if to, ok := m.one[c]; ok {
		return utf16Bytes(to), true
	}
	for _, r := range m.ranges {
		if c < r.lo || c > r.hi {
			continue
		}
		k := c - r.lo
		if r.list != nil {
			if int(k) < len(r.list) {
				return utf16Bytes(r.list[k]), true
			}
			return "", false
		}
		if len(r.to) == 0 {
			return "", false
		}
		to := bytes.Clone(r.to)
		for i := len(to) - 1; i >= 0 && k > 0; i-- {
			k += uint32(to[i])
			to[i] = byte(k)
			k >>= 8
		}
		return utf16Bytes(to), true
	}
	return "", false
}

func (m *cmap) cid(c uint32, size int) (int, bool) {
	if n, ok := m.cidOne[c]; ok {
		return n, true
	}
	for _, r := range m.cids {
		if c >= r.lo && c <= r.hi && (r.size == size || r.size == 0) {
			return r.cid + int(c-r.lo), true
		}
	}
	return 0, false
}

// size is how many bytes the next code has.
func (m *cmap) size(s []byte) int {
	for n := 1; n <= 4 && n <= len(s); n++ {
		var c uint32
		for _, b := range s[:n] {
			c = c<<8 | uint32(b)
		}
		for _, r := range m.spaces {
			if r.size == n && c >= r.lo && c <= r.hi {
				return n
			}
		}
	}
	return 2
}

func code(v any) (uint32, int, bool) {
	s, ok := v.(str)
	if !ok || len(s) == 0 || len(s) > 4 {
		return 0, 0, false
	}
	var c uint32
	for _, b := range s {
		c = c<<8 | uint32(b)
	}
	return c, len(s), true
}

func (d *doc) readCMap(s *stream, depth int) *cmap {
	m := &cmap{one: map[uint32][]byte{}, cidOne: map[uint32]int{}}
	if depth > 4 {
		return m
	}
	if up, ok := d.get(s.dict["UseCMap"]).(*stream); ok {
		m = d.readCMap(up, depth+1)
	}
	data, ok := d.decode(s, true)
	if !ok {
		return m
	}
	l := &lexer{data: data}
	var args []any
	for {
		d.tick()
		v := l.next(0)
		if _, ok := v.(end); ok {
			return m
		}
		w, ok := v.(word)
		if !ok {
			if len(args) < 1<<17 {
				args = append(args, v)
			}
			continue
		}
		switch w {
		case "begincodespacerange", "beginbfchar", "beginbfrange", "begincidrange", "begincidchar":
			args = args[:0]
			continue
		case "endcodespacerange":
			for i := 0; i+1 < len(args); i += 2 {
				lo, n, ok := code(args[i])
				hi, _, ok2 := code(args[i+1])
				if ok && ok2 {
					m.spaces = append(m.spaces, span{lo: lo, hi: hi, size: n})
				}
			}
		case "endbfchar":
			for i := 0; i+1 < len(args); i += 2 {
				c, _, ok := code(args[i])
				switch to := args[i+1].(type) {
				case str:
					if ok {
						m.one[c] = to
					}
				case name:
					if ok {
						m.one[c] = utf16Of(glyphText(string(to)))
					}
				}
			}
		case "endbfrange":
			for i := 0; i+2 < len(args); i += 3 {
				lo, n, ok := code(args[i])
				hi, _, ok2 := code(args[i+1])
				if !ok || !ok2 || hi < lo {
					continue
				}
				r := span{lo: lo, hi: hi, size: n}
				switch to := args[i+2].(type) {
				case str:
					r.to = to
				case []any:
					r.list = [][]byte{}
					for _, x := range to {
						b, _ := x.(str)
						r.list = append(r.list, b)
					}
				}
				if lo == hi && r.list == nil {
					m.one[lo] = r.to // most tables are these, and a map is quick
					continue
				}
				m.ranges = append(m.ranges, r)
			}
		case "endcidrange":
			for i := 0; i+2 < len(args); i += 3 {
				lo, n, ok := code(args[i])
				hi, _, ok2 := code(args[i+1])
				cid, ok3 := args[i+2].(float64)
				if ok && ok2 && ok3 {
					m.cids = append(m.cids, span{lo: lo, hi: hi, size: n, cid: int(cid)})
				}
			}
		case "endcidchar":
			for i := 0; i+1 < len(args); i += 2 {
				c, _, ok := code(args[i])
				if cid, ok2 := args[i+1].(float64); ok && ok2 {
					m.cidOne[c] = int(cid)
				}
			}
		}
		args = args[:0]
	}
}

func utf16Of(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u>>8), byte(u))
	}
	return out
}
