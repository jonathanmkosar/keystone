package pdftext

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
)

// errStop is what check panics with when the time is up. Read turns it into
// ErrTooLong.
var errStop = errors.New("stop")

// place is where an object is: at an offset of the file, or in a stream
// that holds several.
type place struct {
	offset int
	in     int // the object number of the stream that holds it, or 0
	index  int
}

type doc struct {
	ctx     context.Context
	data    []byte
	places  map[int]place
	trailer dict
	objects map[int]any
	busy    map[int]bool
	packs   map[int]map[int]any
	fonts   map[ref]*font
	decoded int
	crypt   *crypt
	rebuilt bool
	steps   int
}

func (d *doc) check() {
	if d.ctx.Err() != nil {
		panic(errStop)
	}
}

// tick is check, once in a while.
func (d *doc) tick() {
	if d.steps++; d.steps%4096 == 0 {
		d.check()
	}
}

func (d *doc) open() error {
	d.reset()
	if at := bytes.LastIndex(d.data, []byte("startxref")); at >= 0 {
		l := &lexer{data: d.data, pos: at + len("startxref")}
		if n, ok := l.next(0).(float64); ok {
			d.xref(int(n), map[int]bool{})
		}
	}
	if d.dict(d.trailer["Root"]) == nil {
		d.rebuild()
	}
	if d.dict(d.trailer["Root"]) == nil {
		return ErrNotPDF
	}
	return d.unlock()
}

func (d *doc) reset() {
	d.places, d.trailer = map[int]place{}, dict{}
	d.objects, d.busy = map[int]any{}, map[int]bool{}
	d.packs, d.fonts = map[int]map[int]any{}, map[ref]*font{}
}

// unlock readies the key of an encrypted file that opens with no password.
func (d *doc) unlock() error {
	if d.crypt != nil {
		return nil
	}
	enc := d.dict(d.trailer["Encrypt"])
	if enc == nil {
		return nil
	}
	c, err := newCrypt(d, enc)
	if err != nil {
		return err
	}
	d.crypt = c
	if r, ok := d.trailer["Encrypt"].(ref); ok {
		c.own = r.num
	}
	// What was read before the key was known was read wrong.
	d.objects, d.packs = map[int]any{}, map[int]map[int]any{}
	return nil
}

// xref reads one table of where the objects are, and the ones before it.
// The newest is read first, and an object keeps the first place found.
func (d *doc) xref(at int, seen map[int]bool) {
	for at > 0 && at < len(d.data) && !seen[at] && len(seen) < 4096 {
		seen[at] = true
		d.check()
		l := &lexer{data: d.data, pos: at, refs: true}
		first := l.next(0)
		var t dict
		if first == word("xref") {
			t = d.table(l)
		} else if _, ok := first.(float64); ok {
			l.pos = at
			_, v := d.objectAt(l, false)
			s, ok := v.(*stream)
			if !ok {
				return
			}
			d.xrefStream(s)
			t = s.dict
		}
		if t == nil {
			return
		}
		for k, v := range t {
			if _, have := d.trailer[k]; !have {
				d.trailer[k] = v
			}
		}
		if n, ok := t["XRefStm"].(float64); ok {
			d.xref(int(n), seen)
		}
		n, ok := t["Prev"].(float64)
		if !ok {
			return
		}
		at = int(n)
	}
}

func (d *doc) table(l *lexer) dict {
	l.refs = false
	defer func() { l.refs = true }()
	for {
		d.tick()
		v := l.next(0)
		if v == word("trailer") {
			l.refs = true
			t, _ := l.next(0).(dict)
			return t
		}
		start, ok := v.(float64)
		count, ok2 := l.next(0).(float64)
		if !ok || !ok2 {
			return nil
		}
		for i := 0; i < int(count); i++ {
			d.tick()
			off, ok := l.next(0).(float64)
			_, ok2 := l.next(0).(float64)
			kind, ok3 := l.next(0).(word)
			if !ok || !ok2 || !ok3 {
				return nil
			}
			num := int(start) + i
			if _, have := d.places[num]; !have {
				if kind == "n" {
					d.places[num] = place{offset: int(off)}
				} else {
					d.places[num] = place{offset: -1}
				}
			}
		}
	}
}

func (d *doc) xrefStream(s *stream) {
	data, ok := d.decode(s, false)
	w, _ := s.dict["W"].([]any)
	if !ok || len(w) < 3 {
		return
	}
	var width [3]int
	for i := range width {
		n, _ := w[i].(float64)
		if n < 0 || n > 8 {
			return
		}
		width[i] = int(n)
	}
	row := width[0] + width[1] + width[2]
	if row == 0 {
		return
	}
	size, _ := s.dict["Size"].(float64)
	index, ok := s.dict["Index"].([]any)
	if !ok {
		index = []any{0.0, size}
	}
	field := func(b []byte) int {
		n := 0
		for _, c := range b {
			n = n<<8 | int(c)
		}
		return n
	}
	for i := 0; i+1 < len(index); i += 2 {
		start, _ := index[i].(float64)
		count, _ := index[i+1].(float64)
		for k := 0; k < int(count) && len(data) >= row; k++ {
			d.tick()
			kind := 1
			if width[0] > 0 {
				kind = field(data[:width[0]])
			}
			a := field(data[width[0] : width[0]+width[1]])
			b := field(data[width[0]+width[1] : row])
			data = data[row:]
			num := int(start) + k
			if _, have := d.places[num]; have {
				continue
			}
			switch kind {
			case 1:
				d.places[num] = place{offset: a}
			case 2:
				d.places[num] = place{in: a, index: b}
			default:
				d.places[num] = place{offset: -1}
			}
		}
	}
}

var objStart = regexp.MustCompile(`(\d{1,9})[\x00\t\n\f\r ]+(\d{1,5})[\x00\t\n\f\r ]+obj\b`)

// rebuild finds every object by looking through the whole file, for one
// whose table of places is missing or wrong.
func (d *doc) rebuild() {
	old := d.trailer
	d.reset()
	d.rebuilt = true
	d.check()
	for _, m := range objStart.FindAllSubmatchIndex(d.data, -1) {
		num, _ := strconv.Atoi(string(d.data[m[2]:m[3]]))
		d.places[num] = place{offset: m[0]} // the last one written is the newest
	}
	for at := 0; ; {
		i := bytes.Index(d.data[at:], []byte("trailer"))
		if i < 0 {
			break
		}
		at += i + len("trailer")
		l := &lexer{data: d.data, pos: at, refs: true}
		if t, ok := l.next(0).(dict); ok {
			for k, v := range t {
				d.trailer[k] = v
			}
		}
	}
	if d.crypt == nil && d.trailer["Encrypt"] == nil {
		for k, v := range old {
			if _, have := d.trailer[k]; !have && (k == "Encrypt" || k == "ID" || k == "Root") {
				d.trailer[k] = v
			}
		}
	}
	// Streams that hold objects, and the catalog when no trailer names it.
	plain := make([]int, 0, len(d.places))
	for num := range d.places {
		plain = append(plain, num)
	}
	var packs []int
	root := -1
	for _, num := range plain {
		d.check()
		at := d.places[num].offset
		head := d.data[at:min(len(d.data), at+4096)]
		isPack := bytes.Contains(head, []byte("/ObjStm"))
		isRoot := bytes.Contains(head, []byte("/Catalog"))
		isXref := bytes.Contains(head, []byte("/XRef"))
		if !isPack && !isRoot && !isXref {
			continue
		}
		v := d.object(num)
		if s, ok := v.(*stream); ok {
			switch s.dict["Type"] {
			case name("ObjStm"):
				packs = append(packs, num)
			case name("XRef"):
				for _, k := range []name{"Root", "Encrypt", "ID"} {
					if _, have := d.trailer[k]; !have && s.dict[k] != nil {
						d.trailer[k] = s.dict[k]
					}
				}
			}
		}
		if t, ok := v.(dict); ok && t["Type"] == name("Catalog") && num > root {
			root = num
		}
	}
	if len(packs) > 0 && d.unlock() == nil {
		for _, num := range packs {
			for inner := range d.pack(num) {
				if _, have := d.places[inner]; !have {
					d.places[inner] = place{in: num}
				}
			}
		}
	}
	if d.dict(d.trailer["Root"]) == nil {
		if root < 0 {
			for num := range d.places {
				if t, ok := d.object(num).(dict); ok && t["Type"] == name("Catalog") && num > root {
					root = num
				}
			}
		}
		if root >= 0 {
			d.trailer["Root"] = ref{num: root}
		}
	}
}

// objectAt reads "12 0 obj ..." and returns the number and the object.
func (d *doc) objectAt(l *lexer, resolve bool) (int, any) {
	l.refs = false
	num, ok := l.next(0).(float64)
	gen, ok2 := l.next(0).(float64)
	if !ok || !ok2 || l.next(0) != word("obj") {
		return -1, nil
	}
	l.refs = true
	v := l.next(0)
	t, ok := v.(dict)
	if !ok {
		switch v.(type) {
		case end, closer, word:
			v = nil
		}
		return int(num), v
	}
	l.skip()
	if !bytes.HasPrefix(l.data[l.pos:], []byte("stream")) {
		return int(num), t
	}
	at := l.pos + len("stream")
	if at < len(l.data) && l.data[at] == '\r' {
		at++
	}
	if at < len(l.data) && l.data[at] == '\n' {
		at++
	}
	size := -1
	switch n := t["Length"].(type) {
	case float64:
		size = int(n)
	case ref:
		if resolve {
			if n, ok := d.object(n.num).(float64); ok {
				size = int(n)
			}
		}
	}
	stop := []byte("endstream")
	if size < 0 || at+size > len(l.data) || !bytes.HasPrefix(bytes.TrimLeft(l.data[at+size:min(len(l.data), at+size+32)], "\r\n \t\x00"), stop) {
		size = bytes.Index(l.data[at:], stop)
		if size < 0 {
			size = len(l.data) - at
		}
	}
	return int(num), &stream{dict: t, raw: l.data[at : at+size], num: int(num), gen: int(gen)}
}

// object returns the object with a number, and nil when there is none.
func (d *doc) object(num int) any {
	if v, ok := d.objects[num]; ok {
		return v
	}
	p, ok := d.places[num]
	if !ok || d.busy[num] || p.offset < 0 || len(d.busy) > maxDepth {
		return nil
	}
	d.tick()
	d.busy[num] = true
	defer delete(d.busy, num)
	var v any
	if p.in > 0 {
		v = d.pack(p.in)[num]
	} else {
		if p.offset >= len(d.data) {
			return nil
		}
		var got int
		got, v = d.objectAt(&lexer{data: d.data, pos: p.offset}, true)
		if got != num {
			if d.rebuilt {
				return nil
			}
			// The table of places is wrong: look through the file. What was
			// already read from it is read again.
			d.rebuild()
			delete(d.busy, num)
			return d.object(num)
		}
	}
	d.objects[num] = v
	return v
}

// pack returns the objects a stream holds.
func (d *doc) pack(num int) map[int]any {
	if m, ok := d.packs[num]; ok {
		return m
	}
	d.packs[num] = nil // so one that holds itself ends
	s, ok := d.object(num).(*stream)
	if !ok {
		return nil
	}
	data, ok := d.decode(s, true)
	n, _ := d.num(s.dict["N"])
	first, _ := d.num(s.dict["First"])
	if !ok || first < 0 || int(first) > len(data) {
		return nil
	}
	m := map[int]any{}
	head := &lexer{data: data[:int(first)]}
	for i := 0; i < int(n); i++ {
		d.tick()
		id, ok := head.next(0).(float64)
		off, ok2 := head.next(0).(float64)
		if !ok || !ok2 {
			break
		}
		at := int(first) + int(off)
		if off < 0 || at >= len(data) {
			continue
		}
		v := (&lexer{data: data, pos: at, refs: true}).next(0)
		switch v.(type) {
		case end, closer, word:
			v = nil
		}
		m[int(id)] = v
	}
	d.packs[num] = m
	return m
}

// get follows a reference to what it names.
func (d *doc) get(v any) any {
	for i := 0; i < 16; i++ {
		r, ok := v.(ref)
		if !ok {
			return v
		}
		v = d.object(r.num)
	}
	return nil
}

// dict returns a dictionary, or a stream's.
func (d *doc) dict(v any) dict {
	switch v := d.get(v).(type) {
	case dict:
		return v
	case *stream:
		return v.dict
	}
	return nil
}

func (d *doc) array(v any) []any {
	a, _ := d.get(v).([]any)
	return a
}

func (d *doc) num(v any) (float64, bool) {
	n, ok := d.get(v).(float64)
	return n, ok
}

func (d *doc) name(v any) name {
	n, _ := d.get(v).(name)
	return n
}

// pages returns the pages in order, each with what it takes from the nodes
// above it.
func (d *doc) pages() []dict {
	root := d.dict(d.trailer["Root"])
	if root == nil {
		return nil
	}
	var out []dict
	seen := map[int]bool{}
	nodes := 0
	var walk func(v any, above dict, depth int)
	walk = func(v any, above dict, depth int) {
		if r, ok := v.(ref); ok {
			if seen[r.num] {
				return
			}
			seen[r.num] = true
		}
		if nodes++; depth > maxDepth || nodes > maxPageTree {
			return
		}
		node := d.dict(v)
		if node == nil {
			return
		}
		own := dict{}
		for _, k := range []name{"Resources", "Rotate"} {
			if x, ok := node[k]; ok {
				own[k] = x
			} else if x, ok := above[k]; ok {
				own[k] = x
			}
		}
		if kids := d.array(node["Kids"]); kids != nil && d.name(node["Type"]) != "Page" {
			for _, k := range kids {
				walk(k, own, depth+1)
			}
			return
		}
		page := dict{}
		for k, v := range node {
			page[k] = v
		}
		for k, v := range own {
			page[k] = v
		}
		out = append(out, page)
	}
	walk(root["Pages"], dict{}, 0)
	return out
}
