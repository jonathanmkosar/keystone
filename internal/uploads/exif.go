package uploads

import (
	"encoding/binary"
	"image"
)

// This file reads the one EXIF tag a photo needs to be shown upright, and
// turns an image by it (P9-06). A phone writes a photo as its sensor saw
// it and says in the EXIF orientation tag how to turn it; Go's JPEG decoder
// ignores the tag, so a shrunken iPhone photo would otherwise lie on its
// side. Decision 0985.

// jpegOrientation returns the EXIF orientation of a JPEG, 1 to 8, and 1
// when it has none or it cannot be read. It reads the markers before the
// image data and nothing after.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	at := 2
	for at+4 <= len(data) {
		if data[at] != 0xFF {
			return 1
		}
		marker := data[at+1]
		if marker == 0xFF { // a fill byte
			at++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // the image data, or its end
			return 1
		}
		if marker >= 0xD0 && marker <= 0xD7 || marker == 0x01 { // markers with no length
			at += 2
			continue
		}
		size := int(binary.BigEndian.Uint16(data[at+2:]))
		if size < 2 || at+2+size > len(data) {
			return 1
		}
		body := data[at+4 : at+2+size]
		if marker == 0xE1 && len(body) > 6 && string(body[:6]) == "Exif\x00\x00" {
			if o := tiffOrientation(body[6:]); o != 0 {
				return o
			}
		}
		at += 2 + size
	}
	return 1
}

// tiffOrientation reads tag 0x0112 from the first directory of a TIFF
// header, as EXIF carries it, and returns 0 when it is not there or not
// one of the eight values.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	if order.Uint16(t[2:]) != 42 {
		return 0
	}
	ifd := int(order.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 0
	}
	n := int(order.Uint16(t[ifd:]))
	for i := 0; i < n; i++ {
		e := ifd + 2 + 12*i
		if e+12 > len(t) {
			return 0
		}
		if order.Uint16(t[e:]) != 0x0112 {
			continue
		}
		// A SHORT, count 1: the value sits in the entry's first two bytes.
		if order.Uint16(t[e+2:]) != 3 {
			return 0
		}
		if v := int(order.Uint16(t[e+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 0
	}
	return 0
}

// swapsSides reports whether an orientation turns the image a quarter, so
// its width and height trade places when it is shown.
func swapsSides(orientation int) bool { return orientation >= 5 && orientation <= 8 }

// orient returns the image as it is meant to be seen under an EXIF
// orientation. 1, or anything it does not know, returns it as it is.
func orient(src *image.RGBA, orientation int) *image.RGBA {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if swapsSides(orientation) {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			// Where the pixel shown at (x, y) is stored.
			var sx, sy int
			switch orientation {
			case 2: // mirrored left to right
				sx, sy = w-1-x, y
			case 3: // turned half round
				sx, sy = w-1-x, h-1-y
			case 4: // mirrored top to bottom
				sx, sy = x, h-1-y
			case 5: // mirrored along the diagonal
				sx, sy = y, x
			case 6: // to be turned a quarter clockwise
				sx, sy = y, h-1-x
			case 7: // mirrored along the other diagonal
				sx, sy = w-1-y, h-1-x
			case 8: // to be turned a quarter anticlockwise
				sx, sy = w-1-y, x
			}
			si := src.PixOffset(b.Min.X+sx, b.Min.Y+sy)
			di := dst.PixOffset(x, y)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}
