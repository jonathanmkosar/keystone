package app

import (
	"context"
	"errors"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adminview"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools/web"
)

// The admin's web search providers (P7-08). The admin's view cannot import
// the web tools, so it is handed their functions here, over its own plain
// types; a refusal keeps its kind across. Nothing here returns a key.

// searchOptions are the web tools' functions on the install's providers in
// the data folder in.
func searchOptions(in *tenant.Install) adminview.SearchOptions {
	open := func() (*web.Install, error) {
		if in == nil {
			return nil, errors.New("no data folder")
		}
		return web.OpenInstall(in)
	}
	return adminview.SearchOptions{
		List: func(ctx context.Context) ([]adminview.SearchKept, error) {
			inst, err := open()
			if err != nil {
				return nil, err
			}
			views, err := inst.List(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]adminview.SearchKept, 0, len(views))
			for _, v := range views {
				out = append(out, keptOf(v))
			}
			return out, nil
		},
		Add: func(ctx context.Context, e adminview.SearchEntry, key string) error {
			inst, err := open()
			if err != nil {
				return err
			}
			return searchRefusal(inst.AddEntry(ctx, web.Provider{Name: e.Name, Kind: e.Kind, Endpoint: e.Endpoint, MonthlyQuota: e.MonthlyQuota,
				FreeQuota: e.FreeQuota, Resets: e.Resets, CostPerSearch: e.CostPerSearch, Enabled: e.Enabled, Trusted: e.Trusted, For: e.For}, key))
		},
		Change: func(ctx context.Context, name string, ch adminview.SearchChange) error {
			inst, err := open()
			if err != nil {
				return err
			}
			return searchRefusal(inst.ChangeEntry(ctx, name, web.Change{Endpoint: ch.Endpoint, MonthlyQuota: ch.MonthlyQuota, FreeQuota: ch.FreeQuota,
				Resets: ch.Resets, CostPerSearch: ch.CostPerSearch, Enabled: ch.Enabled, Trusted: ch.Trusted, For: ch.For, Key: ch.Key}))
		},
		Remove: func(ctx context.Context, name string) error {
			inst, err := open()
			if err != nil {
				return err
			}
			return searchRefusal(inst.RemoveEntry(ctx, name))
		},
		Order: func(ctx context.Context, names []string) error {
			inst, err := open()
			if err != nil {
				return err
			}
			return searchRefusal(inst.OrderEntries(ctx, names))
		},
		PersonCounts: func(ctx context.Context, at time.Time) (map[string]map[string]adminview.SearchCount, error) {
			inst, err := open()
			if err != nil {
				return nil, err
			}
			counts, err := inst.PersonCounts(ctx, at)
			if err != nil {
				return nil, err
			}
			out := map[string]map[string]adminview.SearchCount{}
			for name, byPerson := range counts {
				out[name] = map[string]adminview.SearchCount{}
				for person, c := range byPerson {
					out[name][person] = adminview.SearchCount{Searches: c.Searches, CostMicros: c.CostMicros}
				}
			}
			return out, nil
		},
		OwnCounts: func(ctx context.Context, s *tenant.Store, at time.Time) (int, adminview.SearchCount, error) {
			n, c, err := web.OwnCounts(ctx, s, at)
			return n, adminview.SearchCount{Searches: c.Searches, CostMicros: c.CostMicros}, err
		},
		Kinds: func() []adminview.SearchKind {
			var out []adminview.SearchKind
			for _, k := range web.KindRows() {
				out = append(out, adminview.SearchKind{Name: k.Name, Title: k.Title, TakesKey: k.TakesKey, NeedsEndpoint: k.NeedsEndpoint})
			}
			return out
		},
	}
}

// keptOf is one of the install's providers as the admin's view takes it.
func keptOf(v web.View) adminview.SearchKept {
	return adminview.SearchKept{
		SearchEntry: adminview.SearchEntry{Name: v.Name, Kind: v.Kind, Endpoint: v.Endpoint, MonthlyQuota: v.MonthlyQuota, FreeQuota: v.FreeQuota,
			Resets: v.Resets, CostPerSearch: v.CostPerSearch, Enabled: v.Enabled, Trusted: v.Trusted, For: v.For},
		SearchStanding: adminview.SearchStanding{KindTitle: web.KindTitle(v.Kind), TakesKey: v.Key != "", KeySet: v.KeySet, State: string(v.State), Why: v.Why,
			Until: v.Until, TestDue: v.TestDue, Left: v.Left, LeftFrom: v.LeftFrom, Searches: v.Searches, CostMicros: v.CostMicros},
	}
}

// searchRefusal carries a web tools' refusal across as the admin view's.
func searchRefusal(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, web.ErrNotFound):
		return adminview.SearchRefusal(adminview.ErrSearchNotFound, err.Error())
	case errors.Is(err, web.ErrExists):
		return adminview.SearchRefusal(adminview.ErrSearchExists, err.Error())
	case errors.Is(err, web.ErrBad):
		return adminview.SearchRefusal(adminview.ErrSearchBad, err.Error())
	}
	return err
}
