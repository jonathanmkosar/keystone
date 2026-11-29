package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/web"
)

// The admin's providers for one person (P7-09) in "no keys in output".
//
// keysInSearchForOnePerson stores value as the key of the admin's search
// providers, in the install vault: for each of the stand-in's answers (a
// result, a refusal, a limit, a failure, and a result that repeats the key
// in every field), one fresh provider for person one alone, searched by
// person one and then by person two, and one fresh general provider,
// switched off for person one and searched by both. It returns every
// result, what each person is shown of the admin's providers (web.Offered),
// what the admin is shown, the counts by person, both audit logs and every
// file in the data folder. It fails outright if a provider for person one
// is sent person two's search, or a general provider switched off for
// person one is sent theirs. Nothing leaves the machine: the stand-in is
// served on it.
func init() {
	keySurfaces = append(keySurfaces, struct {
		name string
		run  func(root, dir, value string) ([]keyOutput, error)
	}{"search for one person", keysInSearchForOnePerson})
}

func keysInSearchForOnePerson(_, dir, value string) ([]keyOutput, error) {
	stand := newWebStandIn()
	defer stand.Close()
	data := filepath.Join(dir, "data")
	in, err := tenant.OpenWithKeeper(data, secrets.NewMemoryKeeper())
	if err != nil {
		return nil, err
	}
	var people [2]*tenant.Store
	for i, name := range []string{"Test Person One", "Test Person Two"} {
		made, err := in.Create(name)
		if err != nil {
			return nil, err
		}
		if people[i], err = in.Store(made.ID); err != nil {
			return nil, err
		}
		defer people[i].Close()
	}
	one, two := people[0], people[1]
	inst, err := web.OpenInstall(in)
	if err != nil {
		return nil, err
	}
	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	o := c.Web
	o.Install = in
	reg := tools.New()
	if err := web.Add(reg, o); err != nil {
		return nil, err
	}
	ctx := context.Background()
	var out []keyOutput
	search := func(s *tenant.Store, who, q, through string) {
		res := reg.Run(ctx, tools.Call{Store: s, RequestID: "req-" + who + "-" + through, Actor: "person", ID: "call_" + through, Name: web.SearchName, Input: json.RawMessage(fmt.Sprintf(`{"query":%q}`, q))})
		out = append(out, keyOutput{"the result of " + who + "'s search for " + q + " with " + through + " there", []byte(fmt.Sprintf("%+v", res))})
	}
	for _, q := range []string{"harbour", "refused", "limit", "broken", "echo"} {
		// A provider for person one alone.
		p := web.Provider{Name: "one-" + q, Kind: web.KindTavily, Endpoint: stand.URL, Enabled: true, For: one.TenantID()}
		if err := inst.Add(ctx, p, value); err != nil {
			return out, err
		}
		stand.auth.Store("")
		search(one, "person one", q, p.Name)
		if stand.auth.Load() != "Bearer "+value {
			return out, fmt.Errorf("the stand-in search provider was not sent the key of %s", p.Name)
		}
		before := stand.calls.Load()
		search(two, "person two", q, p.Name)
		if stand.calls.Load() != before {
			return out, fmt.Errorf("%s, for person one alone, was sent person two's search", p.Name)
		}
		p.Enabled = false
		if err := inst.Update(ctx, p); err != nil {
			return out, err
		}
		// A general provider, switched off for person one.
		g := web.Provider{Name: "all-" + q, Kind: web.KindTavily, Endpoint: stand.URL, Enabled: true}
		if err := inst.Add(ctx, g, value); err != nil {
			return out, err
		}
		if err := inst.SetGeneralOff(ctx, one, []string{g.Name}); err != nil {
			return out, err
		}
		before = stand.calls.Load()
		search(one, "person one", q, g.Name)
		if stand.calls.Load() != before {
			return out, fmt.Errorf("%s, switched off for person one, was sent their search", g.Name)
		}
		stand.auth.Store("")
		search(two, "person two", q, g.Name)
		if stand.auth.Load() != "Bearer "+value {
			return out, fmt.Errorf("the stand-in search provider was not sent the key of %s", g.Name)
		}
		g.Enabled = false
		if err := inst.Update(ctx, g); err != nil {
			return out, err
		}
	}
	for i, s := range people {
		offers, err := web.Offered(ctx, s, inst)
		if err != nil {
			return out, err
		}
		raw, _ := json.Marshal(offers)
		who := fmt.Sprintf("person %d", i+1)
		out = append(out, keyOutput{"the admin's providers as " + who + " is shown them", raw},
			keyOutput{"the admin's providers as " + who + " is shown them, printed", []byte(fmt.Sprintf("%+v", offers))})
		off, err := web.GeneralOff(ctx, s)
		out = append(out, keyOutput{"the general providers switched off for " + who, []byte(fmt.Sprint(off, err))})
		mine, err := inst.For(ctx, s.TenantID())
		if err != nil {
			return out, err
		}
		raw, _ = json.Marshal(mine)
		out = append(out, keyOutput{"the admin's providers for " + who + " as the admin is shown them", raw})
		entries, err := audit.List(ctx, s, audit.Filter{})
		if err != nil {
			return out, err
		}
		out = append(out, keyOutput{"the audit log of " + who, []byte(fmt.Sprintf("%+v", entries))})
	}
	counts, err := inst.PersonCounts(ctx, time.Now())
	if err != nil {
		return out, err
	}
	raw, _ := json.Marshal(counts)
	out = append(out, keyOutput{"the searches of the admin's providers by person", raw})
	files, err := folderFiles(data)
	return append(out, files...), err
}
