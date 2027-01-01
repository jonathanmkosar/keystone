package turn

import (
	"context"
	"errors"

	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/uploads"
)

// The pictures tools return (P7-13). One is kept as an upload of the chat and
// named in the tool's result, so from there on it is readied, shrunk, withheld
// and deleted as a photo the person added is (uploads.go).

// pictureKeeper keeps the pictures of one tool's call with the turn's chat.
func (r *Runner) pictureKeeper(s *tenant.Store, t row, tool string) func(context.Context, tools.Picture) (seam.Block, error) {
	return func(ctx context.Context, p tools.Picture) (seam.Block, error) {
		failed := func(err error) (seam.Block, error) {
			r.logf("turns: %s turn %s: keeping a picture %s returned: %v", t.requestID, t.ID, tool, err)
			return seam.Block{}, errors.New("it could not be kept")
		}
		o, err := uploads.ReadOptions(func(key string) (string, bool) { return r.setting(ctx, s, key), true })
		if err != nil {
			return failed(err)
		}
		o.TextExtensions, o.DocumentTypes = nil, nil // a picture, and no other file
		// One that does not read would go to the provider as it is, be
		// refused, and be refused again with every later message of the chat.
		format, err := uploads.ReadImage(p.Data, r.number(ctx, s, uploads.SettingImageMaxPixels))
		if err != nil {
			return seam.Block{}, err
		}
		up, _, err := uploads.Add(ctx, s, o, t.ChatID, tool+"."+format, p.Data)
		if errors.Is(err, uploads.ErrRefused) {
			return seam.Block{}, errors.New("it is of a kind or a size Keystone does not take")
		}
		if err != nil {
			return failed(err)
		}
		return uploads.BlockOf(up), nil
	}
}

// took notes that a step's results hold an image.
func (tm *turnMedia) took(results []seam.Block) {
	if tm != nil && holdsImage(results) {
		tm.earlier, tm.returned = true, true
	}
}

// goSeeing plans the turn's route again once a tool has returned an image, as
// it is planned for one in an earlier message: a model that sees keeps behind
// it only fallbacks that see. Without this a single fallback that cannot would
// have the image left out of a call to a model that can. The model stays the
// same, and one that cannot see goes on without the image.
func (r *Runner) goSeeing(ctx context.Context, s *tenant.Store, t row, on opened) opened {
	if t.media == nil || !t.media.returned {
		return on
	}
	t.media.returned = false
	if !on.m.Has(models.CapVision) || everyHas(on.p, on.m, models.CapVision) {
		return on
	}
	m, p, secrets, failure := r.routedChat(ctx, s, t, on.m.Name)
	if failure != nil || m.Name != on.m.Name {
		r.logf("turns: %s turn %s: no route that sees could be opened, so a tool's image is left out", t.requestID, t.ID)
		return on
	}
	return opened{m, p, secrets}
}
