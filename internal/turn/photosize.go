package turn

import (
	"context"
	"sync"

	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/uploads"
)

// This file decides how large an image upload goes into a call (P9-06):
// the long edge by the class of each model the call may reach, from the
// person's settings, and the smallest of them for the whole route, since a
// call is built once for every model of its route. internal/uploads
// shrinks the image and keeps each size. Decision 0986.

// imageLimits are the person's long edges by class: uploads.
// image_max_edge_local and uploads.image_max_edge_hosted. 0 is no limit.
type imageLimits struct {
	local, hosted int
}

// imageEdge is the long edge an image goes at to one model: a local
// model's limit for class local, and the hosted limit for hosted and
// trusted (a trusted model runs somewhere else, and its provider's limits
// are a hosted provider's). 0 sends it as stored.
//
// A registry entry's own image_max_edge, when the model registry has one,
// is to win here over the class's limit: this is the one place it plugs
// in.
func imageEdge(m models.Model, lim imageLimits) int {
	if m.Class == models.ClassLocal {
		return lim.local
	}
	return lim.hosted
}

// leastEdge is the smallest of the edges above 0, and 0 (send as stored)
// only when every one is 0 or there are none.
func leastEdge(edges []int) int {
	least := 0
	for _, e := range edges {
		if e > 0 && (least == 0 || e < least) {
			least = e
		}
	}
	return least
}

// routeModels are the models one call may reach: a route's, or the one
// model a provider that is not a route was opened for.
func routeModels(p seam.Provider, m models.Model) []models.Model {
	if route, ok := p.(interface{ Models() []models.Model }); ok {
		if all := route.Models(); len(all) > 0 {
			return all
		}
	}
	return []models.Model{m}
}

// routeImageEdge is the long edge for a call to these models.
func routeImageEdge(all []models.Model, lim imageLimits) int {
	edges := make([]int, 0, len(all))
	for _, x := range all {
		edges = append(edges, imageEdge(x, lim))
	}
	return leastEdge(edges)
}

// imageSize reads the person's settings for how large an image goes into
// one call to a provider, whose first model is m.
func (r *Runner) imageSize(ctx context.Context, s *tenant.Store, p seam.Provider, m models.Model) uploads.ImageSize {
	lim := imageLimits{
		local:  r.number(ctx, s, uploads.SettingImageMaxEdgeLocal),
		hosted: r.number(ctx, s, uploads.SettingImageMaxEdgeHosted),
	}
	perToken := uploads.SettingImagePixelsPerTokenHosted
	if m.Class == models.ClassLocal {
		perToken = uploads.SettingImagePixelsPerTokenLocal
	}
	return uploads.ImageSize{
		MaxEdge:        routeImageEdge(routeModels(p, m), lim),
		Quality:        r.number(ctx, s, uploads.SettingImageQuality),
		MaxPixels:      r.number(ctx, s, uploads.SettingImageMaxPixels),
		PixelsPerToken: r.number(ctx, s, perToken),
	}
}

// loggedUnreadable holds the images already logged as unreadable, by
// tenant and upload, so one is logged once while the server runs and not at
// every call of every turn that sends it.
var loggedUnreadable sync.Map

// logUnreadable logs, once, that an image upload could not be read to be
// shrunk, and went as stored.
func (r *Runner) logUnreadable(s *tenant.Store, t row, g uploads.Given) {
	if _, seen := loggedUnreadable.LoadOrStore(s.TenantID()+"/"+g.ID, true); seen {
		return
	}
	r.logf("turns: %s turn %s: the image %s could not be shrunk and went as stored: %s", t.requestID, t.ID, g.ID, g.Unread)
}
