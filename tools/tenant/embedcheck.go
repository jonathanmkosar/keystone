package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/embedding"
	"github.com/jonathanmkosar/keystone/internal/knowledge"
	_ "github.com/jonathanmkosar/keystone/internal/knowledge/builtin"  // the stores the check can open
	_ "github.com/jonathanmkosar/keystone/internal/knowledge/waymarks" // as cmd/keystone/stores.go does
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/settings"
)

// "tenant model check <tenant-id> <name>" says where the chain of an
// embedding model stands, a line for each side: the registry entry, the
// engine that makes the vectors, the knowledge store that keeps them, and
// the last refresh. It sends three invented sentences and nothing of the
// person's, stores nothing, and prints no key and no vector.

// checkTexts are the sentences the check sends. The first two say one
// thing in other words and the third is about something else, so a model
// that works scores the first pair well above the others.
var checkTexts = []string{
	"The ferry to the island leaves at nine in the morning.",
	"The boat to the island departs at 9 am.",
	"A sourdough starter is fed with flour and water.",
}

// checkTimeout is how long the whole check may take. It is the tool's own
// and no setting: nothing in the server waits on it.
const checkTimeout = time.Minute

// checkNeeded is how many waiting pages the check asks the store for: enough
// to say "some", never the whole list.
const checkNeeded = 25

// checkModel runs the check and writes its lines. open makes the embedder
// of the entry named, so a test can hand in the fake.
func checkModel(ctx context.Context, s *tenant.Store, reg []settings.Setting, name string, out io.Writer, open func(context.Context, *tenant.Store, string) (models.Model, seam.Embedder, error)) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	m, e, err := open(ctx, s, name)
	if err != nil {
		return err
	}
	vectorModel := embedding.VectorModel(m)
	fmt.Fprintf(out, "Model    %s (%s): the %s adapter, class %s. Its vectors are named %s.\n", m.Name, m.Label, m.Adapter, m.Class, vectorModel)

	started := time.Now()
	resp, err := e.Embed(ctx, seam.EmbedRequest{Model: m.Name, Texts: checkTexts})
	took := time.Since(started).Round(time.Millisecond)
	if err == nil {
		err = seam.ValidateEmbedResponse(seam.EmbedRequest{Model: m.Name, Texts: checkTexts}, resp)
	}
	if err != nil {
		fmt.Fprintf(out, "Engine   did not answer with vectors after %s: %v\n", took, err)
		return fmt.Errorf("the engine side of %s is not working", m.Name)
	}
	fmt.Fprintf(out, "Engine   %s\n", engineLine(resp.Vectors, took))

	fmt.Fprintf(out, "Store    %s\n", storeLine(ctx, s, reg, vectorModel))
	fmt.Fprintf(out, "Refresh  %s\n", refreshLine(ctx, s, reg))
	return nil
}

// engineLine says what came back: how many vectors, their size, their
// length, and how alike the like and the unlike sentences scored.
func engineLine(v [][]float32, took time.Duration) string {
	size := 0
	if len(v) > 0 {
		size = len(v[0])
	}
	line := fmt.Sprintf("answered in %s with %d vectors of %d numbers, of length %.3f.", took, len(v), size, length(v[0]))
	if len(v) >= 3 {
		like, unlike := cosine(v[0], v[1]), cosine(v[0], v[2])
		line += fmt.Sprintf(" Two sentences that say one thing score %.2f, an unrelated one %.2f.", like, unlike)
		if like <= unlike {
			line += " That is the wrong way round: these vectors do not carry meaning."
		}
	}
	return line
}

// storeLine says whether the person's knowledge store takes vectors of
// this model, and how many pages wait for one.
func storeLine(ctx context.Context, s *tenant.Store, reg []settings.Setting, vectorModel string) string {
	adapter, err := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter)
	if err != nil {
		return fmt.Sprintf("could not be read: %v", err)
	}
	if adapter == "" || adapter == knowledge.None {
		return "there is no knowledge store, so there is nothing to make vectors of."
	}
	ks, err := knowledge.Open(ctx, adapter, s)
	if err != nil {
		return fmt.Sprintf("%s could not be opened: %v", adapter, err)
	}
	defer ks.Close()
	if !ks.Capabilities().PageVectors {
		return fmt.Sprintf("%s takes no vectors as it is set up. For Waymarks, the vault needs an embedder token: tenant secret set %s knowledge.waymarks.embedder", adapter, s.TenantID())
	}
	needs, err := ks.VectorsNeeded(ctx, vectorModel, checkNeeded)
	if err != nil {
		return fmt.Sprintf("%s takes vectors, but would not list the pages that need one of %s: %v", adapter, vectorModel, err)
	}
	switch n := len(needs); {
	case n == 0:
		return fmt.Sprintf("%s takes vectors of %s, and no page is waiting for one.", adapter, vectorModel) + readLine(ctx, ks)
	case n >= checkNeeded:
		return fmt.Sprintf("%s takes vectors of %s, and at least %d pages are waiting for one.", adapter, vectorModel, n) + readLine(ctx, ks)
	default:
		return fmt.Sprintf("%s takes vectors of %s, and %d pages are waiting for one.", adapter, vectorModel, n) + readLine(ctx, ks)
	}
}

// readLine says so when a store that takes vectors cannot be read. A page
// is read before its vector is made, in Waymarks under the reader's token
// and not the embedder's, so a reader Waymarks refuses stops every refresh
// while the line above still looks well (decision 1018).
func readLine(ctx context.Context, ks knowledge.Store) string {
	if !ks.Capabilities().CatalogMarker {
		return ""
	}
	if _, err := ks.CatalogMarker(ctx); err != nil {
		return fmt.Sprintf(" But its pages cannot be read, so no vector will be made and recall finds nothing: %v", err)
	}
	return ""
}

// refreshLine says when the background refresh last ran and what it said.
func refreshLine(ctx context.Context, s *tenant.Store, reg []settings.Setting) string {
	adapter, err := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter)
	if err != nil || adapter == "" || adapter == knowledge.None {
		return "none: there is no knowledge store."
	}
	st, ok, err := embedding.Load(ctx, s, adapter)
	if err != nil {
		return fmt.Sprintf("could not be read: %v", err)
	}
	if !ok {
		return "has not run yet for this store."
	}
	if st.Note == "" {
		return fmt.Sprintf("last ran %s.", st.At.Local().Format("2006-01-02 15:04"))
	}
	return fmt.Sprintf("last ran %s. %s", st.At.Local().Format("2006-01-02 15:04"), st.Note)
}

func length(v []float32) float64 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	return math.Sqrt(sum)
}

func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
	}
	la, lb := length(a), length(b)
	if la == 0 || lb == 0 {
		return 0
	}
	return dot / (la * lb)
}

// realEmbedder opens an entry with the adapters the server uses.
func realEmbedder(reg []settings.Setting) func(context.Context, *tenant.Store, string) (models.Model, seam.Embedder, error) {
	return func(ctx context.Context, s *tenant.Store, name string) (models.Model, seam.Embedder, error) {
		set, err := adapters.Real(reg)
		if err != nil {
			return models.Model{}, nil, err
		}
		return adapters.OpenEmbedder(ctx, s, set, name)
	}
}
