package pdftext

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How far apart things are, in the size of the letters. They were settled
// on PDFs made by several programs (docs/architecture/pdf-text.md).
const (
	wordGap = 0.16 // from here on, a gap is a space between words
	cellGap = 1.4  // from here on, a gap parts two cells or columns
	lineOff = 0.45 // within this, two letters are on one line
	paraGap = 1.55 // times the usual step between lines, a gap parts paragraphs
)

// Columns of prose: a gap down the page parts two when each side has this
// many lines, of about this many letters.
const (
	columnLines = 4
	columnChars = 18
)

// piece is letters that follow one another on a line with no wide gap.
type piece struct {
	b            strings.Builder
	x0, x1, y    float64
	size         float64
	chars        int
	lastX, lastY float64
	last         string
}

// layout writes a page's letters as lines of text.
func layout(glyphs []glyph, turn int) string {
	// The way most letters read is the page's; the rest, such as a note up
	// the margin, comes after.
	var count [4]int
	for _, g := range glyphs {
		count[g.quarter]++
	}
	order := []int{0, 1, 2, 3}
	sort.SliceStable(order, func(i, j int) bool { return count[order[i]] > count[order[j]] })
	var out []string
	for _, q := range order {
		if count[q] == 0 {
			continue
		}
		if t := region(pieces(glyphs, q), 0); strings.TrimSpace(t) != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n\n")
}

// pieces joins the letters that read one way, turned so they read across.
func pieces(glyphs []glyph, quarter int) []*piece {
	var out []*piece
	var p *piece
	for _, g := range glyphs {
		if g.quarter != quarter {
			continue
		}
		x, y, ex, ey := g.x, g.y, g.ex, g.ey
		switch quarter {
		case 1:
			x, y, ex, ey = y, -x, ey, -ex
		case 2:
			x, y, ex, ey = -x, -y, -ex, -ey
		case 3:
			x, y, ex, ey = -y, x, -ey, ex
		}
		if p != nil {
			gap := x - p.x1
			size := max(p.size, g.size)
			if g.text == p.last && math.Abs(x-p.lastX) < 0.1*size && math.Abs(y-p.lastY) < 0.1*size {
				continue // drawn twice, to look bold
			}
			if math.Abs(y-p.y) < 0.2*size && gap > -0.5*size && gap < cellGap*size {
				if gap > wordGap*size && p.last != " " && g.text != " " {
					p.b.WriteByte(' ')
				}
				p.add(g, x, y, ex)
				continue
			}
		}
		if g.text == " " { // a space starts nothing
			continue
		}
		p = &piece{x0: x, x1: x, y: y, size: g.size}
		out = append(out, p)
		p.add(g, x, y, ex)
	}
	return out
}

func (p *piece) add(g glyph, x, y, ex float64) {
	p.b.WriteString(g.text)
	p.chars += utf8.RuneCountInString(g.text)
	p.last, p.lastX, p.lastY = g.text, x, y
	if g.text != " " || ex < p.x1+cellGap*p.size {
		p.x1 = max(p.x1, ex)
	}
	p.size = max(p.size, g.size)
}

// row is the pieces of one line.
type row struct {
	y, size float64
	pieces  []*piece
}

func rows(ps []*piece) []row {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].y > ps[j].y })
	var out []row
	for _, p := range ps {
		if n := len(out); n > 0 && out[n-1].y-p.y < lineOff*max(out[n-1].size, p.size) {
			r := &out[n-1]
			r.pieces = append(r.pieces, p)
			if p.size > r.size {
				r.size, r.y = p.size, p.y
			}
			continue
		}
		out = append(out, row{p.y, p.size, []*piece{p}})
	}
	for i := range out {
		ps := out[i].pieces
		sort.SliceStable(ps, func(a, b int) bool { return ps[a].x0 < ps[b].x0 })
	}
	return out
}

// region writes part of a page. Where a gap runs down between two columns
// of prose it reads one and then the other; otherwise line by line, with
// the cells of a line parted by a tab.
func region(ps []*piece, depth int) string {
	if len(ps) == 0 {
		return ""
	}
	rs := rows(ps)
	if depth < 8 {
		if from, to, x, ok := columns(rs); ok {
			var above, left, right, below []*piece
			for i, r := range rs {
				for _, p := range r.pieces {
					switch {
					case i < from:
						above = append(above, p)
					case i >= to:
						below = append(below, p)
					case (p.x0+p.x1)/2 < x:
						left = append(left, p)
					default:
						right = append(right, p)
					}
				}
			}
			var out []string
			for _, part := range [][]*piece{above, left, right, below} {
				if t := region(part, depth+1); t != "" {
					out = append(out, t)
				}
			}
			return strings.Join(out, "\n\n")
		}
	}
	return lines(rs)
}

// columns finds the longest run of lines with a gap down it and prose on
// both sides, and where the gap is.
func columns(rs []row) (from, to int, x float64, ok bool) {
	if len(rs) < columnLines {
		return 0, 0, 0, false
	}
	// The places tried are just left of where pieces start.
	tried := map[int]int{}
	for _, r := range rs {
		for _, p := range r.pieces {
			tried[int(math.Round(p.x0-0.4*p.size))]++
		}
	}
	sizes := make([]float64, len(rs))
	for i, r := range rs {
		sizes[i] = r.size
	}
	sort.Float64s(sizes)
	usual := sizes[len(sizes)/2]
	best := 0
	for at, n := range tried {
		if n < columnLines {
			continue
		}
		start := 0
		for i := 0; i <= len(rs); i++ {
			if i < len(rs) && !crosses(rs[i], float64(at)) && !cells(rs[i]) {
				continue
			}
			// A table of two columns above or below the prose is not its, and
			// nor is the heading of what follows.
			end := i
			for start < end && short(rs[start]) {
				start++
			}
			for start < end && (short(rs[end-1]) || (len(rs[end-1].pieces) == 1 && rs[end-1].size > 1.15*usual)) {
				end--
			}
			if size := end - start; size > best || (size == best && ok && float64(at) < x) {
				if prose(rs[start:end], float64(at)) {
					best, from, to, x, ok = size, start, end, float64(at), true
				}
			}
			start = i + 1
		}
	}
	return from, to, x, ok
}

func crosses(r row, x float64) bool {
	for _, p := range r.pieces {
		if p.x0 < x+0.1*p.size && p.x1 > x-0.3*p.size {
			return true
		}
	}
	return false
}

// cells reports whether a line is a table's: three pieces or more, most of
// them short.
func cells(r row) bool {
	n := 0
	for _, p := range r.pieces {
		if p.chars < columnChars {
			n++
		}
	}
	return len(r.pieces) >= 3 && n*2 >= len(r.pieces)
}

// short reports whether a line has several pieces, one of them short.
func short(r row) bool {
	for _, p := range r.pieces {
		if len(r.pieces) > 1 && p.chars < columnChars {
			return true
		}
	}
	return false
}

func prose(rs []row, x float64) bool {
	var left, right []int
	for _, r := range rs {
		l, rt, ln, rn := 0, 0, 0, 0
		for _, p := range r.pieces {
			if p.x0 < x {
				l += p.chars
				ln++
			} else {
				rt += p.chars
				rn++
			}
		}
		// A line cut into cells is a table's, and not prose.
		if ln == 1 {
			left = append(left, l)
		} else if ln > 1 {
			left = append(left, 0)
		}
		if rn == 1 {
			right = append(right, rt)
		} else if rn > 1 {
			right = append(right, 0)
		}
	}
	return wordy(left) && wordy(right)
}

func wordy(lines []int) bool {
	if len(lines) < columnLines {
		return false
	}
	sort.Ints(lines)
	return lines[len(lines)/2] >= columnChars
}

func lines(rs []row) string {
	// The usual step from one line to the next.
	var steps []float64
	for i := 1; i < len(rs); i++ {
		steps = append(steps, (rs[i-1].y-rs[i].y)/max(rs[i].size, 1e-6))
	}
	usual := 1.2
	if len(steps) > 0 {
		sorted := append([]float64(nil), steps...)
		sort.Float64s(sorted)
		usual = min(max(sorted[(len(sorted)-1)/2], 1), 2.5)
	}
	var b strings.Builder
	for i, r := range rs {
		if i > 0 {
			b.WriteByte('\n')
			if steps[i-1] > usual*paraGap {
				b.WriteByte('\n')
			}
		}
		back := leftward(r.pieces)
		if back {
			slices.Reverse(r.pieces)
		}
		for k, p := range r.pieces {
			if k > 0 {
				before := r.pieces[k-1]
				gap := p.x0 - before.x1
				if back {
					gap = before.x0 - p.x1
				}
				switch size := max(p.size, before.size); {
				case gap >= cellGap*size:
					b.WriteByte('\t')
				case gap > wordGap*size:
					b.WriteByte(' ')
				}
			}
			t := p.b.String()
			if back {
				t = turned(t)
			}
			b.WriteString(strings.TrimRight(t, " "))
		}
	}
	// A word broken with a hyphen that shows only at a line's end is whole
	// again, and any other such hyphen goes.
	return strings.ReplaceAll(strings.ReplaceAll(b.String(), "\u00ad\n", ""), "\u00ad", "")
}

// leftward reports whether a line is mostly Hebrew or Arabic, which a page
// draws in the order it is seen and a reader takes from the right.
func leftward(ps []*piece) bool {
	back, on := 0, 0
	for _, p := range ps {
		for _, r := range p.b.String() {
			switch {
			case fromRight(r):
				back++
			case unicode.IsLetter(r):
				on++
			}
		}
	}
	return back > on
}

func fromRight(r rune) bool {
	return unicode.In(r, unicode.Hebrew, unicode.Arabic, unicode.Syriac, unicode.Thaana, unicode.Nko)
}

var mirrored = map[rune]rune{'(': ')', ')': '(', '[': ']', ']': '[', '{': '}', '}': '{', '<': '>', '>': '<', '«': '»', '»': '«'}

// turned puts a line that was drawn from the left into the order it is
// read, with the words and numbers inside it that read from the left kept.
func turned(s string) string {
	in := []rune(s)
	slices.Reverse(in)
	ltr := func(r rune) bool {
		return !fromRight(r) && (unicode.IsLetter(r) || unicode.IsDigit(r))
	}
	for i := 0; i < len(in); {
		switch {
		case ltr(in[i]):
			end := i + 1
			for k := i + 1; k < len(in) && !fromRight(in[k]); k++ {
				if ltr(in[k]) {
					end = k + 1
				}
			}
			slices.Reverse(in[i:end])
			i = end
		case unicode.IsMark(in[i]):
			// A mark follows its letter.
			end := i + 1
			for end < len(in) && unicode.IsMark(in[end]) {
				end++
			}
			if end < len(in) {
				end++
			}
			slices.Reverse(in[i:end])
			i = end
		default:
			if m, ok := mirrored[in[i]]; ok {
				in[i] = m
			}
			i++
		}
	}
	return string(in)
}
