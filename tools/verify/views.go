package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	"keystone/internal/api"
	"keystone/internal/app"
	"keystone/internal/artifacts"
	"keystone/internal/audit"
	"keystone/internal/jobs"
	"keystone/internal/moneyapi"
	"keystone/internal/schedules"
	"keystone/internal/signin"
	"keystone/internal/subagents"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/turn"
	"keystone/internal/views"
	"keystone/internal/viewsapi"
	"keystone/settings"
)

// The standing check "views" (P15-04). A view is a part of Keystone a
// person may or may not have, and a view that is off is off: its routes
// are refused, its tools are withheld, its schedules are held. The check
// holds four things.
//
//  1. The list. Every route a view owns is a route Keystone serves, so a
//     route that is renamed cannot leave a view that refuses nothing; a
//     route's mark is the list's; only a person's route that needs a
//     session is marked; an always-on view owns nothing that could be
//     refused; every tool a view owns is a tool the server has; and the
//     routes a person signs in, reads their views, changes their own
//     settings, chats and pauses their agents with are no view's.
//  2. As shipped. A person with no set chosen is on full, full is every
//     view, and simple is chats, projects, artifacts and general settings.
//     The admin sets the set, the additions and the removals; the person's
//     own two settings are theirs.
//  3. The walk, on a throwaway folder with two people and the real
//     handler. One is put on simple. Every route of a view outside simple
//     answers 403 view_off for them, whatever its method, and the refusal
//     is in their own log and in nobody else's; no route of a view they
//     have is refused; GET /api/v1/me/views lists their views and no
//     others; they hide and reorder their own, and are refused a view, a
//     set and a removal; and the other person, with nothing chosen, is
//     refused nothing.
//  4. The tools and the schedules, for the same two people: every tool of
//     a view outside simple is withheld from the one, the registry refuses
//     a withheld call before it runs, whatever approval it carries, and
//     their schedules are held; nothing is withheld or held for the other.
//
// Every name here is invented.
func init() {
	componentDocs["internal/views"] = "docs/architecture/views.md"
	componentDocs["internal/viewsapi"] = "docs/architecture/views.md"
	networkAllowed["internal/viewsapi"] = "the handler of the route a person reads their views from, served by the server; it opens no connection"
}

func checkViews(string) error {
	problems, err := viewsList()
	if err != nil {
		return err
	}
	more, err := viewsShipped()
	if err != nil {
		return err
	}
	problems = append(problems, more...)
	if more, err = viewsWalk(); err != nil {
		return err
	}
	if problems = append(problems, more...); len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

// viewsOpenRoutes are routes no view may own: without them a person with
// the fewest views could not sign in or out, read which views they have,
// change their own settings, chat, answer an approval, or stop their
// agents.
var viewsOpenRoutes = []string{
	"GET /api/v1/me/views",
	"GET /api/v1/session",
	"DELETE /api/v1/session",
	"GET /api/v1/settings",
	"PUT /api/v1/settings/{key}",
	"GET /api/v1/profile",
	"GET /api/v1/audit/admin",
	"GET /api/v1/chats",
	"POST /api/v1/chats",
	"POST /api/v1/chats/{id}/turns",
	"GET /api/v1/chats/{id}/turns/{turn}/events",
	"POST /api/v1/chats/{id}/turns/{turn}/stop",
	"POST /api/v1/chats/{id}/turns/{turn}/approvals/{approval}/approve",
	"POST /api/v1/chats/{id}/turns/{turn}/approvals/{approval}/decline",
	"GET /api/v1/chats/{id}/memory", // says the chat is incognito, which is how the page closes it when it is left
	"GET /api/v1/models",
	"GET /api/v1/agents",
	"POST /api/v1/agents/pause",
}

// viewsList is part 1.
func viewsList() (problems []string, err error) {
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	all := app.Routes(c)
	seen := map[string]bool{}
	for _, v := range views.List() {
		if seen[v.ID] {
			fail("the view %s is listed twice", v.ID)
		}
		seen[v.ID] = true
		if v.Always && len(v.Routes)+len(v.Tools)+len(v.ToolKinds) > 0 {
			fail("the view %s is always on and owns routes or tools, which could never be refused", v.ID)
		}
		for _, rule := range v.Routes {
			if !slices.ContainsFunc(all, func(rt api.Route) bool { return rule.Covers(rt.Method, rt.Path) }) {
				fail("the view %s owns %s, and Keystone serves no such route: a view that refuses nothing", v.ID, rule)
			}
		}
	}
	marked := 0
	for _, rt := range all {
		want := views.OfRoute(rt.Method, rt.Path)
		switch {
		case rt.Door || rt.Admin:
			if rt.View != "" {
				fail("%s is a door or an admin route, and is marked with the view %s", routeName(rt), rt.View)
			}
		case rt.View != want:
			fail("%s is marked with the view %q, and the list says %q", routeName(rt), rt.View, want)
		case rt.View != "":
			marked++
		}
	}
	if marked == 0 {
		fail("no route is marked with a view, so the door refuses nothing")
	}
	for _, name := range viewsOpenRoutes {
		i := slices.IndexFunc(all, func(rt api.Route) bool { return routeName(rt) == name })
		switch {
		case i < 0:
			return nil, fmt.Errorf("%s is on the list of routes no view may own in tools/verify/views.go and is not served: take it off the list", name)
		case all[i].View != "":
			fail("%s is the own route of the view %s: a person without it could not use Keystone at all", name, all[i].View)
		}
	}
	// The server's own tools: those the shipped registry holds, and those
	// only a running server adds, or a turn makes for a call that may have
	// it (read_money).
	reg, err := app.Tools(c)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{jobs.ToolName: true, subagents.ToolName: true, turn.ProposeResearchTool: true, artifacts.CreateName: true,
		schedules.CreateToolName: true, schedules.ListToolName: true, schedules.ChangeToolName: true, moneyapi.ToolName: true}
	for _, t := range reg.List() {
		known[t.Name] = true
	}
	for _, v := range views.List() {
		for _, name := range v.Tools {
			if !known[name] {
				fail("the view %s owns the tool %s, and the server has no such tool", v.ID, name)
			}
		}
	}
	return problems, nil
}

// viewsShipped is part 2.
func viewsShipped() (problems []string, err error) {
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	reg, err := settings.Registry()
	if err != nil {
		return nil, err
	}
	want := map[string]settings.Scope{
		views.KeySet: settings.ScopeTenantAdmin, views.KeyAdd: settings.ScopeTenantAdmin, views.KeyRemove: settings.ScopeTenantAdmin,
		views.KeyHidden: settings.ScopeTenant, views.KeyOrder: settings.ScopeTenant,
	}
	for key, scope := range want {
		st, ok := settings.Lookup(reg, key)
		switch {
		case !ok:
			fail("the %s setting is missing", key)
		case st.Scope != scope:
			fail("%s is a %s setting, not %s: the admin gives views, and a person only hides and reorders their own", key, st.Scope, scope)
		case key == views.KeySet && settings.Shipped(st) != views.Full:
			fail("%s ships as %q: a person with no set chosen has every view", key, settings.Shipped(st))
		case key != views.KeySet && settings.Shipped(st) != "":
			fail("%s ships as %q, not empty", key, settings.Shipped(st))
		}
	}
	none := views.Resolve(nil, "", "", "", "", "")
	if !none.SetMissing {
		fail("a person whose set is not there is not told apart")
	}
	dir, err := os.MkdirTemp("", "keystone-views-shipped-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, err := tenant.Open(dir)
	if err != nil {
		return nil, err
	}
	sets, err := views.Sets(in)
	if err != nil {
		return nil, err
	}
	full, _ := views.FindSet(sets, views.Full)
	simple, _ := views.FindSet(sets, views.Simple)
	if !slices.Equal(full.Views, views.IDs()) || !full.Fixed {
		fail("full is %v, and it can be changed: %v", full.Views, !full.Fixed)
	}
	if strings.Join(simple.Views, ",") != "chat,projects,artifacts,settings.general" {
		fail("simple ships as %v", simple.Views)
	}
	if p := views.Resolve(sets, "", "", "", "", ""); len(p.Lacks()) != 0 {
		fail("a person with nothing chosen lacks %v", p.Lacks())
	}
	if p := views.Resolve(sets, "a-set-that-is-gone", "", "", "", ""); strings.Join(p.Views(), ",") != "chat,settings.general" {
		fail("a person on a set that is not there has %v: a set that is gone gives nothing, never everything", p.Views())
	}
	if p := views.Resolve(sets, views.Simple, "", "", "", "memory,scheduled,operations"); p.Has("memory") || p.Has("scheduled") || p.Has("operations") {
		fail("a person's own order gave them a view")
	}
	if p := views.Resolve(sets, views.Simple, "", "chat,settings.general", "chat", ""); !p.Has("chat") || !p.Has("settings.general") || p.IsHidden("chat") {
		fail("an always-on view was taken away or hidden")
	}
	return problems, nil
}

const (
	viewsWalkPasswordOne = "walk person one's views phrase"
	viewsWalkPasswordTwo = "walk person two's views phrase"
)

// viewsWalk is parts 3 and 4.
func viewsWalk() (problems []string, err error) {
	fail := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	dir, err := os.MkdirTemp("", "keystone-views-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, err := tenant.Open(dir)
	if err != nil {
		return nil, err
	}
	o, err := signin.Defaults()
	if err != nil {
		return nil, err
	}
	reg, err := settings.Registry()
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	var one, two string
	for _, p := range []struct {
		id       *string
		name, pw string
	}{{&one, "Walk Person One", viewsWalkPasswordOne}, {&two, "Walk Person Two", viewsWalkPasswordTwo}} {
		t, err := in.Create(p.name)
		if err != nil {
			return nil, err
		}
		*p.id = t.ID
		s, err := in.Store(t.ID)
		if err != nil {
			return nil, err
		}
		err = signin.SetPassword(s, p.pw, o)
		// The admin puts the first person on simple, as the admin's route does.
		if err == nil && p.id == &one {
			err = tenantsettings.Set(ctx, s, reg, tenantsettings.Admin, views.KeySet, views.Simple)
		}
		s.Close()
		if err != nil {
			return nil, err
		}
	}
	w, err := newWalker(in)
	if err != nil {
		return nil, err
	}
	tokenOne, rec := w.signIn(one, viewsWalkPasswordOne)
	tokenTwo, rec2 := w.signIn(two, viewsWalkPasswordTwo)
	if tokenOne == "" || tokenTwo == "" {
		return nil, fmt.Errorf("the walk's people cannot sign in: status %d and %d", rec.Code, rec2.Code)
	}
	logLen := func(id string) (int, error) {
		s, err := in.Store(id)
		if err != nil {
			return 0, err
		}
		defer s.Close()
		got, err := logOf(s)
		return len(got), err
	}

	// What each has.
	mine := func(token string) (viewsapi.Reply, error) {
		rec := w.request("GET", api.Prefix+"me/views", token, "", nil)
		var reply viewsapi.Reply
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &reply) != nil {
			return reply, fmt.Errorf("GET /api/v1/me/views answered %d", rec.Code)
		}
		return reply, nil
	}
	idsOf := func(r viewsapi.Reply) string {
		var ids []string
		for _, v := range r.Views {
			ids = append(ids, v.ID)
		}
		return strings.Join(ids, ",")
	}
	first, err := mine(tokenOne)
	if err != nil {
		return nil, err
	}
	second, err := mine(tokenTwo)
	if err != nil {
		return nil, err
	}
	if idsOf(first) != "chat,projects,artifacts,settings.general" || first.Set != views.Simple {
		fail("a person on simple is told they have %s, on %s", idsOf(first), first.Set)
	}
	if len(second.Off) != 0 || len(second.Views) != len(views.IDs()) || second.Set != views.Full {
		fail("a person with nothing chosen is told they have %s, on %s, and lack %d", idsOf(second), second.Set, len(second.Off))
	}
	lacked := map[string]bool{}
	for _, v := range first.Off {
		lacked[v.ID] = true
	}
	if len(lacked) != len(views.IDs())-4 {
		fail("a person on simple is told they lack %d views of %d", len(lacked), len(views.IDs()))
	}

	// 3. Every route of a view.
	refused, reached := 0, 0
	for _, rt := range w.routes {
		if rt.View == "" {
			continue
		}
		before, err := logLen(two)
		if err != nil {
			return nil, err
		}
		rec := w.call(rt, tokenOne, nil)
		switch {
		case lacked[rt.View]:
			refused++
			if rec.Code != http.StatusForbidden || errorCode(rec) != api.CodeViewOff {
				fail("%s, of the view %s, answered %d %s to a person without the view", routeName(rt), rt.View, rec.Code, errorCode(rec))
				continue
			}
			s, err := in.Store(one)
			if err != nil {
				return nil, err
			}
			got, err := audit.List(ctx, s, audit.Filter{RequestID: rec.Header().Get("X-Request-Id")})
			s.Close()
			if err != nil {
				return nil, err
			}
			if len(got) != 2 || got[1].Outcome != audit.OutcomeRefused || got[1].Status != http.StatusForbidden {
				fail("the refusal of %s is not in the person's own log, before and after", routeName(rt))
			}
		default:
			reached++
			if errorCode(rec) == api.CodeViewOff {
				fail("%s, of the view %s the person has, was refused", routeName(rt), rt.View)
			}
		}
		if after, err := logLen(two); err != nil {
			return nil, err
		} else if after != before {
			fail("%s by one person left an entry in another person's log", routeName(rt))
		}
		// The other person, with nothing chosen, is refused nothing. A
		// route that changes something, or streams, is not called for it.
		if rt.Method == "GET" && !strings.HasSuffix(rt.Path, "/events") {
			if rec := w.call(rt, tokenTwo, nil); errorCode(rec) == api.CodeViewOff {
				fail("%s was refused for its view to a person with nothing chosen", routeName(rt))
			}
		}
	}
	if refused == 0 || reached == 0 {
		return nil, fmt.Errorf("the walk refused %d routes and reached %d, so it proved nothing", refused, reached)
	}
	// Routes no view owns, and those of the views simple gives, run.
	for _, path := range []string{"chats", "settings", "session", "models", "tools", "projects", "artifacts"} {
		if rec := w.request("GET", api.Prefix+path, tokenOne, "", nil); rec.Code != http.StatusOK {
			fail("GET %s%s answered %d to a person on simple", api.Prefix, path, rec.Code)
		}
	}

	// The person hides and reorders their own, and is refused a view, a
	// set and a removal.
	for key, value := range map[string]string{views.KeyHidden: "artifacts,memory", views.KeyOrder: "scheduled,artifacts,projects"} {
		if rec := w.request("PUT", api.Prefix+"settings/"+key, tokenOne, `{"value":"`+value+`"}`, nil); rec.Code != http.StatusOK {
			fail("a person setting their own %s answered %d", key, rec.Code)
		}
	}
	for _, key := range []string{views.KeySet, views.KeyAdd, views.KeyRemove} {
		if rec := w.request("PUT", api.Prefix+"settings/"+key, tokenOne, `{"value":"scheduled"}`, nil); rec.Code != http.StatusForbidden {
			fail("a person setting %s for themselves answered %d", key, rec.Code)
		}
		if rec := w.request("DELETE", api.Prefix+"settings/"+key, tokenOne, "", nil); rec.Code != http.StatusForbidden {
			fail("a person taking %s back for themselves answered %d", key, rec.Code)
		}
	}
	if first, err = mine(tokenOne); err != nil {
		return nil, err
	}
	if idsOf(first) != "artifacts,projects,chat,settings.general" {
		fail("after a person's own order, naming views they lack, they are told they have %s", idsOf(first))
	}
	for _, v := range first.Views {
		if v.Hidden != (v.ID == "artifacts") {
			fail("after a person hid artifacts, %s is hidden: %v", v.ID, v.Hidden)
		}
	}
	if rec := w.request("GET", api.Prefix+"schedules", tokenOne, "", nil); errorCode(rec) != api.CodeViewOff {
		fail("a person's own settings gave them a view: GET schedules answered %d", rec.Code)
	}
	if rec := w.request("GET", api.Prefix+"artifacts", tokenOne, "", nil); rec.Code != http.StatusOK {
		fail("a view the person hid answered %d: hiding only tidies the menu", rec.Code)
	}

	// 4. The tools and the schedules.
	gate := views.NewGate(in)
	stores := map[string]*tenant.Store{}
	for _, id := range []string{one, two} {
		s, err := in.Store(id)
		if err != nil {
			return nil, err
		}
		defer s.Close()
		stores[id] = s
	}
	// The door's whole question is whether a route's view is off, so a person
	// with nothing chosen, for whom none is, is refused no route of any
	// method: the ones the walk above did not call for them included.
	for _, v := range views.List() {
		if off, err := gate.Off(ctx, stores[two], v.ID); err != nil || off {
			fail("the view %s is off for a person with nothing chosen (%v)", v.ID, err)
		}
	}
	type owned struct{ name, kind, view string }
	var theirs []owned
	for _, v := range views.List() {
		for _, name := range v.Tools {
			theirs = append(theirs, owned{name, "", v.ID})
		}
		for _, kind := range v.ToolKinds {
			theirs = append(theirs, owned{"a_tool_of_that_kind", kind, v.ID})
		}
	}
	if len(theirs) == 0 {
		return nil, errors.New("no view owns a tool, so the walk proved nothing of tools")
	}
	withheld := 0
	for _, t := range theirs {
		why := gate.Withheld(ctx, stores[one], t.name, t.kind)
		if lacked[t.view] {
			withheld++
			if why == "" {
				fail("the tool %s (%s) of the view %s is not withheld from a person without the view", t.name, t.kind, t.view)
			}
		} else if why != "" {
			fail("the tool %s of the view %s is withheld from a person who has the view", t.name, t.view)
		}
		if gate.Withheld(ctx, stores[two], t.name, t.kind) != "" {
			fail("the tool %s is withheld from a person with nothing chosen", t.name)
		}
	}
	if withheld == 0 {
		return nil, errors.New("no tool was withheld from the person on simple, so the walk proved nothing of tools")
	}
	for _, name := range []string{"current_time", "web_search", "search_chats"} {
		if gate.Withheld(ctx, stores[one], name, "") != "" {
			fail("the tool %s, which no view owns, is withheld", name)
		}
	}
	// The registry refuses a withheld call before the tool runs, whatever
	// the tool is.
	var ran atomic.Int32
	registry := tools.New()
	probe := tools.Tool{Name: "views_probe", Description: "Counts its runs. A tool for a check.", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`), ReadOnly: true,
		Run: func(context.Context, tools.Input) (string, error) { ran.Add(1); return "ran", nil }}
	if err := registry.Add(probe); err != nil {
		return nil, err
	}
	call := tools.Call{Store: stores[one], RequestID: "req_views_walk", Actor: "person", ID: "call_1", Name: probe.Name, Input: json.RawMessage(`{}`)}
	call.Withheld = views.WithheldText(probe.Name)
	if res := registry.Run(ctx, call); res.Status != tools.StatusRefused || res.Ran || ran.Load() != 0 || !res.Block.IsError {
		fail("the registry ran a withheld tool, or did not refuse it: %s after %d runs", res.Status, ran.Load())
	}
	call.Withheld = ""
	if res := registry.Run(ctx, call); res.Status != tools.StatusOK || ran.Load() != 1 {
		fail("the registry did not run the same tool once it was not withheld: %s", res.Status)
	}
	// Schedules are held, and the memory pass does not run, without the view.
	if held, err := gate.HoldSchedules(ctx, stores[one]); err != nil || !held {
		fail("the schedules of a person without the scheduled view are not held (%v)", err)
	}
	if held, err := gate.HoldSchedules(ctx, stores[two]); err != nil || held {
		fail("the schedules of a person with nothing chosen are held (%v)", err)
	}
	if !gate.SkipMemory(ctx, stores[one]) || gate.SkipMemory(ctx, stores[two]) {
		fail("the memory pass runs for a person without the memory view, or does not for one with nothing chosen")
	}
	return problems, nil
}
