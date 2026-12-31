package pdftext

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/ascii85"
	"io"
)

// decode returns a stream's bytes as they were before they were packed. It
// is false for a picture's own packing and any this reader does not know.
func (d *doc) decode(s *stream, locked bool) ([]byte, bool) {
	data := s.raw
	var filters []name
	var parms []dict
	switch f := d.get(first(s.dict, "Filter", "F")).(type) {
	case name:
		filters = []name{f}
		parms = []dict{d.dict(first(s.dict, "DecodeParms", "DP"))}
	case []any:
		ps := d.array(first(s.dict, "DecodeParms", "DP"))
		for i, x := range f {
			filters = append(filters, d.name(x))
			var p dict
			if i < len(ps) {
				p = d.dict(ps[i])
			}
			parms = append(parms, p)
		}
	}
	if len(filters) > 16 {
		return nil, false
	}
	if locked && d.crypt != nil && s.num != d.crypt.own && !(len(filters) > 0 && filters[0] == "Crypt") && s.dict["Type"] != name("XRef") {
		var ok bool
		if data, ok = d.crypt.open(data, s.num, s.gen); !ok {
			return nil, false
		}
	}
	for i, f := range filters {
		d.check()
		var ok bool
		switch f {
		case "FlateDecode", "Fl":
			data, ok = d.inflate(data)
		case "LZWDecode", "LZW":
			early := 1
			if n, have := d.num(parms[i]["EarlyChange"]); have {
				early = int(n)
			}
			data, ok = d.unlzw(data, early)
		case "ASCIIHexDecode", "AHx":
			if at := bytes.IndexByte(data, '>'); at >= 0 {
				data = data[:at]
			}
			data, ok = unhex(data), true
		case "ASCII85Decode", "A85":
			data, ok = un85(data)
		case "RunLengthDecode", "RL":
			data, ok = d.unrun(data)
		case "Crypt":
			ok = true
		}
		if !ok {
			return nil, false
		}
		if f == "FlateDecode" || f == "Fl" || f == "LZWDecode" || f == "LZW" {
			if data, ok = d.unpredict(data, parms[i]); !ok {
				return nil, false
			}
		}
	}
	return data, true
}

func first(m dict, keys ...name) any {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v
		}
	}
	return nil
}

// spend counts decompressed bytes, and is false when the file has had all
// it may.
func (d *doc) spend(n int) bool {
	d.decoded += n
	return d.decoded <= maxDecoded
}

func (d *doc) inflate(data []byte) ([]byte, bool) {
	most := int64(min(maxStream, maxDecoded-d.decoded))
	if most <= 0 {
		return nil, false
	}
	read := func(r io.Reader) []byte {
		var b bytes.Buffer
		io.Copy(&b, io.LimitReader(r, most)) // what came before a fault is kept
		return b.Bytes()
	}
	var out []byte
	data = bytes.TrimLeft(data, "\r\n")
	if r, err := zlib.NewReader(bytes.NewReader(data)); err == nil {
		out = read(r)
	} else if len(data) > 2 {
		if out = read(flate.NewReader(bytes.NewReader(data[2:]))); len(out) == 0 {
			out = read(flate.NewReader(bytes.NewReader(data)))
		}
	}
	return out, d.spend(len(out))
}

// unlzw reads the LZW of a PDF, whose codes grow one early. compress/lzw
// does not read that.
func (d *doc) unlzw(data []byte, early int) ([]byte, bool) {
	type entry struct {
		prev int
		last byte
		size int
	}
	table := make([]entry, 258, 4096)
	for i := 0; i < 256; i++ {
		table[i] = entry{-1, byte(i), 1}
	}
	var out []byte
	width, prev := 9, -1
	acc, bits := 0, 0
	put := func(code int) byte {
		n := table[code].size
		at := len(out)
		out = append(out, make([]byte, n)...)
		for i := at + n - 1; code >= 0 && i >= at; i-- {
			out[i] = table[code].last
			code = table[code].prev
		}
		return out[at]
	}
	for _, c := range data {
		acc, bits = acc<<8|int(c), bits+8
		if bits < width {
			continue
		}
		code := acc >> (bits - width) & (1<<width - 1)
		bits -= width
		acc &= 1<<bits - 1
		switch {
		case code == 256:
			table, width, prev = table[:258], 9, -1
			continue
		case code == 257:
			return out, d.spend(len(out))
		case prev < 0:
			if code > 255 {
				return out, d.spend(len(out))
			}
			put(code)
		case code < len(table):
			f := put(code)
			if len(table) < 4096 {
				table = append(table, entry{prev, f, table[prev].size + 1})
			}
		case code == len(table) && len(table) < 4096:
			c := prev
			for table[c].prev >= 0 {
				c = table[c].prev
			}
			table = append(table, entry{prev, table[c].last, table[prev].size + 1})
			put(code)
		default:
			return out, d.spend(len(out))
		}
		prev = code
		if len(out) > maxStream {
			return nil, false
		}
		for width < 12 && len(table)+early >= 1<<width {
			width++
		}
	}
	return out, d.spend(len(out))
}

func un85(data []byte) ([]byte, bool) {
	data = bytes.TrimPrefix(bytes.TrimSpace(data), []byte("<~"))
	if at := bytes.IndexByte(data, '~'); at >= 0 {
		data = data[:at]
	}
	out, err := io.ReadAll(ascii85.NewDecoder(bytes.NewReader(data)))
	return out, err == nil || len(out) > 0
}

func (d *doc) unrun(data []byte) ([]byte, bool) {
	var out []byte
	for i := 0; i < len(data) && len(out) < maxStream; {
		n := int(data[i])
		i++
		switch {
		case n == 128:
			return out, d.spend(len(out))
		case n < 128:
			stop := min(len(data), i+n+1)
			out = append(out, data[i:stop]...)
			i = stop
		case i < len(data):
			out = append(out, bytes.Repeat(data[i:i+1], 257-n)...)
			i++
		}
	}
	return out, d.spend(len(out))
}

// unpredict undoes the step that packs each row as its difference from the
// one before.
func (d *doc) unpredict(data []byte, p dict) ([]byte, bool) {
	kind, _ := d.num(p["Predictor"])
	if kind < 2 {
		return data, true
	}
	get := func(k name, or int) int {
		if n, ok := d.num(p[k]); ok {
			return int(n)
		}
		return or
	}
	colors, bits, columns := get("Colors", 1), get("BitsPerComponent", 8), get("Columns", 1)
	if colors < 1 || colors > 32 || bits < 1 || bits > 16 || columns < 1 || columns > 1<<24 {
		return nil, false
	}
	step := max(1, colors*bits/8)
	row := (colors*bits*columns + 7) / 8
	if kind == 2 {
		if bits != 8 {
			return data, true
		}
		out := bytes.Clone(data)
		for at := 0; at+row <= len(out); at += row {
			for i := step; i < row; i++ {
				out[at+i] += out[at+i-step]
			}
		}
		return out, true
	}
	out := make([]byte, 0, len(data))
	above := make([]byte, row)
	for len(data) > 1 {
		how := data[0]
		line := make([]byte, row)
		n := copy(line, data[1:])
		data = data[1+n:]
		for i := range line {
			var left, up, corner int
			up = int(above[i])
			if i >= step {
				left, corner = int(line[i-step]), int(above[i-step])
			}
			switch how {
			case 1:
				line[i] += byte(left)
			case 2:
				line[i] += byte(up)
			case 3:
				line[i] += byte((left + up) / 2)
			case 4:
				line[i] += byte(paeth(left, up, corner))
			}
		}
		out = append(out, line...)
		above = line
	}
	return out, true
}

func paeth(a, b, c int) int {
	p := a + b - c
	pa, pb, pc := abs(p-a), abs(p-b), abs(p-c)
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
