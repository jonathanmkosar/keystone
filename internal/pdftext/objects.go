package pdftext

import (
	"bytes"
	"strconv"
)

// The kinds of object a PDF is made of. A number is a float64, a string is
// a str, an array is a []any and null is nil.
type (
	name string
	str  []byte
	dict map[name]any
	ref  struct{ num, gen int }
	// word is a bare word: an operator of a page, or obj, stream and the
	// like in the file.
	word   string
	stream struct {
		dict     dict
		raw      []byte
		num, gen int
	}
)

// end is what the lexer gives when there is nothing more, and closer what
// closes an array or a dictionary.
type (
	end    struct{}
	closer byte
)

// lexer reads objects from bytes, of the file or of a page's drawing.
type lexer struct {
	data []byte
	pos  int
	// refs says whether "12 0 R" is a reference. It is not in a page's
	// drawing.
	refs bool
}

func space(c byte) bool {
	return c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' || c == 0
}

func delim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *lexer) skip() {
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if space(c) {
			l.pos++
			continue
		}
		if c != '%' {
			return
		}
		for l.pos < len(l.data) && l.data[l.pos] != '\n' && l.data[l.pos] != '\r' {
			l.pos++
		}
	}
}

// next reads one object, or a word.
func (l *lexer) next(depth int) any {
	l.skip()
	if l.pos >= len(l.data) || depth > maxDepth {
		l.pos = min(l.pos, len(l.data))
		if depth > maxDepth {
			l.pos = len(l.data)
		}
		return end{}
	}
	c := l.data[l.pos]
	switch c {
	case '/':
		l.pos++
		return l.name()
	case '(':
		l.pos++
		return l.str()
	case '[':
		l.pos++
		var out []any
		for {
			v := l.next(depth + 1)
			switch v := v.(type) {
			case end:
				return out
			case closer:
				if v == ']' {
					return out
				}
				continue
			}
			out = append(out, v)
		}
	case '<':
		if l.pos+1 < len(l.data) && l.data[l.pos+1] == '<' {
			l.pos += 2
			return l.dict(depth)
		}
		l.pos++
		return l.hex()
	case '>':
		l.pos++
		if l.pos < len(l.data) && l.data[l.pos] == '>' {
			l.pos++
		}
		return closer('>')
	case ']', ')', '{', '}':
		l.pos++
		return closer(c)
	}
	at := l.pos
	for l.pos < len(l.data) && !space(l.data[l.pos]) && !delim(l.data[l.pos]) {
		l.pos++
	}
	w := string(l.data[at:l.pos])
	if c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9') {
		if n, ok := number(w); ok {
			if l.refs && c >= '0' && c <= '9' && n == float64(int(n)) {
				if r, ok := l.ref(int(n)); ok {
					return r
				}
			}
			return n
		}
	}
	switch w {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	return word(w)
}

// number reads a number, and one written wrong as other readers do: a
// second minus ends it.
func number(w string) (float64, bool) {
	if n, err := strconv.ParseFloat(w, 64); err == nil && n < 1e12 && n > -1e12 {
		return n, true
	}
	for len(w) > 1 && w[0] == '-' && w[1] == '-' {
		w = w[1:]
	}
	for i := 1; i < len(w); i++ {
		if w[i] == '-' {
			w = w[:i]
			break
		}
	}
	n, err := strconv.ParseFloat(w, 64)
	return n, err == nil && n < 1e12 && n > -1e12
}

// ref reads " 0 R" after a number.
func (l *lexer) ref(num int) (ref, bool) {
	p := l.pos
	for p < len(l.data) && space(l.data[p]) {
		p++
	}
	at := p
	for p < len(l.data) && l.data[p] >= '0' && l.data[p] <= '9' && p-at < 6 {
		p++
	}
	if p == at || p >= len(l.data) || !space(l.data[p]) {
		return ref{}, false
	}
	gen, _ := strconv.Atoi(string(l.data[at:p]))
	for p < len(l.data) && space(l.data[p]) {
		p++
	}
	if p >= len(l.data) || l.data[p] != 'R' || (p+1 < len(l.data) && !space(l.data[p+1]) && !delim(l.data[p+1])) {
		return ref{}, false
	}
	l.pos = p + 1
	return ref{num, gen}, true
}

func (l *lexer) dict(depth int) dict {
	d := dict{}
	for {
		k := l.next(depth + 1)
		switch k := k.(type) {
		case end:
			return d
		case closer:
			if k == '>' {
				return d
			}
		case name:
			v := l.next(depth + 1)
			if c, ok := v.(closer); ok {
				if c == '>' {
					return d
				}
				continue
			}
			if _, ok := v.(end); ok {
				return d
			}
			d[k] = v
		}
	}
}

func (l *lexer) name() name {
	var out []byte
	for l.pos < len(l.data) && !space(l.data[l.pos]) && !delim(l.data[l.pos]) {
		c := l.data[l.pos]
		if c == '#' && l.pos+2 < len(l.data) {
			if h, ok := hexByte(l.data[l.pos+1], l.data[l.pos+2]); ok {
				out = append(out, h)
				l.pos += 3
				continue
			}
		}
		out = append(out, c)
		l.pos++
	}
	return name(out)
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func hexByte(a, b byte) (byte, bool) {
	x, ok := hexDigit(a)
	y, ok2 := hexDigit(b)
	return x<<4 | y, ok && ok2
}

func (l *lexer) hex() str {
	at := l.pos
	stop := bytes.IndexByte(l.data[at:], '>')
	if stop < 0 {
		l.pos = len(l.data)
		return unhex(l.data[at:])
	}
	l.pos = at + stop + 1
	return unhex(l.data[at : at+stop])
}

func unhex(src []byte) str {
	out := make(str, 0, len(src)/2+1)
	half, have := byte(0), false
	for _, c := range src {
		n, ok := hexDigit(c)
		if !ok {
			continue
		}
		if have {
			out = append(out, half<<4|n)
		} else {
			half = n
		}
		have = !have
	}
	if have {
		out = append(out, half<<4)
	}
	return out
}

func (l *lexer) str() str {
	var out str
	open := 1
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		l.pos++
		switch c {
		case '(':
			open++
		case ')':
			open--
			if open == 0 {
				return out
			}
		case '\r':
			if l.pos < len(l.data) && l.data[l.pos] == '\n' {
				l.pos++
			}
			c = '\n'
		case '\\':
			if l.pos >= len(l.data) {
				return out
			}
			c = l.data[l.pos]
			l.pos++
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case 'b':
				c = '\b'
			case 'f':
				c = '\f'
			case '\r':
				if l.pos < len(l.data) && l.data[l.pos] == '\n' {
					l.pos++
				}
				continue
			case '\n':
				continue
			default:
				if c >= '0' && c <= '7' {
					n := int(c - '0')
					for i := 0; i < 2 && l.pos < len(l.data) && l.data[l.pos] >= '0' && l.data[l.pos] <= '7'; i++ {
						n = n*8 + int(l.data[l.pos]-'0')
						l.pos++
					}
					c = byte(n)
				}
			}
		}
		out = append(out, c)
	}
	return out
}
