package turn

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/uploads"
)

// cloudSight is an invented hosted model that can see. Its stand-in
// answers on this machine, as every test's does.
var cloudSight = models.Model{
	Name: "cloud-sight", Label: "Cloud Sight", Adapter: models.AdapterChatCompletions, Endpoint: "http://localhost:8083/v1",
	ProviderModel: "cloud-sight-1", ContextWindow: 16384, OutputLimit: 1024, Class: models.ClassHosted,
	Capabilities: []models.Capability{models.CapTools, models.CapVision},
}

func TestTheLongEdgeIsChosenByEachModelsClass(t *testing.T) {
	lim := imageLimits{local: 1024, hosted: 1568}
	for class, want := range map[models.Class]int{models.ClassLocal: 1024, models.ClassHosted: 1568, models.ClassTrusted: 1568} {
		if got := imageEdge(models.Model{Class: class}, lim); got != want {
			t.Errorf("a %s model's edge is %d, want %d", class, got, want)
		}
	}
	for _, c := range []struct {
		edges []int
		want  int
	}{
		{nil, 0}, {[]int{0}, 0}, {[]int{1568}, 1568}, {[]int{1568, 1024}, 1024}, {[]int{0, 1024}, 1024}, {[]int{0, 0}, 0},
	} {
		if got := leastEdge(c.edges); got != c.want {
			t.Errorf("the least of %v is %d, want %d", c.edges, got, c.want)
		}
	}
	// A call is built for its whole route: a hosted model with a local one
	// behind it gets the local limit, and a route all at 0 sends as stored.
	route := []models.Model{cloudSight, sightModel}
	if got := routeImageEdge(route, lim); got != 1024 {
		t.Errorf("a hosted then local route's edge is %d, want 1024", got)
	}
	if got := routeImageEdge(route, imageLimits{local: 0, hosted: 1568}); got != 1568 {
		t.Errorf("with local sent as stored, the route's edge is %d, want 1568", got)
	}
	if got := routeImageEdge(route, imageLimits{}); got != 0 {
		t.Errorf("with both sent as stored, the route's edge is %d", got)
	}
}

// photo is an invented photo, w by h, as a JPEG.
func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 255 / w), 90, uint8(y * 255 / h), 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sizeOf(t *testing.T, data []byte) image.Point {
	t.Helper()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("an image sent does not decode: %v", err)
	}
	return image.Pt(cfg.Width, cfg.Height)
}

// The item's proof through a turn: a photo larger than the limit reaches
// the model with its long edge at the limit for the model's class, as the
// same bytes on every later turn; at 0 it goes as stored; the stored
// upload is untouched; the record says the size it went at.
func TestAPhotoGoesToEachModelAtItsClasssSize(t *testing.T) {
	g := newRig(t)
	ears := &sightEars{sent: map[string][]seam.Request{}}
	g.extra = adapters.Set{models.AdapterChatCompletions: ears.build}
	g.addModels(sightModel, cloudSight)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.set(tenantsettings.Person, KeyFallbackModels, "")
	sv := g.serve(nil)
	chatID := sv.newChat(g.ordinary.ID)
	stored := photo(t, 1600, 1200)
	var up uploads.Upload
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		o := uploads.Options{MaxBytes: 8 << 20, ImageTypes: []string{"image/jpeg"}, TextExtensions: []string{".txt"}}
		var err error
		if up, _, err = uploads.Add(context.Background(), s, o, chatID, "invented-quay.jpg", stored); err != nil {
			t.Fatal(err)
		}
	})
	ctx := context.Background()

	// 1. A local model, at the shipped 1024.
	_, turnID, _ := sendBlocks(t, sv, chatID, sightModel.Name, asked("What is in the photo?"), uploads.BlockOf(up))
	heard := ears.of(sightModel.Name)
	if len(heard) != 1 {
		t.Fatalf("the local model was called %d times", len(heard))
	}
	first := imageData(heard[0])
	if got := sizeOf(t, first); got != image.Pt(1024, 768) {
		t.Errorf("the local model was sent the photo at %v, want 1024x768", got)
	}
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		calls, err := uploads.Calls(ctx, s, turnID)
		if err != nil || len(calls) != 1 || len(calls[0].Call.Items) != 1 {
			t.Fatalf("the record: %+v, %v", calls, err)
		}
		it := calls[0].Call.Items[0]
		if it.Width != 1024 || it.Height != 768 || it.FromWidth != 1600 || it.FromHeight != 1200 || it.Tokens != 768 {
			t.Errorf("the record says %+v", it)
		}
	})

	// 2. A later turn sends the photo again, as the same bytes.
	sendBlocks(t, sv, chatID, sightModel.Name, asked("And the sky?"))
	heard = ears.of(sightModel.Name)
	if len(heard) != 2 || !bytes.Equal(imageData(heard[1]), first) {
		t.Errorf("the second turn did not send the photo as the same bytes")
	}

	// 3. A hosted model, at the person's own cloud size.
	g.set(tenantsettings.Person, uploads.SettingImageMaxEdgeHosted, "600")
	sendBlocks(t, sv, chatID, cloudSight.Name, asked("Describe it once more."))
	cloud := ears.of(cloudSight.Name)
	if len(cloud) != 1 {
		t.Fatalf("the hosted model was called %d times", len(cloud))
	}
	if got := sizeOf(t, imageData(cloud[0])); got != image.Pt(600, 450) {
		t.Errorf("the hosted model was sent the photo at %v, want 600x450", got)
	}

	// 4. At 0 the local model is sent the photo as stored.
	g.set(tenantsettings.Person, uploads.SettingImageMaxEdgeLocal, "0")
	sendBlocks(t, sv, chatID, sightModel.Name, asked("Once more, whole."))
	heard = ears.of(sightModel.Name)
	if !bytes.Equal(imageData(heard[len(heard)-1]), stored) {
		t.Error("at 0 the local model was not sent the stored photo")
	}
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		if now, err := uploads.Read(s, up.ID); err != nil || !bytes.Equal(now, stored) {
			t.Errorf("the stored photo was changed: %v", err)
		}
	})
}
