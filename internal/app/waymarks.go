package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"keystone/internal/api"
	"keystone/internal/knowledge/waymarks/keeper"
	"keystone/internal/tenant"
	"keystone/internal/waymarksweb"
)

// keepWaymarks runs a Waymarks for each person who has none, when the
// install's knowledge.waymarks_for_everyone is on (P12-06). They stop with
// the turn runner. It returns nil when it is off.
func (c Config) keepWaymarks(log *api.Log) *keeper.Keeper {
	if !c.Waymarks.On {
		return nil
	}
	k := keeper.New(keeper.Options{Install: c.Install, Config: c.Waymarks, Logf: log.Printf,
		Connect: func(ctx context.Context, s *tenant.Store, address, token string) error {
			out, err := c.wiki.Connect(ctx, s, "waymarks", address, token, false)
			if err == nil && !out.Store.Answers {
				err = errors.New(out.Store.Problem)
			}
			return err
		}})
	c.runner.Go(k.Run)
	return k
}

// instances is the Waymarks Keystone runs, or nil when it runs none.
func (c Config) instances() waymarksweb.Instances {
	if c.waymarks == nil {
		return nil
	}
	return c.waymarks
}

// withWaymarksPages serves Waymarks' own pages beside the API.
func withWaymarksPages(h http.Handler, of waymarksweb.Instances) http.Handler {
	pages := waymarksweb.Pages(of)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == waymarksweb.Base || strings.HasPrefix(r.URL.Path, waymarksweb.Base+"/") {
			pages.ServeHTTP(w, r)
			return
		}
		h.ServeHTTP(w, r)
	})
}
