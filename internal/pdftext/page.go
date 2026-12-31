package pdftext

import "math"

// matrix places one drawing in another: x' = a·x + c·y + e, y' = b·x + d·y + f.
type matrix struct{ a, b, c, d, e, f float64 }

var identity = matrix{1, 0, 0, 1, 0, 0}

// then is m, and after it n.
func (m matrix) then(n matrix) matrix {
	return matrix{
		m.a*n.a + m.b*n.c, m.a*n.b + m.b*n.d,
		m.c*n.a + m.d*n.c, m.c*n.b + m.d*n.d,
		m.e*n.a + m.f*n.c + n.e, m.e*n.b + m.f*n.d + n.f,
	}
}

func (d *doc) matrix(v any) (matrix, bool) {
	a := d.array(v)
	if len(a) != 6 {
		return identity, false
	}
	var n [6]float64
	for i := range n {
		n[i], _ = d.num(a[i])
	}
	return matrix{n[0], n[1], n[2], n[3], n[4], n[5]}, true
}

// glyph is one letter where it stands on the page.
type glyph struct {
	text string
	// x, y is where it starts and ex, ey where the next one would.
	x, y, ex, ey float64
	size         float64
	quarter      int // which way it reads: 0 across, then a quarter turn each
}

// state is what a page's drawing has set, which q keeps and Q brings back.
type state struct {
	at                             matrix
	font                           *font
	size, char, word, across, lead float64
	rise                           float64
}

type reader struct {
	d              *doc
	glyphs         []glyph
	known, unknown int
}

type result struct {
	text           string
	known, unknown int
}

// page reads one page's words.
func (d *doc) page(p dict) result {
	r := &reader{d: d}
	var body []byte
	switch c := d.get(p["Contents"]).(type) {
	case *stream:
		body, _ = d.decode(c, true)
	case []any:
		for _, x := range c {
			if s, ok := d.get(x).(*stream); ok {
				part, _ := d.decode(s, true)
				body = append(append(body, part...), '\n')
			}
		}
	}
	start := state{at: identity, across: 1}
	r.draw(body, d.dict(p["Resources"]), start, 0)
	// What a person typed into a form is drawn apart from the page.
	for _, v := range d.array(p["Annots"]) {
		r.field(d.dict(v), start)
	}
	turn, _ := d.num(p["Rotate"])
	return result{layout(r.glyphs, int(turn)), r.known, r.unknown}
}

func (r *reader) field(a dict, start state) {
	d := r.d
	if a == nil || d.name(a["Subtype"]) != "Widget" {
		return
	}
	if f, _ := d.num(a["F"]); int(f)&2 != 0 { // hidden
		return
	}
	look := d.get(d.dict(a["AP"])["N"])
	if t, ok := look.(dict); ok {
		look = d.get(t[d.name(a["AS"])])
	}
	s, ok := look.(*stream)
	rect, box := d.array(a["Rect"]), []any(nil)
	if !ok || len(rect) != 4 {
		return
	}
	if box = d.array(s.dict["BBox"]); len(box) != 4 {
		return
	}
	var n [8]float64
	for i := 0; i < 4; i++ {
		n[i], _ = d.num(rect[i])
		n[4+i], _ = d.num(box[i])
	}
	m, _ := d.matrix(s.dict["Matrix"])
	// The box, as its own matrix turns it, is laid on the field's place.
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, c := range [][2]float64{{n[4], n[5]}, {n[4], n[7]}, {n[6], n[5]}, {n[6], n[7]}} {
		x, y := c[0]*m.a+c[1]*m.c+m.e, c[0]*m.b+c[1]*m.d+m.f
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	if x1 <= x0 || y1 <= y0 {
		return
	}
	sx, sy := math.Abs(n[2]-n[0])/(x1-x0), math.Abs(n[3]-n[1])/(y1-y0)
	start.at = matrix{sx, 0, 0, sy, min(n[0], n[2]) - x0*sx, min(n[1], n[3]) - y0*sy}
	r.form(s, nil, start, 1)
}

// form draws one drawing inside another.
func (r *reader) form(s *stream, above dict, st state, depth int) {
	if depth > maxForms {
		return
	}
	data, ok := r.d.decode(s, true)
	if !ok {
		return
	}
	if m, ok := r.d.matrix(s.dict["Matrix"]); ok {
		st.at = m.then(st.at)
	}
	res := r.d.dict(s.dict["Resources"])
	if res == nil {
		res = above
	}
	r.draw(data, res, st, depth)
}

func (r *reader) draw(body []byte, res dict, st state, depth int) {
	d := r.d
	l := &lexer{data: body}
	fonts, forms := d.dict(res["Font"]), d.dict(res["XObject"])
	var args []any
	var kept []state
	text, line := identity, identity
	n := func(i int) float64 { // the i-th of the operator's numbers
		if i < len(args) {
			v, _ := args[i].(float64)
			return v
		}
		return 0
	}
	last := func() any {
		if len(args) == 0 {
			return nil
		}
		return args[len(args)-1]
	}
	move := func(x, y float64) {
		line = matrix{1, 0, 0, 1, x, y}.then(line)
		text = line
	}
	show := func(v any) {
		if s, ok := v.(str); ok {
			r.show(s, &st, &text)
		}
	}
	for {
		d.tick()
		v := l.next(0)
		if _, ok := v.(end); ok {
			return
		}
		w, ok := v.(word)
		if !ok {
			if _, stray := v.(closer); !stray && len(args) < 1024 {
				args = append(args, v)
			}
			continue
		}
		switch w {
		case "q":
			if len(kept) < 1024 {
				kept = append(kept, st)
			}
		case "Q":
			if len(kept) > 0 {
				st = kept[len(kept)-1]
				kept = kept[:len(kept)-1]
			}
		case "cm":
			if len(args) >= 6 {
				st.at = matrix{n(0), n(1), n(2), n(3), n(4), n(5)}.then(st.at)
			}
		case "gs":
			if k, ok := last().(name); ok {
				if f := d.array(d.dict(d.dict(res["ExtGState"])[k])["Font"]); len(f) == 2 {
					st.font = d.font(f[0])
					st.size, _ = d.num(f[1])
				}
			}
		case "BT":
			text, line = identity, identity
		case "Tf":
			if len(args) >= 2 {
				if k, ok := args[len(args)-2].(name); ok {
					st.font = d.font(fonts[k])
				}
				st.size, _ = last().(float64)
			}
		case "Tc":
			st.char = n(0)
		case "Tw":
			st.word = n(0)
		case "Tz":
			st.across = n(0) / 100
		case "TL":
			st.lead = n(0)
		case "Ts":
			st.rise = n(0)
		case "Td":
			move(n(0), n(1))
		case "TD":
			st.lead = -n(1)
			move(n(0), n(1))
		case "Tm":
			if len(args) >= 6 {
				line = matrix{n(0), n(1), n(2), n(3), n(4), n(5)}
				text = line
			}
		case "T*":
			move(0, -st.lead)
		case "Tj":
			show(last())
		case "'":
			move(0, -st.lead)
			show(last())
		case "\"":
			st.word, st.char = n(0), n(1)
			move(0, -st.lead)
			show(last())
		case "TJ":
			list, _ := last().([]any)
			for _, x := range list {
				if k, ok := x.(float64); ok {
					text = matrix{1, 0, 0, 1, -k / 1000 * st.size * st.across, 0}.then(text)
					continue
				}
				show(x)
			}
		case "Do":
			if k, ok := last().(name); ok {
				if s, ok := d.get(forms[k]).(*stream); ok && d.name(s.dict["Subtype"]) == "Form" {
					r.form(s, res, st, depth+1)
				}
			}
		case "BI":
			skipPicture(l)
		}
		args = args[:0]
	}
}

// skipPicture goes past a picture written into the page's own drawing.
func skipPicture(l *lexer) {
	for {
		switch v := l.next(0).(type) {
		case end:
			return
		case word:
			if v != "ID" {
				continue
			}
			for l.pos++; l.pos+2 < len(l.data); l.pos++ {
				if space(l.data[l.pos]) && l.data[l.pos+1] == 'E' && l.data[l.pos+2] == 'I' && (l.pos+3 >= len(l.data) || space(l.data[l.pos+3])) {
					l.pos += 3
					return
				}
			}
			l.pos = len(l.data)
			return
		}
	}
}

func (r *reader) show(s str, st *state, text *matrix) {
	f := st.font
	if f == nil {
		f = r.d.font(nil)
		st.font = f
	}
	f.letters(s, func(l letter) {
		r.d.tick()
		wide := l.width * st.size
		go1 := (wide + st.char) * st.across
		if l.space {
			go1 += st.word * st.across
		}
		m := matrix{1, 0, 0, 1, 0, st.rise}.then(*text).then(st.at)
		*text = matrix{1, 0, 0, 1, go1, 0}.then(*text)
		t := clean(l.text)
		switch {
		case l.known && t != "":
			r.known++
		case l.known:
			return
		default:
			r.unknown++
			t = "\ufffd"
		}
		if len(r.glyphs) >= maxGlyphs {
			return
		}
		// The letter's own width, and the space set between letters when it
		// spreads them, so spread letters are still one word.
		w := wide * st.across
		if st.char > 0 {
			w += st.char * st.across
		}
		size := math.Abs(st.size) * math.Hypot(m.c, m.d)
		if size == 0 || math.IsNaN(size) || math.IsInf(size, 0) {
			return
		}
		g := glyph{text: t, x: m.e, y: m.f, ex: m.e + w*m.a, ey: m.f + w*m.b, size: size}
		dx, dy := m.a*st.size, m.b*st.size
		switch {
		case math.Abs(dx) >= math.Abs(dy) && dx >= 0:
			g.quarter = 0
		case math.Abs(dx) >= math.Abs(dy):
			g.quarter = 2
		case dy > 0:
			g.quarter = 1
		default:
			g.quarter = 3
		}
		r.glyphs = append(r.glyphs, g)
	})
}
