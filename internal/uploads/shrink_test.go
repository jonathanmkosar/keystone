package uploads

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// photoOf is an invented photo, w by h: a smooth blend of colours, as a
// JPEG, with an EXIF orientation when orientation is more than 0.
func photoOf(t *testing.T, w, h, orientation int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 120, 255})
		}
	}
	return jpegOf(t, img, orientation)
}

// halvesOf is an invented JPEG, w by h, red on its left half and blue on
// its right, with an EXIF orientation when orientation is more than 0.
func halvesOf(t *testing.T, w, h, orientation int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{230, 20, 20, 255}
			if x >= w/2 {
				c = color.RGBA{20, 20, 230, 255}
			}
			img.Set(x, y, c)
		}
	}
	return jpegOf(t, img, orientation)
}

func jpegOf(t *testing.T, img image.Image, orientation int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	if orientation <= 0 {
		return data
	}
	return withOrientation(data, orientation, binary.BigEndian)
}

// withOrientation puts an EXIF segment holding one orientation tag right
// after a JPEG's start, as a phone writes it.
func withOrientation(data []byte, orientation int, order binary.ByteOrder) []byte {
	tiff := make([]byte, 8+2+12+4)
	if order == binary.BigEndian {
		copy(tiff, "MM")
	} else {
		copy(tiff, "II")
	}
	order.PutUint16(tiff[2:], 42)
	order.PutUint32(tiff[4:], 8)
	order.PutUint16(tiff[8:], 1)       // one entry
	order.PutUint16(tiff[10:], 0x0112) // orientation
	order.PutUint16(tiff[12:], 3)      // SHORT
	order.PutUint32(tiff[14:], 1)      // one of them
	order.PutUint16(tiff[18:], uint16(orientation))
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(2+len(payload)))
	seg = append(seg, payload...)
	out := append([]byte{}, data[:2]...)
	out = append(out, seg...)
	return append(out, data[2:]...)
}

func decoded(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the bytes sent do not decode: %v", err)
	}
	return img
}

func TestAPhotoIsShrunkToItsLongEdge(t *testing.T) {
	stored := photoOf(t, 2000, 1500, 0)
	got := Shrink(stored, "image/jpeg", ImageSize{MaxEdge: 1024, Quality: 85})
	if got.Data == nil || got.Kept != "" || got.MediaType != "image/jpeg" {
		t.Fatalf("a 2000 by 1500 photo at 1024 came back %+v", got.Kept)
	}
	if got.Width != 1024 || got.Height != 768 || got.FromWidth != 2000 || got.FromHeight != 1500 {
		t.Errorf("sizes %dx%d from %dx%d, want 1024x768 from 2000x1500", got.Width, got.Height, got.FromWidth, got.FromHeight)
	}
	if b := decoded(t, got.Data).Bounds(); b.Dx() != 1024 || b.Dy() != 768 {
		t.Errorf("the bytes are %v", b)
	}
	if len(got.Data) >= len(stored) {
		t.Errorf("the shrunken photo is %d bytes, the stored one %d", len(got.Data), len(stored))
	}
	// A tall photo is held by its height.
	tall := Shrink(photoOf(t, 600, 1200, 0), "image/jpeg", ImageSize{MaxEdge: 768})
	if tall.Width != 384 || tall.Height != 768 {
		t.Errorf("a 600 by 1200 photo at 768 is %dx%d, want 384x768", tall.Width, tall.Height)
	}
	// The same bytes and size give the same bytes.
	again := Shrink(stored, "image/jpeg", ImageSize{MaxEdge: 1024, Quality: 85})
	if !bytes.Equal(again.Data, got.Data) {
		t.Error("shrinking the same photo twice gave different bytes")
	}
}

func TestAnImageIsNeverEnlarged(t *testing.T) {
	small := photoOf(t, 300, 200, 0)
	got := Shrink(small, "image/jpeg", ImageSize{MaxEdge: 1024})
	if got.Data != nil || got.Kept != KeptSmall || got.Width != 300 || got.Height != 200 || got.MediaType != "image/jpeg" {
		t.Errorf("a 300 by 200 photo at 1024 came back %+v, want it kept as stored", got)
	}
	edge := Shrink(photoOf(t, 1024, 700, 0), "image/jpeg", ImageSize{MaxEdge: 1024})
	if edge.Data != nil || edge.Kept != KeptSmall {
		t.Errorf("a photo exactly at the limit came back %q", edge.Kept)
	}
	original := Shrink(photoOf(t, 2000, 1500, 0), "image/jpeg", ImageSize{MaxEdge: 0})
	if original.Data != nil || original.Kept != KeptOriginal || original.Width != 2000 {
		t.Errorf("at 0 a photo came back %+v, want it as stored", original)
	}
}

func TestAPhoneSidewaysPhotoIsTurnedUpright(t *testing.T) {
	// Stored 400 by 200, red then blue, and tagged to be turned a quarter
	// clockwise: seen as 200 by 400, red on top.
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		stored := withOrientation(halvesOf(t, 400, 200, 0), 6, order)
		if o := jpegOrientation(stored); o != 6 {
			t.Fatalf("the orientation read is %d, want 6", o)
		}
		got := Shrink(stored, "image/jpeg", ImageSize{MaxEdge: 100})
		if got.Width != 50 || got.Height != 100 || got.FromWidth != 200 || got.FromHeight != 400 {
			t.Fatalf("sizes %dx%d from %dx%d, want 50x100 from 200x400", got.Width, got.Height, got.FromWidth, got.FromHeight)
		}
		img := decoded(t, got.Data)
		if b := img.Bounds(); b.Dx() != 50 || b.Dy() != 100 {
			t.Fatalf("the bytes are %v", b)
		}
		top, bottom := rgbaAt(img, 25, 10), rgbaAt(img, 25, 90)
		if top.R < 150 || top.B > 100 || bottom.B < 150 || bottom.R > 100 {
			t.Errorf("the top is %v and the bottom %v, want red over blue", top, bottom)
		}
	}
	// Small enough, but sideways: turned, at its own size.
	turned := Shrink(halvesOf(t, 40, 20, 6), "image/jpeg", ImageSize{MaxEdge: 1024})
	if turned.Data == nil || turned.Kept != "" || turned.Width != 20 || turned.Height != 40 {
		t.Errorf("a small sideways photo came back %+v, want it turned", turned)
	}
	// A JPEG with no EXIF reads as upright.
	if o := jpegOrientation(halvesOf(t, 8, 8, 0)); o != 1 {
		t.Errorf("no EXIF read as %d", o)
	}
}

func rgbaAt(img image.Image, x, y int) color.RGBA {
	r, g, b, a := img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y).RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

func TestEachOrientationShowsTheStoredCornerWhereEXIFSays(t *testing.T) {
	// A 3 by 2 image whose top-left pixel is marked. EXIF says where that
	// corner is seen: 1 top left, 2 top right, 3 bottom right, 4 bottom
	// left, 5 top left, 6 top right, 7 bottom right, 8 bottom left; 5 to 8
	// trade the sides.
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	mark := color.RGBA{200, 10, 10, 255}
	src.Set(0, 0, mark)
	want := map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}}
	for o := 1; o <= 8; o++ {
		got := orient(src, o)
		w, h := 3, 2
		if swapsSides(o) {
			w, h = 2, 3
		}
		if b := got.Bounds(); b.Dx() != w || b.Dy() != h {
			t.Errorf("orientation %d: %v, want %dx%d", o, b, w, h)
			continue
		}
		at := want[o]
		if got.RGBAAt(at.X, at.Y) != mark {
			t.Errorf("orientation %d: the marked corner is not at %v", o, at)
		}
	}
}

func TestShrinkingAveragesWhatEachPixelCovers(t *testing.T) {
	// A one-pixel checkerboard halves to grey: every pixel is seen, none
	// skipped, as a nearest-pixel scaler would.
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			v := uint8(0)
			if (x+y)%2 == 0 {
				v = 255
			}
			src.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	got := shrinkRGBA(src, 2, 2)
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			if c := got.RGBAAt(x, y); c.R < 126 || c.R > 129 || c.A != 255 {
				t.Errorf("pixel %d,%d is %v, want mid grey", x, y, c)
			}
		}
	}
	// Each output pixel's shares add up to one, at an uneven ratio too.
	for _, sp := range spans(1000, 333) {
		sum := 0.0
		for _, w := range sp.weights {
			sum += w
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Fatalf("a span's shares add up to %v", sum)
		}
	}
}

func TestAPNGStaysAPNGAndKeepsItsTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2000, 1000))
	for y := 0; y < 1000; y++ {
		for x := 0; x < 2000; x++ {
			if x < 1000 {
				img.Set(x, y, color.NRGBA{10, 150, 10, 255})
			} // the right half is clear
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	got := Shrink(b.Bytes(), "image/png", ImageSize{MaxEdge: 500, Quality: 85})
	if got.MediaType != "image/png" || got.Width != 500 || got.Height != 250 {
		t.Fatalf("a PNG came back as %s %dx%d", got.MediaType, got.Width, got.Height)
	}
	out := decoded(t, got.Data)
	if c := rgbaAt(out, 400, 100); c.A != 0 {
		t.Errorf("the clear half is %v, want it clear", c)
	}
	if c := rgbaAt(out, 100, 100); c.A != 255 || c.G < 140 {
		t.Errorf("the green half is %v", c)
	}
}

func TestAnImageThatCannotBeReadGoesAsStored(t *testing.T) {
	// The start of an invented WebP, which the standard library does not
	// decode, and a JPEG cut short.
	webp := append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 40)...)
	broken := photoOf(t, 2000, 1500, 0)[:600]
	for name, data := range map[string][]byte{"webp": webp, "cut short": broken} {
		got := Shrink(data, "image/webp", ImageSize{MaxEdge: 1024})
		if got.Data != nil || got.Kept != KeptUnreadable || got.Unread == "" || got.MediaType != "image/webp" {
			t.Errorf("%s came back %+v, want it as stored with a reason", name, got)
		}
	}
	// One with more pixels than the install decodes goes as stored too.
	big := Shrink(photoOf(t, 400, 300, 0), "image/jpeg", ImageSize{MaxEdge: 100, MaxPixels: 1000})
	if big.Data != nil || big.Kept != KeptUnreadable || big.FromWidth != 400 {
		t.Errorf("an image past image_max_pixels came back %+v", big)
	}
}

func TestTokensAreAnEstimateFromPixels(t *testing.T) {
	if n := Tokens(4032, 3024, 1024); n < 11900 || n > 12000 {
		t.Errorf("a full phone photo at 32 by 32 a token is %d tokens, want about 12,000", n)
	}
	if n := Tokens(1024, 768, 1024); n != 768 {
		t.Errorf("1024 by 768 is %d tokens, want 768", n)
	}
	if Tokens(0, 10, 750) != 0 || Tokens(10, 10, 0) != 0 {
		t.Error("an unknown size or rate gives an estimate")
	}
}

// bigOptions take a photo larger than the tests' usual limit.
func bigOptions() Options {
	o := testOptions()
	o.MaxBytes = 8 << 20
	return o
}

func TestEachSizeIsKeptSoEveryCallSendsTheSameBytes(t *testing.T) {
	_, s, _ := stores(t)
	chatID := newChat(t, s)
	stored := photoOf(t, 1600, 1200, 6)
	up, _, err := Add(bg, s, bigOptions(), chatID, "harbour-at-dusk.jpg", stored)
	if err != nil {
		t.Fatal(err)
	}
	branch := []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{text("What is this?"), BlockOf(up)}}}
	src := ChatSource(bg, s, chatID)
	size := ImageSize{MaxEdge: 512, Quality: 80, PixelsPerToken: 1024}

	first := Prepare(branch, 0, Route{Sees: true, Image: size}, testWords, src)
	sent := first.Messages[0].Blocks[1]
	if sent.Type != seam.BlockImage || sent.MediaType != "image/jpeg" || len(sent.Data) == 0 {
		t.Fatalf("the image went as %+v", sent.Type)
	}
	if b := decoded(t, sent.Data).Bounds(); b.Dx() != 384 || b.Dy() != 512 {
		t.Errorf("the image went at %v, want 384x512, upright", b)
	}
	g := first.Call.Items[0]
	if g.Width != 384 || g.Height != 512 || g.FromWidth != 1200 || g.FromHeight != 1600 || g.Tokens != 192 || g.Kept != "" {
		t.Errorf("the record says %+v", g)
	}
	if n := variantRows(t, s, up.ID); n != 1 {
		t.Errorf("%d sizes are kept, want 1", n)
	}

	// The next call reads the kept bytes: set them to others, and those go.
	other := photoOf(t, 20, 10, 0)
	if _, err := s.DB().Exec("UPDATE upload_variants SET data = ? WHERE hash = ?", other, up.ID); err != nil {
		t.Fatal(err)
	}
	second := Prepare(branch, 0, Route{Sees: true, Image: size}, testWords, src)
	if !bytes.Equal(second.Messages[0].Blocks[1].Data, other) {
		t.Error("the second call did not send the kept bytes")
	}
	if _, err := s.DB().Exec("DELETE FROM upload_variants"); err != nil {
		t.Fatal(err)
	}
	third := Prepare(branch, 0, Route{Sees: true, Image: size}, testWords, src)
	if !bytes.Equal(third.Messages[0].Blocks[1].Data, sent.Data) {
		t.Error("made again, the image is not the same bytes")
	}

	// Another size is kept beside it; the original is a row with no bytes.
	Prepare(branch, 0, Route{Sees: true, Image: ImageSize{MaxEdge: 1024, Quality: 80}}, testWords, src)
	whole := Prepare(branch, 0, Route{Sees: true}, testWords, src)
	if !bytes.Equal(whole.Messages[0].Blocks[1].Data, stored) || whole.Call.Items[0].Kept != KeptOriginal {
		t.Error("at 0 the stored bytes did not go")
	}
	if n := variantRows(t, s, up.ID); n != 3 {
		t.Errorf("%d sizes are kept, want 3", n)
	}
	// The stored upload is as it came.
	if now, _ := Read(s, up.ID); !bytes.Equal(now, stored) {
		t.Error("the stored photo was changed")
	}
}

func variantRows(t *testing.T, s *tenant.Store, id string) int {
	t.Helper()
	var n int
	if err := s.DB().QueryRow("SELECT count(*) FROM upload_variants WHERE hash = ?", id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTheSizesGoWithTheLastUploadOfTheirBytes(t *testing.T) {
	_, s, _ := stores(t)
	first, second := newChat(t, s), newChat(t, s)
	stored := photoOf(t, 1200, 900, 0)
	var ups []Upload
	for _, chatID := range []string{first, second} {
		up, _, err := Add(bg, s, bigOptions(), chatID, "invented-garden.jpg", stored)
		if err != nil {
			t.Fatal(err)
		}
		ups = append(ups, up)
	}
	branch := []seam.Message{{Role: seam.RoleUser, Blocks: []seam.Block{text("And this?"), BlockOf(ups[0])}}}
	Prepare(branch, 0, Route{Sees: true, Image: ImageSize{MaxEdge: 300}}, testWords, ChatSource(bg, s, first))
	if n := variantRows(t, s, ups[0].ID); n != 1 {
		t.Fatalf("%d sizes kept, want 1", n)
	}
	// The second chat still holds the same bytes, so its size stays.
	if err := Remove(bg, s, first, ups[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := variantRows(t, s, ups[0].ID); n != 1 {
		t.Errorf("after one of two uploads went, %d sizes are kept, want 1", n)
	}
	// Deleting the chat of the last one takes its sizes too.
	if err := chat.Delete(s, second); err != nil {
		t.Fatal(err)
	}
	if n := variantRows(t, s, ups[0].ID); n != 0 {
		t.Errorf("after the last upload went with its chat, %d sizes are kept", n)
	}
}
