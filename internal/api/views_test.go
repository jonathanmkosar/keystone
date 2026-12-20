package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"keystone/internal/audit"
	"keystone/internal/tenant"
)

// A route of a view is refused to the person the view is off for, with 403
// view_off, in their own audit log, and its handler never runs; the same
// route runs for a person who has the view, and a route with no view runs
// for both (P15-04).
func TestARouteOfAViewThatIsOffIsRefused(t *testing.T) {
	f := newFixture(t)
	ran := 0
	f.routes = append(f.routes,
		Route{Method: "GET", Path: Prefix + "gated/{id}", View: "probe.view", Summary: "A route of a view.",
			Handle: func(w http.ResponseWriter, r *http.Request, c Call) {
				ran++
				WriteJSON(w, http.StatusOK, map[string]string{"tenant": c.Store.TenantID()})
			}},
		Route{Method: "GET", Path: Prefix + "unsure", View: "broken.view", Summary: "A route of a view that cannot be read.",
			Handle: func(w http.ResponseWriter, r *http.Request, c Call) { ran++ }},
	)
	var asked []string
	off := func(_ context.Context, s *tenant.Store, view string) (bool, error) {
		asked = append(asked, s.TenantID()+" "+view)
		if view == "broken.view" {
			return false, errors.New("an invented failure")
		}
		return s.TenantID() == f.two, nil
	}
	var err error
	if f.h, err = Handler(Options{Install: f.in, Log: NewLog(f.log), MaxBodyBytes: 1024, Heartbeat: 10 * time.Millisecond, ViewOff: off}, f.routes); err != nil {
		t.Fatal(err)
	}
	one, _ := f.signIn(f.one, passwordOne)
	two, _ := f.signIn(f.two, passwordTwo)

	if rec := f.do("GET", Prefix+"gated/7", one, ""); rec.Code != http.StatusOK || ran != 1 {
		t.Fatalf("the person who has the view got %d, and the handler ran %d times", rec.Code, ran)
	}
	rec := f.do("GET", Prefix+"gated/7", two, "")
	var body ErrorBody
	json.Unmarshal(rec.Body.Bytes(), &body)
	if rec.Code != http.StatusForbidden || body.Code != CodeViewOff || ran != 1 {
		t.Fatalf("the person without the view got %d %q, and the handler ran %d times", rec.Code, body.Code, ran)
	}
	// It is in their own log, refused, and in nobody else's.
	id := rec.Header().Get("X-Request-Id")
	var mine []audit.Entry
	for _, e := range f.entries(f.two) {
		if e.RequestID == id {
			mine = append(mine, e)
		}
	}
	if len(mine) != 2 || mine[1].Outcome != audit.OutcomeRefused || mine[1].Status != http.StatusForbidden || !strings.HasSuffix(mine[1].Action, "gated/7") {
		t.Errorf("the refusal is in the person's log as %+v", mine)
	}
	for _, e := range f.entries(f.one) {
		if e.RequestID == id {
			t.Error("the refusal is in another person's log")
		}
	}
	// A route with no view is asked nothing and runs for both.
	before := len(asked)
	if rec := f.do("GET", Prefix+"probe/9", two, ""); rec.Code != http.StatusOK || len(asked) != before {
		t.Errorf("a route with no view got %d, and the views were asked %d times", rec.Code, len(asked)-before)
	}
	// A view that cannot be read refuses, and says nothing of why.
	if rec := f.do("GET", Prefix+"unsure", one, ""); rec.Code != http.StatusInternalServerError || ran != 1 || strings.Contains(rec.Body.String(), "invented") {
		t.Errorf("a view that could not be read got %d %s", rec.Code, rec.Body.String())
	}
	// With no session the door is still the first thing met.
	if rec := f.do("GET", Prefix+"gated/7", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("no session on a view's route got %d", rec.Code)
	}
}

func TestOnlyAPersonsRouteHasAView(t *testing.T) {
	handle := func(http.ResponseWriter, *http.Request, Call) {}
	open := func(http.ResponseWriter, *http.Request) {}
	bad := [][]Route{
		{{Method: "GET", Path: Prefix + "door", Summary: "A door.", Door: true, Open: open, View: "a.view"}},
		{{Method: "GET", Path: AdminPrefix + "thing", Summary: "An admin route.", Admin: true, Handle: handle, View: "a.view"}},
		{{Method: "GET", Path: Prefix + "thing", Summary: "A route.", Handle: handle, View: "Not A View"}},
	}
	for _, routes := range bad {
		if err := Check(routes); err == nil || !strings.Contains(err.Error(), "view") {
			t.Errorf("%s %s with the view %q checked as %v", routes[0].Method, routes[0].Path, routes[0].View, err)
		}
	}
	good := []Route{{Method: "GET", Path: Prefix + "thing", Summary: "A route.", Handle: handle, View: "settings.models"}}
	if err := Check(good); err != nil {
		t.Error(err)
	}
	doc, err := Document(good, "test")
	if err != nil || !strings.Contains(string(doc), `"x-keystone-view": "settings.models"`) {
		t.Errorf("the document does not carry the route's view: %v", err)
	}
}
