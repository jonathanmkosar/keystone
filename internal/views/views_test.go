package views

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

func TestTheListIsWhole(t *testing.T) {
	seen := map[string]bool{}
	for _, v := range List() {
		switch {
		case v.ID == "" || v.Label == "" || v.Note == "":
			t.Errorf("view %q has no id, label or note", v.ID)
		case seen[v.ID]:
			t.Errorf("view %s is listed twice", v.ID)
		case strings.ContainsAny(v.ID, ", "):
			t.Errorf("view %s has a comma or a space in its id, and a setting lists ids by commas", v.ID)
		}
		seen[v.ID] = true
		if v.Always && (len(v.Routes) > 0 || len(v.Tools) > 0 || len(v.ToolKinds) > 0) {
			t.Errorf("view %s is always on and owns routes or tools, which could never be refused", v.ID)
		}
		for _, s := range v.Screens {
			if !strings.HasPrefix(s, "/") {
				t.Errorf("view %s: the screen %q is not a path", v.ID, s)
			}
		}
	}
	for _, v := range List() {
		if v.Parent != "" && !seen[v.Parent] {
			t.Errorf("view %s sits under %s, which is no view", v.ID, v.Parent)
		}
		if p, _ := Get(v.Parent); v.Parent != "" && !p.Always {
			t.Errorf("view %s sits under %s, which can be taken away", v.ID, v.Parent)
		}
	}
	for _, id := range []string{"chat", "settings.general"} {
		if v, ok := Get(id); !ok || !v.Always {
			t.Errorf("%s is not always on", id)
		}
	}
	for _, id := range simpleViews {
		if !Known(id) {
			t.Errorf("simple names %s, which is no view", id)
		}
	}
}

func TestARouteATollAndAScreenHaveOneView(t *testing.T) {
	routes := []struct{ method, path, view string }{
		{"GET", "/api/v1/chats", ""},
		{"POST", "/api/v1/chats/{id}/turns", ""},
		{"GET", "/api/v1/settings", ""},
		{"GET", "/api/v1/session", ""},
		{"GET", "/api/v1/projects", "projects"},
		{"DELETE", "/api/v1/projects/{id}/files/{file}", "projects"},
		{"GET", "/api/v1/chats/{id}/project", "projects"},
		{"GET", "/api/v1/projectsx", ""},
		{"GET", "/api/v1/artifacts/{artifact}", "artifacts"},
		{"POST", "/api/v1/chats/{id}/visuals/diagrams", "artifacts"},
		{"GET", "/api/v1/visuals/diagram", ""},
		{"POST", "/api/v1/chats/{id}/tasks", "tasks"},
		{"GET", "/api/v1/research", "tasks"},
		{"GET", "/api/v1/agents", ""},
		{"POST", "/api/v1/schedules/{id}/run", "scheduled"},
		{"GET", "/api/v1/wiki-jobs", "scheduled"},
		{"PATCH", "/api/v1/skills/{skill}", "skills"},
		{"GET", "/api/v1/hooks", "skills"},
		{"POST", "/api/v1/memory/forget", "memory"},
		{"GET", "/api/v1/knowledge/embeddings", "memory"},
		{"GET", "/api/v1/knowledge/waymarks/tokens", ""},
		{"GET", "/api/v1/connectors", "connectors"},
		{"PUT", "/api/v1/chats/{id}/connectors/{name}", "connectors"},
		{"POST", "/api/v1/connectors", "settings.connectors"},
		{"POST", "/api/v1/connectors/{name}/check", "settings.connectors"},
		{"GET", "/api/v1/google", "settings.connectors"},
		{"GET", "/api/v1/models", ""},
		{"POST", "/api/v1/models", "settings.models"},
		{"PUT", "/api/v1/secrets/{name}", "settings.models"},
		{"GET", "/api/v1/tools", ""},
		{"PUT", "/api/v1/tools/{name}/policy", "settings.approvals"},
		{"GET", "/api/v1/usage", "usage"},
		{"GET", "/api/v1/operations/watch", "operations"},
		{"GET", "/api/v1/admin/people", ""},
	}
	for _, r := range routes {
		if got := OfRoute(r.method, r.path); got != r.view {
			t.Errorf("%s %s is of view %q, want %q", r.method, r.path, got, r.view)
		}
	}
	tools := []struct{ name, kind, view string }{
		{"current_time", "", ""},
		{"web_search", "", ""},
		{"create_artifact", "", "artifacts"},
		{"run_subagents", "", "tasks"},
		{"start_background_task", "", "tasks"},
		{"load_skill", "", "skills"},
		{"save_hook", "", "skills"},
		{"search_knowledge", KindLookup, "memory"},
		{"anything_at_all", KindConnector, "connectors"},
		{"create_artifact", KindConnector, "connectors"}, // a connector's tool of that name is the connector's
	}
	for _, tl := range tools {
		if got := OfTool(tl.name, tl.kind); got != tl.view {
			t.Errorf("the tool %s (%s) is of view %q, want %q", tl.name, tl.kind, got, tl.view)
		}
	}
	screens := map[string]string{
		"/": "chat", "/chats": "chat", "/chats/abc": "chat", "/projects/7": "projects", "/memory/pages/3": "memory",
		"/settings": "settings.general", "/settings/profile": "settings.general", "/settings/models": "settings.models",
		"/settings/usage": "usage", "/operations": "operations", "/nowhere": "",
	}
	for path, want := range screens {
		if got := OfScreen(path); got != want {
			t.Errorf("the screen %s is of view %q, want %q", path, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	sets := setsOf(map[string][]string{"family": {"chat", "projects", "scheduled", "later.view"}})
	ids := func(p Person) string { return strings.Join(p.Views(), ",") }

	if p := Resolve(sets, "", "", "", "", ""); len(p.Views()) != len(IDs()) || p.Set != Full || p.SetMissing {
		t.Errorf("a person with nothing chosen has %s on %s", ids(p), p.Set)
	}
	if p := Resolve(sets, "simple", "", "", "", ""); ids(p) != "chat,projects,artifacts,settings.general" {
		t.Errorf("simple gives %s", ids(p))
	}
	if p := Resolve(sets, "family", "", "", "", ""); ids(p) != "chat,projects,scheduled,settings.general" {
		t.Errorf("a set with a view this version does not know gives %s", ids(p))
	}
	p := Resolve(sets, "simple", "memory, usage,nothing", "projects,chat,memory", "", "")
	if ids(p) != "chat,artifacts,settings.general,usage" {
		t.Errorf("simple with additions and removals gives %s", ids(p))
	}
	if !p.Has("chat") || p.Has("memory") || p.Has("nothing") || !slices.Equal(p.Add, []string{"memory", "usage"}) {
		t.Errorf("removal does not win, an always-on view was removed, or an unknown id was kept: %+v", p)
	}
	// A set that is gone gives nothing, never everything.
	gone := Resolve(sets, "guests", "scheduled", "", "", "")
	if !gone.SetMissing || ids(gone) != "chat,scheduled,settings.general" {
		t.Errorf("a set that is not there gives %s", ids(gone))
	}
	// A person hides and reorders what they have, and gains nothing.
	own := Resolve(sets, "simple", "", "", "artifacts,memory,chat", "memory,artifacts,projects,operations")
	if own.Has("memory") || own.Has("operations") {
		t.Error("a person's own settings gave them a view")
	}
	if !slices.Equal(own.Hidden, []string{"artifacts"}) || !own.IsHidden("artifacts") || own.IsHidden("chat") {
		t.Errorf("hidden is %v", own.Hidden)
	}
	if got := strings.Join(own.Ordered(), ","); got != "artifacts,projects,chat,settings.general" {
		t.Errorf("the order is %s", got)
	}
	if got := strings.Join(own.Lacks(), ","); !strings.Contains(got, "memory") || strings.Contains(got, "projects") {
		t.Errorf("lacks is %s", got)
	}
}

func open(t *testing.T) (*tenant.Install, *tenant.Store) {
	t.Helper()
	t.Cleanup(func() { settings.UseInstalled(nil) })
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	person, err := in.Create("Test Person One")
	if err != nil {
		t.Fatal(err)
	}
	s, err := in.Store(person.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return in, s
}

func TestSets(t *testing.T) {
	in, _ := open(t)
	sets, err := Sets(in)
	if err != nil || len(sets) != 2 || sets[0].Name != Full || !sets[0].Fixed || sets[1].Name != Simple || sets[1].Fixed || !sets[1].Shipped {
		t.Fatalf("the shipped sets are %+v, %v", sets, err)
	}
	if len(sets[0].Views) != len(IDs()) {
		t.Errorf("full is %v", sets[0].Views)
	}
	if _, _, _, err := PutSet(in, Full, []string{"chat"}); !errors.Is(err, ErrFixedSet) {
		t.Errorf("changing full answered %v", err)
	}
	if _, _, _, err := PutSet(in, "Family", []string{"chat"}); !errors.Is(err, ErrBadSet) {
		t.Errorf("a name with a capital answered %v", err)
	}
	if _, _, _, err := PutSet(in, "family", []string{"chat", "nothing"}); !errors.Is(err, ErrBadSet) {
		t.Errorf("a view that is not one answered %v", err)
	}
	old, had, now, err := PutSet(in, "family", []string{"scheduled", "projects"})
	if err != nil || had || old != nil || strings.Join(now, ",") != "chat,projects,scheduled,settings.general" {
		t.Fatalf("a new set: %v %v %v %v", old, had, now, err)
	}
	old, had, now, err = PutSet(in, Simple, []string{"chat", "memory"})
	if err != nil || !had || strings.Join(old, ",") != "chat,projects,artifacts,settings.general" || strings.Join(now, ",") != "chat,memory,settings.general" {
		t.Fatalf("simple changed: %v %v %v %v", old, had, now, err)
	}
	sets, _ = Sets(in)
	if len(sets) != 3 || sets[2].Name != "family" || !sets[1].Changed {
		t.Fatalf("the sets are %+v", sets)
	}
	// Simple goes back to what is shipped, and then stays.
	old, now, err = RemoveSet(in, Simple)
	if err != nil || strings.Join(old, ",") != "chat,memory,settings.general" || strings.Join(now, ",") != "chat,projects,artifacts,settings.general" {
		t.Fatalf("simple put back: %v %v %v", old, now, err)
	}
	if _, _, err := RemoveSet(in, Simple); !errors.Is(err, ErrFixedSet) {
		t.Errorf("removing simple as shipped answered %v", err)
	}
	if _, _, err := RemoveSet(in, Full); !errors.Is(err, ErrFixedSet) {
		t.Errorf("removing full answered %v", err)
	}
	if _, _, err := RemoveSet(in, "guests"); !errors.Is(err, ErrNoSet) {
		t.Errorf("removing a set that is not there answered %v", err)
	}
	if _, now, err := RemoveSet(in, "family"); err != nil || now != nil {
		t.Errorf("removing family answered %v, %v", now, err)
	}
	if err := CheckValue(sets, KeySet, "guests"); !errors.Is(err, ErrNoSet) {
		t.Errorf("a set that is not there checked as %v", err)
	}
	if err := CheckValue(sets, KeyAdd, "memory, nothing"); !errors.Is(err, ErrBadSet) {
		t.Errorf("a view that is not one checked as %v", err)
	}
	if CheckValue(sets, KeySet, " simple ") != nil || CheckValue(sets, KeyRemove, "memory,usage") != nil || CheckValue(sets, "appearance.theme", "x") != nil {
		t.Error("a good value was refused")
	}
}

// A person's views are read from their own settings and the install's
// sets; the admin gives and takes, and the person only hides and reorders.
func TestForAPersonAndTheGate(t *testing.T) {
	in, s := open(t)
	ctx := context.Background()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	g := NewGate(in)
	off := func(view string) bool {
		t.Helper()
		is, err := g.Off(ctx, s, view)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}

	// Nothing chosen: everything, as before there were views.
	p, err := For(ctx, in, s)
	if err != nil || len(p.Lacks()) != 0 {
		t.Fatalf("a person with nothing chosen lacks %v, %v", p.Lacks(), err)
	}
	if off("scheduled") || off("memory") || g.Withheld(ctx, s, "create_artifact", "") != "" || g.SkipMemory(ctx, s) {
		t.Fatal("a person on full has something off")
	}
	if held, err := g.HoldSchedules(ctx, s); held || err != nil {
		t.Fatalf("a person on full has their schedules held: %v, %v", held, err)
	}

	// The person cannot give themselves a view, a set, or take one back.
	for _, key := range []string{KeySet, KeyAdd, KeyRemove} {
		if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, key, "full"); !errors.Is(err, tenantsettings.ErrNotAllowed) {
			t.Errorf("a person setting %s answered %v", key, err)
		}
	}
	set := func(by tenantsettings.Role, key, value string) {
		t.Helper()
		if err := tenantsettings.Set(ctx, s, reg, by, key, value); err != nil {
			t.Fatal(err)
		}
	}
	set(tenantsettings.Admin, KeySet, Simple)
	p, _ = For(ctx, in, s)
	if strings.Join(p.Views(), ",") != "chat,projects,artifacts,settings.general" {
		t.Fatalf("on simple the person has %v", p.Views())
	}
	if !off("scheduled") || !off("memory") || !off("usage") || off("projects") || off("chat") || off("settings.general") || off("no.such.view") {
		t.Error("simple is not what the gate answers")
	}
	if g.Withheld(ctx, s, "create_artifact", "") != "" || g.Withheld(ctx, s, "current_time", "") != "" {
		t.Error("a tool of a view the person has, or of none, is withheld")
	}
	for _, tl := range [][2]string{{"run_subagents", ""}, {"start_background_task", ""}, {"search_knowledge", KindLookup}, {"gmail_send", KindConnector}} {
		if why := g.Withheld(ctx, s, tl[0], tl[1]); !strings.Contains(why, tl[0]) || !strings.Contains(why, "not run") {
			t.Errorf("the tool %s is not withheld on simple: %q", tl[0], why)
		}
	}
	if held, err := g.HoldSchedules(ctx, s); !held || err != nil {
		t.Errorf("on simple the schedules are not held: %v, %v", held, err)
	}
	if !g.SkipMemory(ctx, s) {
		t.Error("on simple the memory pass runs")
	}

	// The person's own two settings hide and reorder, and give nothing.
	set(tenantsettings.Person, KeyHidden, "artifacts, memory")
	set(tenantsettings.Person, KeyOrder, "scheduled,artifacts,projects")
	p, _ = For(ctx, in, s)
	if p.Has("memory") || p.Has("scheduled") || !p.IsHidden("artifacts") || strings.Join(p.Ordered(), ",") != "artifacts,projects,chat,settings.general" {
		t.Errorf("after the person's own settings: has %v hidden %v ordered %v", p.Views(), p.Hidden, p.Ordered())
	}

	// The admin adds one and takes one away, and it holds at the next read.
	set(tenantsettings.Admin, KeyAdd, "scheduled")
	set(tenantsettings.Admin, KeyRemove, "projects")
	if off("scheduled") || !off("projects") {
		t.Error("the admin's addition or removal did not hold")
	}
	if held, _ := g.HoldSchedules(ctx, s); held {
		t.Error("the schedules are held though the view was added")
	}

	// A set of the admin's own, then gone: nothing, never everything.
	if _, _, _, err := PutSet(in, "family", []string{"memory", "usage"}); err != nil {
		t.Fatal(err)
	}
	set(tenantsettings.Admin, KeySet, "family")
	if off("memory") || off("usage") || !off("artifacts") {
		t.Error("the admin's own set is not what the gate answers")
	}
	if _, _, err := RemoveSet(in, "family"); err != nil {
		t.Fatal(err)
	}
	p, _ = For(ctx, in, s)
	if !p.SetMissing || !off("memory") || !off("artifacts") || off("scheduled") || off("chat") {
		t.Errorf("with the set gone the person has %v", p.Views())
	}
}
