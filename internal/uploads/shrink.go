package uploads

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif" // a GIF is read, and written back as a PNG
	"image/jpeg"
	"image/png"
	"math"
)

// This file shrinks a photo before it is sent to a model (P9-06). The
// stored upload is never changed: Prepare asks for the image at the size of
// the call's route, and the bytes made are kept by size (variants.go), so
// every turn of a chat sends the same ones. Decision 0985.

// ImageSize is how large an image goes into a call. The caller reads it
// from the person's settings and the models of the call's route; this
// package reads no setting.
type ImageSize struct {
	// MaxEdge is the most pixels on the image's long edge, as it is seen.
	// 0 or less sends it as stored.
	MaxEdge int
	// Quality is the JPEG quality a shrunken photo is written at, 1 to
	// 100. Anything else is taken as DefaultQuality.
	Quality int
	// MaxPixels is the largest image, width times height, that is decoded
	// to be shrunk: a guard against a small file that would take gigabytes
	// once decoded. A larger one goes as stored. 0 or less: no limit.
	MaxPixels int
	// PixelsPerToken is about how many pixels the call's model counts as
	// one token, for the estimate the record keeps. 0: no estimate.
	PixelsPerToken int
}

// DefaultQuality is the JPEG quality used when ImageSize.Quality is not 1
// to 100: the shipped value of the setting.
const DefaultQuality = 85

// quality is s.Quality, or the default when it is out of range.
func (s ImageSize) quality() int {
	if s.Quality < 1 || s.Quality > 100 {
		return DefaultQuality
	}
	return s.Quality
}

// Why the stored bytes went as they are, in Sized.Kept and Given.Kept.
const (
	// KeptOriginal: the size asked for is the original (MaxEdge 0).
	KeptOriginal = "original"
	// KeptSmall: it was within the size and upright already.
	KeptSmall = "small"
	// KeptUnreadable: it could not be read (a WebP, a broken file, or one
	// larger than MaxPixels), so it went as stored.
	KeptUnreadable = "unreadable"
)

// Sized is an image at the size a call asked for.
type Sized struct {
	// Data are the bytes to send, and nil when the stored bytes go as
	// they are; Kept says why.
	Data []byte
	// MediaType is the type of Data: image/jpeg for a photo stored as a
	// JPEG, and image/png for a PNG or a GIF.
	MediaType string
	// Width and Height are the size it is sent at, as it is seen; 0 when
	// it could not be read.
	Width, Height int
	// FromWidth and FromHeight are the size it is stored at, as it is
	// seen (a photo turned by its EXIF orientation has its sides traded).
	FromWidth, FromHeight int
	// Kept is empty when Data holds new bytes, and otherwise says why the
	// stored bytes went: original, small or unreadable.
	Kept string
	// Unread says why an unreadable image could not be read.
	Unread string
}

// Shrink returns an image at a size: its long edge at most size.MaxEdge as
// it is seen, never enlarged, a JPEG turned upright by its EXIF
// orientation. A JPEG is written back as a JPEG at size.Quality; a PNG or
// a GIF as a PNG, which keeps transparency and keeps the text of a
// screenshot sharp. An image that needs neither shrinking nor turning, or
// that cannot be read, is not written again: Kept says why. Shrink never
// fails; the same bytes and size always give the same result.
func Shrink(data []byte, media string, size ImageSize) Sized {
	out := Sized{MediaType: media}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		out.Kept, out.Unread = KeptUnreadable, err.Error()
		return out
	}
	orientation := 1
	if format == "jpeg" {
		orientation = jpegOrientation(data)
	}
	w, h := cfg.Width, cfg.Height
	if swapsSides(orientation) {
		w, h = h, w
	}
	out.FromWidth, out.FromHeight, out.Width, out.Height = w, h, w, h
	if size.MaxEdge <= 0 {
		out.Kept = KeptOriginal
		return out
	}
	long := max(w, h)
	if long <= size.MaxEdge && orientation == 1 {
		out.Kept = KeptSmall
		return out
	}
	if size.MaxPixels > 0 && cfg.Width*cfg.Height > size.MaxPixels {
		out.Kept, out.Unread = KeptUnreadable, fmt.Sprintf("it is %d by %d pixels, more than the %d Keystone decodes", cfg.Width, cfg.Height, size.MaxPixels)
		return out
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		out.Kept, out.Unread = KeptUnreadable, err.Error()
		return out
	}
	src := toRGBA(img)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	tw, th := sw, sh
	if long > size.MaxEdge {
		tw, th = scaled(sw, long, size.MaxEdge), scaled(sh, long, size.MaxEdge)
	}
	pic := src
	if tw != sw || th != sh {
		pic = shrinkRGBA(src, tw, th)
	}
	pic = orient(pic, orientation)

	var b bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&b, pic, &jpeg.Options{Quality: size.quality()})
		out.MediaType = "image/jpeg"
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, pic)
		out.MediaType = "image/png"
	}
	if err != nil {
		return Sized{MediaType: media, Width: w, Height: h, FromWidth: w, FromHeight: h, Kept: KeptUnreadable, Unread: "writing it smaller: " + err.Error()}
	}
	out.Data = b.Bytes()
	out.Width, out.Height = pic.Bounds().Dx(), pic.Bounds().Dy()
	out.Kept = ""
	return out
}

// ReadImage reads an image whole, and returns its format, such as png, or why
// it cannot be read. One of more than most pixels is not decoded; 0 or less
// is no limit.
func ReadImage(data []byte, most int) (format string, err error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("it is not a JPEG, a PNG or a GIF that Keystone can read")
	}
	if most > 0 && cfg.Width*cfg.Height > most {
		return "", fmt.Errorf("it is %d by %d pixels, more than the %d Keystone decodes", cfg.Width, cfg.Height, most)
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", errors.New("it is cut short or broken")
	}
	return format, nil
}

// Tokens is about how many tokens an image of w by h pixels costs a model
// that counts perToken pixels a token, and 0 when either is not known.
func Tokens(w, h, perToken int) int {
	if w <= 0 || h <= 0 || perToken <= 0 {
		return 0
	}
	return (w*h + perToken - 1) / perToken
}

// scaled is side shrunk by edge/long, rounded, and at least 1.
func scaled(side, long, edge int) int {
	n := (side*edge + long/2) / long
	if n < 1 {
		return 1
	}
	return n
}

// toRGBA returns img as an RGBA image whose bounds start at 0, 0.
func toRGBA(img image.Image) *image.RGBA {
	if r, ok := img.(*image.RGBA); ok && r.Bounds().Min == (image.Point{}) {
		return r
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// span is the source pixels one output pixel covers along one side: the
// first, and the share of the output pixel each one has. The shares add up
// to one.
type span struct {
	first   int
	weights []float64
}

// spans divides src pixels among dst ones, dst no more than src: output
// pixel i covers source pixels i*src/dst to (i+1)*src/dst, the ones at
// either end in part.
func spans(src, dst int) []span {
	scale := float64(src) / float64(dst)
	out := make([]span, dst)
	for i := range out {
		lo, hi := float64(i)*scale, float64(i+1)*scale
		first, last := int(lo), min(int(math.Ceil(hi)), src)
		ws := make([]float64, 0, last-first)
		for j := first; j < last; j++ {
			ws = append(ws, (math.Min(hi, float64(j+1))-math.Max(lo, float64(j)))/scale)
		}
		out[i] = span{first: first, weights: ws}
	}
	return out
}

// shrinkRGBA scales src down to dw by dh by area averaging: each output
// pixel is the mean of the source pixels it covers, weighted by how much of
// each it covers. It is the right filter for shrinking, with no ringing and
// no pixels skipped, and it needs nothing outside the standard library
// (decision 0985). The RGBA pixels are premultiplied, so transparent edges
// do not darken.
func shrinkRGBA(src *image.RGBA, dw, dh int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	xs, ys := spans(sw, dw), spans(sh, dh)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	row := make([]float64, sw*4)
	for y, ysp := range ys {
		clear(row)
		for k, wy := range ysp.weights {
			off := src.PixOffset(b.Min.X, b.Min.Y+ysp.first+k)
			for i, v := range src.Pix[off : off+sw*4] {
				row[i] += wy * float64(v)
			}
		}
		for x, xsp := range xs {
			var c [4]float64
			for k, wx := range xsp.weights {
				i := (xsp.first + k) * 4
				c[0] += wx * row[i]
				c[1] += wx * row[i+1]
				c[2] += wx * row[i+2]
				c[3] += wx * row[i+3]
			}
			di := dst.PixOffset(x, y)
			for j := range c {
				dst.Pix[di+j] = byte8(c[j])
			}
		}
	}
	return dst
}

// byte8 rounds v to a byte.
func byte8(v float64) byte {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return byte(v + 0.5)
}
