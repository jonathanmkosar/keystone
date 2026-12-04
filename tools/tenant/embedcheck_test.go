package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/knowledge"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/settings"
)

// Every model and vector here is invented.

type stubEmbedder struct {
	vectors [][]float32
	err     error
}

func (e stubEmbedder) Embed(_ context.Context, req seam.EmbedRequest) (seam.EmbedResponse, error) {
	if e.err != nil {
		return seam.EmbedResponse{}, e.err
	}
	return seam.EmbedResponse{Model: req.Model, Vectors: e.vectors}, nil
}

func opens(e seam.Embedder) func(context.Context, *tenant.Store, string) (models.Model, seam.Embedder, error) {
	return func(_ context.Context, _ *tenant.Store, name string) (models.Model, seam.Embedder, error) {
		return models.Model{Name: name, Label: "Invented embeddings", Adapter: models.AdapterFake, Class: models.ClassLocal, ProviderModel: "invented-embed-1"}, e, nil
	}
}

func TestTheCheckSaysWhatTheEngineAnswered(t *testing.T) {
	in, id := testInstall(t)
	s := mustStore(t, in, id)
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	e := stubEmbedder{vectors: [][]float32{{1, 0, 0}, {0.8, 0.6, 0}, {0, 0, 1}}}
	if err := checkModel(context.Background(), s, reg, "invented-embed", &out, opens(e)); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"Model    invented-embed (Invented embeddings)",
		"Its vectors are named invented-embed-1.",
		"3 vectors of 3 numbers, of length 1.000.",
		"score 0.80, an unrelated one 0.00.",
		"Store    there is no knowledge store",
		"Refresh  none",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the check does not say %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "wrong way round") {
		t.Errorf("vectors that carry meaning were called wrong:\n%s", got)
	}
}

func TestTheCheckFailsWhenTheEngineDoesNot(t *testing.T) {
	in, id := testInstall(t)
	s := mustStore(t, in, id)
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	for name, e := range map[string]stubEmbedder{
		"an error":       {err: errors.New("the engine is still loading")},
		"a short answer": {vectors: [][]float32{{1, 0}}},
		"all zeros":      {vectors: [][]float32{{0, 0}, {0, 0}, {0, 0}}},
	} {
		var out bytes.Buffer
		if err := checkModel(context.Background(), s, reg, "invented-embed", &out, opens(e)); err == nil {
			t.Errorf("%s: the check passed:\n%s", name, out.String())
		}
		if !strings.Contains(out.String(), "Engine   did not answer with vectors") {
			t.Errorf("%s: the check does not say the engine failed:\n%s", name, out.String())
		}
		if strings.Contains(out.String(), "Store ") {
			t.Errorf("%s: the store was asked after the engine failed:\n%s", name, out.String())
		}
	}
}

func TestVectorsThatDoNotCarryMeaningAreCalledOut(t *testing.T) {
	line := engineLine([][]float32{{1, 0}, {0, 1}, {1, 0}}, 40*time.Millisecond)
	if !strings.Contains(line, "wrong way round") {
		t.Errorf("like sentences scored under unlike ones, and the line says: %s", line)
	}
}

// unreadable is a store that takes vectors and whose pages cannot be read,
// as a Waymarks that knows the embedder's token and refuses the reader's.
type unreadable struct {
	knowledge.Store
	marker bool
	err    error
}

func (u unreadable) Capabilities() knowledge.Capabilities {
	return knowledge.Capabilities{PageVectors: true, CatalogMarker: u.marker}
}

func (u unreadable) CatalogMarker(context.Context) (string, error) { return "invented-marker", u.err }

// The store line says when the store cannot be read, since the refresh
// reads each page before it makes its vector (decision 1018); it adds
// nothing for a store that reads, or one that cannot say cheaply.
func TestTheCheckSaysWhenTheStoreCannotBeRead(t *testing.T) {
	ctx := context.Background()
	refused := errors.New("knowledge: the store is unavailable: Waymarks refused the token: the token is not known")
	got := readLine(ctx, unreadable{marker: true, err: refused})
	for _, want := range []string{"But its pages cannot be read, so no vector will be made", "refused the token"} {
		if !strings.Contains(got, want) {
			t.Errorf("the line does not say %q: %q", want, got)
		}
	}
	if got := readLine(ctx, unreadable{marker: true}); got != "" {
		t.Errorf("a store that reads added %q", got)
	}
	if got := readLine(ctx, unreadable{marker: false, err: refused}); got != "" {
		t.Errorf("a store with no catalog marker was asked: %q", got)
	}
}
