package app

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"keystone/internal/adminaccount"
	"keystone/internal/adminapi"
	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/installsettings"
	"keystone/internal/moneyapi"
	"keystone/internal/schedules"
	"keystone/internal/secrets"
	"keystone/internal/settingsapi"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
	"keystone/internal/views"
	"keystone/internal/viewsapi"
	"keystone/settings"
)

// newViewsRig is newAdminRig with a configuration the test may tune before
// the server starts: its clock, and how often the scheduler looks.
func newViewsRig(t *testing.T, tune func(*Config)) *adminRig {
	t.Helper()
	t.Cleanup(func() { settings.UseInstalled(nil) })
	dir := t.TempDir()
	in, err := tenant.OpenWithKeeper(dir, secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	fx, err := testtenant.Shipped()
	if err != nil {
		t.Fatal(err)
	}
	o, err := testtenant.DefaultOptions()
	if err != nil {
		t.Fatal(err)
	}
	res, err := testtenant.Load(in, fx, o)
	if err != nil {
		t.Fatal(err)
	}
	db, err := adminaccount.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc, err := db.AddAccount("Test Admin")
	if err == nil {
		err = db.SetPassword(acc.ID, adminSettingsPassword, o.SignIn)
	}
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := installsettings.Load(in); err != nil {
		t.Fatal(err)
	}
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	c.Install = in
	if tune != nil {
		tune(&c)
	}
	h, stop, err := Open(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	g := &adminRig{t: t, h: h, in: in, person: res.Tenant.ID, personPassword: fx.Password}
	g.personCookie = g.cookie("POST", api.Prefix+"session", api.SignInBody{Tenant: g.person, Password: fx.Password}, api.CookieName)
	g.adminCookie = g.cookie("POST", api.AdminPrefix+"session", adminapi.SignInBody{Account: "Test Admin", Password: adminSettingsPassword}, api.AdminCookieName)
	return g
}

var pathName = regexp.MustCompile(`\{[a-z_]+\}`)

// viewRoutes is every route that is a view's own, with a value in place of
// each {name} of its path.
func viewRoutes(t *testing.T) []api.Route {
	t.Helper()
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	var out []api.Route
	for _, rt := range Routes(c) {
		if rt.View != "" {
			rt.Path = pathName.ReplaceAllString(rt.Path, "x1")
			out = append(out, rt)
		}
	}
	return out
}

func (g *adminRig) myViews() viewsapi.Reply {
	g.t.Helper()
	rec := g.call("GET", api.Prefix+"me/views", nil, g.personCookie)
	var reply viewsapi.Reply
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &reply) != nil {
		g.t.Fatalf("the person's views answered %d %s", rec.Code, rec.Body.String())
	}
	return reply
}

func idsOf(list []viewsapi.View) string {
	var ids []string
	for _, v := range list {
		ids = append(ids, v.ID)
	}
	return strings.Join(ids, ",")
}

// Every view's route rule covers a route Keystone serves, so a route that
// is renamed or removed cannot leave a view that refuses nothing; every
// marked route is a person's; and the routes a person needs to sign in,
// read their views and change their own settings are no view's.
func TestEveryViewRuleCoversARealRoute(t *testing.T) {
	c, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	all := Routes(c)
	for _, v := range views.List() {
		for _, rule := range v.Routes {
			if !slices.ContainsFunc(all, func(rt api.Route) bool { return rule.Covers(rt.Method, rt.Path) }) {
				t.Errorf("the view %s owns %s, and Keystone serves no such route", v.ID, rule)
			}
		}
	}
	marked := 0
	for _, rt := range all {
		if rt.View == "" {
			continue
		}
		marked++
		if rt.Door || rt.Admin {
			t.Errorf("%s %s is a door or an admin route, and is marked with the view %s", rt.Method, rt.Path, rt.View)
		}
		if v, ok := views.Get(rt.View); !ok || v.Always {
			t.Errorf("%s %s is marked with %q, which is no view or is always on", rt.Method, rt.Path, rt.View)
		}
		if rt.View != views.OfRoute(rt.Method, rt.Path) {
			t.Errorf("%s %s is marked %s, and the list says %s", rt.Method, rt.Path, rt.View, views.OfRoute(rt.Method, rt.Path))
		}
	}
	if marked == 0 {
		t.Fatal("no route is marked with a view")
	}
	for _, open := range []string{"GET /api/v1/me/views", "GET /api/v1/session", "DELETE /api/v1/session", "GET /api/v1/settings", "PUT /api/v1/settings/{key}", "GET /api/v1/chats", "POST /api/v1/chats/{id}/turns", "GET /api/v1/audit/admin", "POST /api/v1/agents/pause"} {
		method, path, _ := strings.Cut(open, " ")
		i := slices.IndexFunc(all, func(rt api.Route) bool { return rt.Method == method && rt.Path == path })
		if i < 0 || all[i].View != "" {
			t.Errorf("%s is not served, or is a view's own", open)
		}
	}
	// Every tool a view names is a tool the server has. read_money is not in
	// the registry: a turn makes it for each call that may have it, and its
	// own tests are in internal/turn (P30).
	made := map[string]bool{moneyapi.ToolName: true}
	c.Install, _ = tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	log := api.NewLog(nil)
	c.jobs, c.subagents = c.newJobs(log), c.newSubagents(log)
	c.research = c.newResearch(log)
	c.schedules = c.newSchedules(log)
	reg, err := Tools(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range views.List() {
		for _, name := range v.Tools {
			if _, ok := reg.Get(name); !ok && !made[name] {
				t.Errorf("the view %s owns the tool %s, and the server has no such tool", v.ID, name)
			}
		}
	}
}

// The proof of P15-04 on the real handler: a person on simple is refused
// every route outside it and none inside it, sees only their views, hides
// and reorders them and cannot add one; the admin gives and takes views and
// keeps the sets, in the logs; and nothing changes for a person until an
// admin chooses a set.
func TestAPersonOnSimple(t *testing.T) {
	g := newViewsRig(t, nil)
	routes := viewRoutes(t)
	own := api.Prefix + "settings/"
	admin := api.AdminPrefix + "people/" + g.person

	// Nothing chosen: every view, nothing off, no route refused for a view.
	if mine := g.myViews(); mine.Set != views.Full || len(mine.Off) != 0 || len(mine.Views) != len(views.IDs()) {
		t.Fatalf("with nothing chosen the person has %s on %s, and lacks %d", idsOf(mine.Views), mine.Set, len(mine.Off))
	}
	for _, rt := range routes {
		if rt.Method != "GET" || strings.HasSuffix(rt.Path, "/events") {
			continue
		}
		if rec := g.call(rt.Method, rt.Path, nil, g.personCookie); errorCodeOf(rec) == api.CodeViewOff {
			t.Errorf("on full, %s %s was refused for its view", rt.Method, rt.Path)
		}
	}

	// The admin reads the person's views, and their log has the read.
	var given adminview.PersonViews
	rec := g.call("GET", admin+"/views", nil, g.adminCookie)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &given) != nil || given.Set != views.Full || given.SetMissing || !slices.Contains(given.Sets, views.Simple) {
		t.Fatalf("the admin's read of the person's views answered %d %s", rec.Code, rec.Body.String())
	}
	readID := rec.Header().Get("X-Request-Id")
	s, err := g.in.Store(g.person)
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := audit.List(context.Background(), s, audit.Filter{RequestID: readID})
	s.Close()
	if len(entries) != 2 || !strings.HasPrefix(entries[0].Actor, adminview.ActorPrefix) || !strings.Contains(entries[0].Sent, `"views"`) {
		t.Errorf("the read is in the person's log as %+v", entries)
	}

	// A set that is not there, and a view that is not one, are refused.
	if rec, _ := g.change(admin+"/settings", adminapi.ChangeBody{Key: views.KeySet, Value: "guests"}); rec.Code != http.StatusBadRequest || errorCodeOf(rec) != "bad_value" {
		t.Errorf("a set that is not there answered %d %s", rec.Code, rec.Body.String())
	}
	if rec, _ := g.change(admin+"/settings", adminapi.ChangeBody{Key: views.KeyAdd, Value: "memory, nothing"}); rec.Code != http.StatusBadRequest || errorCodeOf(rec) != "bad_value" {
		t.Errorf("a view that is not one answered %d %s", rec.Code, rec.Body.String())
	}

	// The admin puts the person on simple.
	if rec, reply := g.change(admin+"/settings", adminapi.ChangeBody{Key: views.KeySet, Value: views.Simple}); rec.Code != http.StatusOK || reply.Change.Old != views.Full || reply.Change.New != views.Simple {
		t.Fatalf("putting the person on simple answered %d %s", rec.Code, rec.Body.String())
	}
	mine := g.myViews()
	if mine.Set != views.Simple || idsOf(mine.Views) != "chat,projects,artifacts,settings.general" {
		t.Fatalf("on simple the person has %s", idsOf(mine.Views))
	}
	lacked := map[string]bool{}
	for _, v := range mine.Off {
		lacked[v.ID] = true
	}
	if len(mine.Off) != len(views.IDs())-4 || !lacked["scheduled"] || !lacked["memory"] || lacked["chat"] {
		t.Errorf("on simple the person lacks %v", mine.Off)
	}

	// Every route of a view outside simple is refused, whatever its method,
	// and its handler does not run; no route of a view inside it is.
	refused, inside := 0, 0
	var refusal string
	for _, rt := range routes {
		rec := g.call(rt.Method, rt.Path, nil, g.personCookie)
		switch {
		case lacked[rt.View]:
			refused++
			refusal = rec.Header().Get("X-Request-Id")
			if rec.Code != http.StatusForbidden || errorCodeOf(rec) != api.CodeViewOff {
				t.Errorf("on simple, %s %s of the view %s answered %d %s", rt.Method, rt.Path, rt.View, rec.Code, errorCodeOf(rec))
			}
		case rt.Method == "GET":
			inside++
			if errorCodeOf(rec) == api.CodeViewOff {
				t.Errorf("on simple, %s %s of the view %s was refused", rt.Method, rt.Path, rt.View)
			}
		}
	}
	if refused == 0 || inside == 0 {
		t.Fatalf("the walk refused %d routes and reached %d", refused, inside)
	}
	for _, path := range []string{"chats", "settings", "session", "models", "tools", "projects", "artifacts"} {
		if rec := g.call("GET", api.Prefix+path, nil, g.personCookie); rec.Code != http.StatusOK {
			t.Errorf("on simple, GET %s answered %d", path, rec.Code)
		}
	}
	// A refusal is in the person's own log.
	s, _ = g.in.Store(g.person)
	entries, _ = audit.List(context.Background(), s, audit.Filter{RequestID: refusal})
	s.Close()
	if len(entries) != 2 || entries[1].Outcome != audit.OutcomeRefused || entries[1].Status != http.StatusForbidden {
		t.Errorf("the refusal is in the person's log as %+v", entries)
	}

	// The person hides and reorders their own views, and cannot add one,
	// change their set or take a removal back.
	for key, value := range map[string]string{views.KeyHidden: "artifacts, memory", views.KeyOrder: "scheduled,artifacts,projects"} {
		if rec := g.call("PUT", own+key, settingsapi.ValueBody{Value: value}, g.personCookie); rec.Code != http.StatusOK {
			t.Fatalf("the person setting %s answered %d %s", key, rec.Code, rec.Body.String())
		}
	}
	mine = g.myViews()
	if idsOf(mine.Views) != "artifacts,projects,chat,settings.general" {
		t.Errorf("after the person's own order they have %s", idsOf(mine.Views))
	}
	for _, v := range mine.Views {
		if v.Hidden != (v.ID == "artifacts") {
			t.Errorf("the view %s is hidden: %v", v.ID, v.Hidden)
		}
	}
	if rec := g.call("GET", api.Prefix+"schedules", nil, g.personCookie); errorCodeOf(rec) != api.CodeViewOff {
		t.Error("the person's own order gave them a view")
	}
	if rec := g.call("GET", api.Prefix+"artifacts", nil, g.personCookie); rec.Code != http.StatusOK {
		t.Errorf("a hidden view's route answered %d: hiding only tidies the menu", rec.Code)
	}
	for _, key := range []string{views.KeyAdd, views.KeySet, views.KeyRemove} {
		if rec := g.call("PUT", own+key, settingsapi.ValueBody{Value: "scheduled"}, g.personCookie); rec.Code != http.StatusForbidden {
			t.Errorf("the person setting %s answered %d", key, rec.Code)
		}
		if rec := g.call("DELETE", own+key, nil, g.personCookie); rec.Code != http.StatusForbidden {
			t.Errorf("the person resetting %s answered %d", key, rec.Code)
		}
	}
	if rec := g.call("GET", api.Prefix+"schedules", nil, g.personCookie); errorCodeOf(rec) != api.CodeViewOff {
		t.Error("the person gave themselves a view")
	}

	// The admin adds one view and takes one away, for this person alone.
	g.change(admin+"/settings", adminapi.ChangeBody{Key: views.KeyAdd, Value: "scheduled"})
	g.change(admin+"/settings", adminapi.ChangeBody{Key: views.KeyRemove, Value: "projects"})
	if rec := g.call("GET", api.Prefix+"schedules", nil, g.personCookie); rec.Code != http.StatusOK {
		t.Errorf("a view the admin added answered %d", rec.Code)
	}
	if rec := g.call("GET", api.Prefix+"projects", nil, g.personCookie); errorCodeOf(rec) != api.CodeViewOff {
		t.Errorf("a view the admin took away answered %d", rec.Code)
	}
	rec = g.call("GET", admin+"/views", nil, g.adminCookie)
	json.Unmarshal(rec.Body.Bytes(), &given)
	for _, v := range given.Views {
		switch v.ID {
		case "scheduled":
			if v.InSet || !v.On {
				t.Errorf("scheduled, added: %+v", v)
			}
		case "projects":
			if !v.InSet || v.On {
				t.Errorf("projects, taken away: %+v", v)
			}
		}
	}
	if !slices.Equal(given.Add, []string{"scheduled"}) || !slices.Equal(given.Remove, []string{"projects"}) || strings.Contains(rec.Body.String(), "hidden") {
		t.Errorf("the admin's read is %s", rec.Body.String())
	}
}

// The admin keeps the view sets: a set of their own is made, changed and
// removed, in the admin log with its views before and after; full cannot
// be changed; a person's session opens none of it; and a person on a set
// that was removed has the always-on views alone.
func TestTheAdminKeepsTheViewSets(t *testing.T) {
	g := newViewsRig(t, nil)
	sets := api.AdminPrefix + "view-sets"
	read := func(rec interface{ Bytes() []byte }) adminapi.ViewSetsReply {
		var reply adminapi.ViewSetsReply
		if err := json.Unmarshal(rec.Bytes(), &reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	rec := g.call("GET", sets, nil, g.adminCookie)
	got := read(rec.Body)
	if rec.Code != http.StatusOK || len(got.Sets) != 2 || got.Sets[0].Name != views.Full || !got.Sets[0].Fixed || got.Sets[1].Name != views.Simple || len(got.Views) != len(views.IDs()) {
		t.Fatalf("the view sets answered %d %s", rec.Code, rec.Body.String())
	}
	for _, v := range got.Views {
		if v.ID == "artifacts" && (!slices.Contains(v.Tools, "create_artifact") || len(v.Routes) == 0 || !slices.Contains(v.Screens, "/artifacts")) {
			t.Errorf("the artifacts view is shown as %+v", v)
		}
	}
	for _, method := range []string{"GET", "PUT"} {
		if rec := g.call(method, sets, adminapi.ViewSetBody{Name: "family", Views: []string{"chat"}}, g.personCookie); rec.Code != http.StatusForbidden || errorCodeOf(rec) != "not_admin" {
			t.Errorf("a person's %s of the view sets answered %d %s", method, rec.Code, errorCodeOf(rec))
		}
	}
	refusals := []struct {
		body   adminapi.ViewSetBody
		status int
		code   string
	}{
		{adminapi.ViewSetBody{Name: views.Full, Views: []string{"chat"}}, http.StatusForbidden, "fixed_set"},
		{adminapi.ViewSetBody{Name: "Family Set", Views: []string{"chat"}}, http.StatusBadRequest, "bad_set"},
		{adminapi.ViewSetBody{Name: "family", Views: []string{"chat", "nothing"}}, http.StatusBadRequest, "bad_set"},
		{adminapi.ViewSetBody{Name: "family", Remove: true}, http.StatusNotFound, "not_found"},
		{adminapi.ViewSetBody{Name: views.Simple, Remove: true}, http.StatusForbidden, "fixed_set"},
		{adminapi.ViewSetBody{Name: views.Full, Remove: true}, http.StatusForbidden, "fixed_set"},
		{adminapi.ViewSetBody{Views: []string{"chat"}}, http.StatusBadRequest, "bad_request"},
	}
	for _, r := range refusals {
		if rec := g.call("PUT", sets, r.body, g.adminCookie); rec.Code != r.status || errorCodeOf(rec) != r.code {
			t.Errorf("%+v answered %d %s, want %d %s", r.body, rec.Code, errorCodeOf(rec), r.status, r.code)
		}
	}

	rec = g.call("PUT", sets, adminapi.ViewSetBody{Name: "family", Views: []string{"memory", "scheduled"}}, g.adminCookie)
	got = read(rec.Body)
	if rec.Code != http.StatusOK || len(got.Sets) != 3 || got.Sets[2].Name != "family" || strings.Join(got.Sets[2].Views, ",") != "chat,scheduled,memory,settings.general" {
		t.Fatalf("making a set answered %d %s", rec.Code, rec.Body.String())
	}
	if got.Change == nil || got.Change.Key != "view_sets.family" || got.Change.Old != "" || got.Change.New != "chat,scheduled,memory,settings.general" {
		t.Errorf("the change is %+v", got.Change)
	}
	// It is in the admin log, before and after, with the old and the new.
	db, err := adminaccount.Open(g.in.Dir())
	if err != nil {
		t.Fatal(err)
	}
	logged, err := db.Log(context.Background(), audit.Filter{RequestID: rec.Header().Get("X-Request-Id")})
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range logged {
		found = found || (e.Outcome == audit.OutcomeOK && strings.Contains(e.Sent, `"key":"view_sets.family"`) && strings.Contains(e.Sent, `"old":""`) && strings.Contains(e.Sent, "scheduled"))
	}
	if !found {
		t.Errorf("the change is not in the admin log: %+v", logged)
	}

	// A person on the admin's own set has its views; changed, the change
	// holds at their next call; removed, they have the always-on views.
	admin := api.AdminPrefix + "people/" + g.person + "/settings"
	if rec, _ := g.change(admin, adminapi.ChangeBody{Key: views.KeySet, Value: "family"}); rec.Code != http.StatusOK {
		t.Fatalf("putting the person on family answered %d %s", rec.Code, rec.Body.String())
	}
	if got := idsOf(g.myViews().Views); got != "chat,scheduled,memory,settings.general" {
		t.Errorf("on family the person has %s", got)
	}
	g.call("PUT", sets, adminapi.ViewSetBody{Name: "family", Views: []string{"usage"}}, g.adminCookie)
	if got := idsOf(g.myViews().Views); got != "chat,settings.general,usage" {
		t.Errorf("after the set changed the person has %s", got)
	}
	rec = g.call("PUT", sets, adminapi.ViewSetBody{Name: "family", Remove: true}, g.adminCookie)
	if got := read(rec.Body); rec.Code != http.StatusOK || len(got.Sets) != 2 || got.Change == nil || got.Change.Old != "chat,settings.general,usage" || got.Change.New != "" {
		t.Fatalf("removing a set answered %d %s", rec.Code, rec.Body.String())
	}
	if got := idsOf(g.myViews().Views); got != "chat,settings.general" {
		t.Errorf("with their set gone the person has %s: a set that is gone gives nothing, never everything", got)
	}
	var given adminview.PersonViews
	rec = g.call("GET", api.AdminPrefix+"people/"+g.person+"/views", nil, g.adminCookie)
	if json.Unmarshal(rec.Body.Bytes(), &given) != nil || !given.SetMissing || given.Set != "family" {
		t.Errorf("the admin's read does not say the set is gone: %s", rec.Body.String())
	}

	// Simple can be changed, and put back as shipped.
	rec = g.call("PUT", sets, adminapi.ViewSetBody{Name: views.Simple, Views: []string{"memory"}}, g.adminCookie)
	if got := read(rec.Body); rec.Code != http.StatusOK || !got.Sets[1].Changed || strings.Join(got.Sets[1].Views, ",") != "chat,memory,settings.general" {
		t.Errorf("changing simple answered %d %s", rec.Code, rec.Body.String())
	}
	rec = g.call("PUT", sets, adminapi.ViewSetBody{Name: views.Simple, Remove: true}, g.adminCookie)
	if got := read(rec.Body); rec.Code != http.StatusOK || got.Sets[1].Changed || strings.Join(got.Sets[1].Views, ",") != "chat,projects,artifacts,settings.general" {
		t.Errorf("putting simple back answered %d %s", rec.Code, rec.Body.String())
	}
}

// A person without the scheduled view keeps their schedules, held: none
// starts a run while the view is off, and the due times that passed are
// not made up when the view returns.
func TestSchedulesAreHeldWithoutTheView(t *testing.T) {
	var now atomic.Pointer[time.Time]
	set := func(at string) {
		at2, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		now.Store(&at2)
	}
	set("2026-11-24T09:00:00Z")
	g := newViewsRig(t, func(c *Config) {
		c.Clock = func() time.Time { return *now.Load() }
		c.Schedules.Poll = 20 * time.Millisecond
	})
	rec := g.call("POST", api.Prefix+"schedules", schedules.ScheduleBody{Name: "Harbour note", Prompt: "What does the harbour board say?", Recurrence: schedules.Recurrence{Kind: schedules.KindDaily, Time: "07:00"}}, g.personCookie)
	var made schedules.Schedule
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &made) != nil || made.ID == "" {
		t.Fatalf("making a schedule answered %d %s", rec.Code, rec.Body.String())
	}
	admin := api.AdminPrefix + "people/" + g.person + "/settings"
	if rec, _ := g.change(admin, adminapi.ChangeBody{Key: views.KeySet, Value: views.Simple}); rec.Code != http.StatusOK {
		t.Fatalf("putting the person on simple answered %d", rec.Code)
	}
	// Two mornings pass while the view is off.
	set("2026-11-26T10:10:00Z")
	time.Sleep(300 * time.Millisecond)
	if rec := g.call("GET", api.Prefix+"schedules/"+made.ID, nil, g.personCookie); errorCodeOf(rec) != api.CodeViewOff {
		t.Fatalf("the schedule's route answered %d without the view", rec.Code)
	}
	if rec := g.call("POST", api.Prefix+"schedules/"+made.ID+"/run", nil, g.personCookie); errorCodeOf(rec) != api.CodeViewOff {
		t.Fatalf("run now answered %d without the view", rec.Code)
	}
	// The view returns: the schedule is there, it never ran, and the due
	// times that passed are not made up.
	if rec, _ := g.change(admin, adminapi.ChangeBody{Key: views.KeySet, Reset: true}); rec.Code != http.StatusOK {
		t.Fatalf("putting the person back on full answered %d", rec.Code)
	}
	time.Sleep(300 * time.Millisecond)
	var got schedules.ScheduleReply
	rec = g.call("GET", api.Prefix+"schedules/"+made.ID, nil, g.personCookie)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
		t.Fatalf("the schedule answered %d %s once the view returned", rec.Code, rec.Body.String())
	}
	if len(got.Runs) != 0 || !got.Schedule.Enabled || got.Schedule.Next == nil || !got.Schedule.Next.After(*now.Load()) {
		t.Errorf("after the view returned the schedule has %d runs and is next due at %v", len(got.Runs), got.Schedule.Next)
	}
}

// offeredIn reads, from the person's audit log, what the first model call
// of their newest turn was sent: the tools on offer are in it by name.
func (g *adminRig) offeredIn(text string) string {
	g.t.Helper()
	g.send(text)
	s, err := g.in.Store(g.person)
	if err != nil {
		g.t.Fatal(err)
	}
	defer s.Close()
	calls, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindModel})
	if err != nil || len(calls) == 0 {
		g.t.Fatalf("the turn left no model call in the log: %v", err)
	}
	// The entry a call starts with holds what was sent.
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Sent != "" {
			return calls[i].Sent
		}
	}
	g.t.Fatal("no model call in the log holds what was sent")
	return ""
}

// On the real handler a person's turn is offered the tools of the views
// they have and no others: on simple, the artifact tools and not the ones
// that start a background task or sub-agents.
func TestAPersonOnSimpleIsOfferedOnlyTheirToolsOnTheRealHandler(t *testing.T) {
	g := newViewsRig(t, nil)
	named := func(sent, tool string) bool { return strings.Contains(sent, `"`+tool+`"`) }
	before := g.offeredIn("Which day is market day?")
	for _, tool := range []string{"create_artifact", "run_subagents", "start_background_task", "current_time"} {
		if !named(before, tool) {
			t.Fatalf("on full the turn was not offered %s, so the test proves nothing", tool)
		}
	}
	admin := api.AdminPrefix + "people/" + g.person + "/settings"
	if rec, _ := g.change(admin, adminapi.ChangeBody{Key: views.KeySet, Value: views.Simple}); rec.Code != http.StatusOK {
		t.Fatalf("putting the person on simple answered %d", rec.Code)
	}
	after := g.offeredIn("Which day is market day?")
	for _, tool := range []string{"run_subagents", "start_background_task", "propose_research"} {
		if named(after, tool) {
			t.Errorf("on simple the turn was offered %s", tool)
		}
	}
	for _, tool := range []string{"create_artifact", "current_time", "web_search"} {
		if !named(after, tool) {
			t.Errorf("on simple the turn was not offered %s", tool)
		}
	}
	// With artifacts taken away too, their tools go.
	g.change(admin, adminapi.ChangeBody{Key: views.KeyRemove, Value: "artifacts"})
	if last := g.offeredIn("Which day is market day?"); named(last, "create_artifact") || named(last, "read_artifact") || !named(last, "current_time") {
		t.Error("with artifacts taken away the turn was still offered an artifact tool, or lost another")
	}
}
