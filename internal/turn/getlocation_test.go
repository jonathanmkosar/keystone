package turn

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/settings"
)

// Location when the agent needs it (P10-08): every line of the spec's
// proof. The positions are invented: points in the open Atlantic.

const whereAmI = "Where am I?"

// getLocationScripts: "Where am I?" calls get_location once and then
// answers with the position in its words, as a model might.
const getLocationScripts = `{"test_data":true,"scripts":[
	{"name":"where","when":{"user_text":"Where am I?"},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_loc","name":"get_location","input":{}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Near 12.35, -45.68: calm water."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

// offered keeps the tools each request offered.
type offered struct {
	inner seam.Provider
	mu    sync.Mutex
	tools [][]string
}

func (p *offered) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	var names []string
	for _, t := range req.Tools {
		names = append(names, t.Name)
	}
	p.mu.Lock()
	p.tools = append(p.tools, names)
	p.mu.Unlock()
	return p.inner.Stream(ctx, req, emit)
}

func (p *offered) lastOffered() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.tools) == 0 {
		return nil
	}
	return p.tools[len(p.tools)-1]
}

// serveGetLocation starts a server whose test tenant's model calls
// get_location, with the location route beside the chat and approval routes.
func (g *rig) serveGetLocation() (*served, *offered) {
	g.t.Helper()
	reg := tools.New()
	if err := AddLocationTool(reg); err != nil {
		g.t.Fatal(err)
	}
	p := &offered{inner: scripted(g.t, getLocationScripts)}
	sv := g.serveTools(p, reg, nil)
	routes := append(append(Routes(sv.runner), ApprovalRoutes(sv.runner)...), LocationRoutes(sv.runner)...)
	h, err := api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, routes)
	if err != nil {
		g.t.Fatal(err)
	}
	sv.server.Close()
	sv.server = httptest.NewServer(h)
	return sv, p
}

// setFor stores a person's own value for a setting of the registry reg.
func (g *rig) setIn(tenantID string, reg []settings.Setting, key, value string) {
	g.t.Helper()
	g.with(tenantID, func(s *tenant.Store) {
		if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, key, value); err != nil {
			g.t.Fatal(err)
		}
	})
}

func shipped(t *testing.T) []settings.Setting {
	t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// withHome is the shipped registry with the weather connector's home place
// in it, as P7-11 will add it.
func withHome(t *testing.T) []settings.Setting {
	t.Helper()
	reg := shipped(t)
	if _, ok := settings.Lookup(reg, KeyWeatherHome); ok {
		return reg
	}
	reg = append(reg, settings.Setting{Key: KeyWeatherHome, Lane: "weather", Type: "string", Scope: settings.ScopeTenant, Description: "The person's home place."})
	sort.Slice(reg, func(i, j int) bool { return reg[i].Key < reg[j].Key })
	return reg
}

// pageAnswer is what the stand-in page does with a pending request: a
// position, a problem, or nothing at all.
type pageAnswer struct {
	lat, lon float64
	problem  string
	silent   bool
}

// sendLocating sends a message and reads its stream as a page would:
// each approval that asks is answered with the decision ("account",
// "approve", "decline" or none), and each pending location request with
// the page's answer. It returns the events and the requests' answers.
func (sv *served) sendLocating(tenantID, chatID, text, decision string, page pageAnswer) (events []event, turnID, requestID string, answered []LocationRequest) {
	sv.g.t.Helper()
	body, _ := json.Marshal(SendBody{Text: text})
	resp := sv.request(tenantID, "POST", "chats/"+chatID+"/turns", string(body), nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		sv.g.t.Fatalf("sending a message answered %d: %s", resp.StatusCode, raw)
	}
	turnID = resp.Header.Get("X-Turn-Id")
	events = readEvents(sv.g.t, resp.Body, func(e event) {
		switch e.name {
		case EventApproval:
			var a Approval
			e.into(sv.g.t, &a)
			if a.Status != ApprovalPending || decision == "" {
				return
			}
			how := decision
			if decision == "account" {
				sv.setPolicyFor(tenantID, a.Tool, "always")
				how = "approve"
			}
			sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/approvals/"+a.ID+"/"+how, "", http.StatusOK, nil)
		case EventLocationRequest:
			var lr LocationRequest
			e.into(sv.g.t, &lr)
			if lr.Status != LocationPending || page.silent {
				return
			}
			var ans string
			if page.problem != "" {
				ans = `{"request":"` + lr.ID + `","problem":"` + page.problem + `"}`
			} else {
				raw, _ := json.Marshal(map[string]any{"request": lr.ID, "latitude": page.lat, "longitude": page.lon})
				ans = string(raw)
			}
			var got LocationRequest
			sv.call(tenantID, "POST", "chats/"+chatID+"/turns/"+turnID+"/location", ans, http.StatusOK, &got)
			answered = append(answered, got)
		}
	})
	return events, turnID, resp.Header.Get("X-Request-Id"), answered
}

func locationEvents(t *testing.T, events []event) []LocationRequest {
	t.Helper()
	var out []LocationRequest
	for _, e := range events {
		if e.name == EventLocationRequest {
			var lr LocationRequest
			e.into(t, &lr)
			out = append(out, lr)
		}
	}
	return out
}

func toolPolicy(t *testing.T, sv *served, tenantID string) ToolPolicy {
	t.Helper()
	var all ToolsReply
	sv.call(tenantID, "GET", "tools", "", http.StatusOK, &all)
	for _, tp := range all.Tools {
		if tp.Name == ToolGetLocation {
			return tp
		}
	}
	t.Fatalf("GET tools does not list %s: %+v", ToolGetLocation, all.Tools)
	return ToolPolicy{}
}

// The spec's first line: a new person's first get_location shows the card.
// "Allow for my account" stores always, and the next call reads the
// position with no card.
func TestANewPersonIsAskedOnceForTheirAccount(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	if tp := toolPolicy(t, sv, g.test.ID); tp.Default != "ask" || tp.Policy != "ask" || tp.Overridden || !tp.ReadOnly || !tp.Inside {
		t.Fatalf("a new person's get_location is %+v, want ask by default", tp)
	}
	first := sv.newChat(g.test.ID)
	events, _, _, answered := sv.sendLocating(g.test.ID, first, whereAmI, "account", pageAnswer{lat: 12.345678, lon: -45.678912})
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v: %s", end, names(events))
	}
	asked := approvalEvents(t, events)
	if len(asked) != 2 || asked[0].Tool != ToolGetLocation || asked[0].Reason != "policy" || !strings.Contains(asked[0].Why, "only once you allow it") {
		t.Fatalf("the first call asked %+v", asked)
	}
	if got := names(events); !strings.Contains(got, "approval approval location_request location_request tool_result") {
		t.Errorf("the stream was %s", got)
	}
	if len(answered) != 1 || answered[0].Status != LocationAnswered || answered[0].Decimals != 2 {
		t.Errorf("the page's answer was taken as %+v", answered)
	}
	r := results(t, events)["call_loc"]
	want := "The person's approximate location: 12.35, -45.68 (rounded to about 1 km), read from their device just now."
	if r.IsError || said(r) != want {
		t.Errorf("get_location gave %q", said(r))
	}
	if tp := toolPolicy(t, sv, g.test.ID); tp.Policy != "always" || !tp.Overridden || tp.Default != "ask" {
		t.Errorf("after Allow for my account get_location is %+v", tp)
	}

	// The next call, in another chat, reads the position with no card.
	next := sv.newChat(g.test.ID)
	events, _, _, answered = sv.sendLocating(g.test.ID, next, whereAmI, "", pageAnswer{lat: 12.351, lon: -45.684})
	if a := approvalEvents(t, events); len(a) != 0 {
		t.Errorf("the next call asked again: %+v", a)
	}
	if len(answered) != 1 || said(results(t, events)["call_loc"]) != want {
		t.Errorf("the next call gave %q after %d answers", said(results(t, events)["call_loc"]), len(answered))
	}
	if lr := locationEvents(t, events); len(lr) != 2 || lr[0].Status != LocationPending || lr[1].Status != LocationAnswered || lr[0].CallID != "call_loc" || lr[0].TimeoutMS != 10000 {
		t.Errorf("the location requests were %+v", lr)
	}
}

// "Allow this time" runs the call once and stores nothing; "Don't allow"
// refuses it; Settings can change the answer either way.
func TestDontAllowRefusesItAndSettingsCanChangeIt(t *testing.T) {
	g := newRig(t)
	sv, p := g.serveGetLocation()
	page := pageAnswer{lat: 12.345, lon: -45.678}

	once := sv.newChat(g.test.ID)
	events, _, _, answered := sv.sendLocating(g.test.ID, once, whereAmI, "approve", page)
	if len(approvalEvents(t, events)) != 2 || len(answered) != 1 {
		t.Fatalf("Allow this time: %s", names(events))
	}
	if tp := toolPolicy(t, sv, g.test.ID); tp.Overridden || tp.Policy != "ask" {
		t.Errorf("Allow this time stored a policy: %+v", tp)
	}

	no := sv.newChat(g.test.ID)
	events, _, requestID, answered := sv.sendLocating(g.test.ID, no, whereAmI, "decline", page)
	if r := results(t, events)["call_loc"]; !r.IsError || said(r) != textDeclined || len(answered) != 0 || len(locationEvents(t, events)) != 0 {
		t.Errorf("Don't allow gave %+v with %d location requests", r, len(locationEvents(t, events)))
	}
	if entries := g.toolEntries(requestID); len(entries) != 2 || entries[1].Outcome != audit.OutcomeRefused {
		t.Errorf("the refused call is recorded as %+v", entries)
	}

	// Settings, off: the tool is not offered, and a call is refused.
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "never")
	off := sv.newChat(g.test.ID)
	events, _, _, _ = sv.sendLocating(g.test.ID, off, whereAmI, "", page)
	if r := results(t, events)["call_loc"]; !r.IsError || said(r) != textNever {
		t.Errorf("with the policy never the call gave %+v", r)
	}
	for _, name := range p.lastOffered() {
		if name == ToolGetLocation {
			t.Error("get_location is offered while it is off")
		}
	}

	// Settings, allowed: it runs with no card.
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	on := sv.newChat(g.test.ID)
	events, _, _, answered = sv.sendLocating(g.test.ID, on, whereAmI, "", page)
	if len(approvalEvents(t, events)) != 0 || len(answered) != 1 {
		t.Errorf("with the policy always: %s", names(events))
	}
}

// The spec's second line: with the policy always, a turn on the open page
// gets a position rounded to location.decimals by the page and again by the
// server, whatever the page sent.
func TestThePositionIsRoundedByThePageAndAgainByTheServer(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	g.setIn(g.test.ID, shipped(t), KeyLocationDecimals, "1")
	id := sv.newChat(g.test.ID)
	// A page that did not round: the server does.
	events, _, requestID, answered := sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{lat: 12.345678, lon: -45.678912})
	if lr := locationEvents(t, events); len(lr) == 0 || lr[0].Decimals != 1 {
		t.Fatalf("the request told the page to round to %+v", lr)
	}
	if len(answered) != 1 || answered[0].Decimals != 1 {
		t.Errorf("the answer was taken as %+v", answered)
	}
	if got := said(results(t, events)["call_loc"]); !strings.Contains(got, "12.3, -45.7 (rounded to about 11 km)") {
		t.Errorf("get_location gave %q", got)
	}
	for _, e := range g.toolEntries(requestID) {
		if strings.Contains(e.Received, "12.34") || strings.Contains(e.Received, "45.67") {
			t.Errorf("the audit log holds a position closer than the setting: %s", e.Received)
		}
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		var lat, lon float64
		var d int
		if err := s.DB().QueryRow("SELECT latitude, longitude, decimals FROM location_last").Scan(&lat, &lon, &d); err != nil || lat != 12.3 || lon != -45.7 || d != 1 {
			t.Errorf("the last known position is %v, %v to %d decimals (%v)", lat, lon, d, err)
		}
		if err := s.DB().QueryRow("SELECT latitude, longitude, decimals FROM location_answers WHERE call_id = 'call_loc'").Scan(&lat, &lon, &d); err != nil || lat != 12.3 || lon != -45.7 {
			t.Errorf("the answer kept beside the call is %v, %v (%v)", lat, lon, err)
		}
	})
}

// The spec's third line: with no answer in time, or a page that gives
// none, the last known position if it is young enough, then weather.home,
// then "no position known".
func TestWithNoAnswerTheFallbacksAnswerInOrder(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	if err := sv.runner.setup(); err != nil {
		t.Fatal(err)
	}
	reg := withHome(t)
	sv.runner.reg = reg
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	g.setIn(g.test.ID, reg, KeyLocationTimeout, "1s")

	// No answer in time, nothing known, no home place.
	id := sv.newChat(g.test.ID)
	events, _, _, _ := sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{silent: true})
	got := said(results(t, events)["call_loc"])
	if !strings.HasPrefix(got, "No position is known: their device did not answer within 1s") {
		t.Errorf("with nothing known get_location gave %q", got)
	}
	if lr := locationEvents(t, events); len(lr) != 2 || lr[1].Status != LocationTimedOut {
		t.Errorf("the requests were %+v", lr)
	}

	// The browser refused: the home place, as a name.
	g.setIn(g.test.ID, reg, KeyWeatherHome, "Harbourtown")
	id = sv.newChat(g.test.ID)
	events, _, _, _ = sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{problem: "Keystone may not use your location."})
	got = said(results(t, events)["call_loc"])
	if got != "The person's home place, as they set it: Harbourtown. Their position now is not known: their device gave none (Keystone may not use your location)." {
		t.Errorf("with a home place get_location gave %q", got)
	}
	if lr := locationEvents(t, events); len(lr) != 2 || lr[1].Status != LocationRefused {
		t.Errorf("the requests were %+v", lr)
	}

	// The home place as coordinates, rounded.
	g.setIn(g.test.ID, reg, KeyWeatherHome, "12.3456, -45.6789")
	id = sv.newChat(g.test.ID)
	events, _, _, _ = sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{silent: true})
	if got = said(results(t, events)["call_loc"]); !strings.HasPrefix(got, "The person's home place, as they set it: 12.35, -45.68 (rounded to about 1 km).") {
		t.Errorf("with home coordinates get_location gave %q", got)
	}

	// A young last known position comes before the home place.
	g.with(g.test.ID, func(s *tenant.Store) {
		if err := keepLast(s, Position{Latitude: 12.4, Longitude: -45.6, Decimals: 2, ReadAt: time.Now().Add(-2 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	})
	id = sv.newChat(g.test.ID)
	events, _, _, _ = sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{silent: true})
	if got = said(results(t, events)["call_loc"]); got != "The person's approximate location: 12.40, -45.60 (rounded to about 1 km), the last position Keystone knew, read about 2 hours ago. Their position now is not known: their device did not answer within 1s." {
		t.Errorf("with a last known position get_location gave %q", got)
	}

	// Older than location.keep_for, it is passed over and removed.
	g.setIn(g.test.ID, reg, KeyLocationKeepFor, "1h")
	id = sv.newChat(g.test.ID)
	events, _, _, _ = sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{silent: true})
	if got = said(results(t, events)["call_loc"]); !strings.HasPrefix(got, "The person's home place") {
		t.Errorf("with a stale last known position get_location gave %q", got)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM location_last").Scan(&n); err != nil || n != 0 {
			t.Errorf("the stale position is still kept (%d rows, %v)", n, err)
		}
	})
}

// The spec's third line, last part: a run with no page, such as a scheduled
// run, never waits: it goes straight to the fallbacks, and no request is
// sent.
func TestARunWithNoPageNeverWaits(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	g.setIn(g.test.ID, shipped(t), KeyLocationTimeout, "30s")
	id := sv.newChat(g.test.ID)
	began := time.Now()
	var turnID string
	g.with(g.test.ID, func(s *tenant.Store) {
		tn, err := sv.runner.Send(context.Background(), s, id, "check-request", "schedule", SendBody{Text: whereAmI}, Carry{})
		if err != nil {
			t.Fatal(err)
		}
		turnID = tn.ID
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			tr, err := getTurn(context.Background(), s, id, turnID)
			if err != nil {
				t.Fatal(err)
			}
			if ended(tr) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the run did not end")
			}
		}
	})
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("a run with no page took %s: it waited for a page", took)
	}
	resp := sv.request(g.test.ID, "GET", "chats/"+id+"/turns/"+turnID+"/events", "", nil)
	defer resp.Body.Close()
	events := readEvents(t, resp.Body, nil)
	if len(locationEvents(t, events)) != 0 {
		t.Errorf("a run with no page asked a page: %s", names(events))
	}
	if got := said(results(t, events)["call_loc"]); !strings.HasPrefix(got, "No position is known: no page of theirs has this chat open") {
		t.Errorf("a run with no page gave %q", got)
	}
}

// The spec's fourth line: the last known position expires after
// location.keep_for, by the sweep as well as on each read.
func TestTheLastKnownPositionExpires(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	reg := shipped(t)
	g.setIn(g.test.ID, reg, KeyLocationKeepFor, "6h")
	now := time.Now()
	g.with(g.test.ID, func(s *tenant.Store) {
		if err := keepLast(s, Position{Latitude: 12.35, Longitude: -45.68, Decimals: 2, ReadAt: now.Add(-5 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := lastKnown(context.Background(), s, 6*time.Hour, now); err != nil || !ok {
			t.Fatalf("a five hours old position is not known (%v)", err)
		}
	})
	if n := sv.runner.SweepLocationsNow(now); n != 0 {
		t.Errorf("the sweep removed %d positions younger than location.keep_for", n)
	}
	if n := sv.runner.SweepLocationsNow(now.Add(2 * time.Hour)); n != 1 {
		t.Errorf("the sweep removed %d positions older than location.keep_for, want 1", n)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		if _, ok, err := lastKnown(context.Background(), s, 6*time.Hour, now.Add(2*time.Hour)); err != nil || ok {
			t.Errorf("an expired position is still known (%v)", err)
		}
	})

	// With location.keep_for at 0s, a reading is not kept at all.
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	g.setIn(g.test.ID, reg, KeyLocationKeepFor, "0s")
	id := sv.newChat(g.test.ID)
	sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{lat: 12.35, lon: -45.68})
	g.with(g.test.ID, func(s *tenant.Store) {
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM location_last").Scan(&n); err != nil || n != 0 {
			t.Errorf("with location.keep_for at 0s a reading was kept (%d, %v)", n, err)
		}
	})
}

// The spec's last line: every read is in the audit log, and the memory pass
// never sees a position, not even one the model wrote into its reply.
func TestEveryReadIsRecordedAndTheMemoryPassSeesNoPosition(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	id := sv.newChat(g.test.ID)
	events, turnID, requestID, _ := sv.sendLocating(g.test.ID, id, whereAmI, "", pageAnswer{lat: 12.345678, lon: -45.678912})
	if last(t, events).Status != StatusDone {
		t.Fatalf("the turn did not end: %s", names(events))
	}
	entries := g.toolEntries(requestID)
	if len(entries) != 2 || entries[0].Action != ToolGetLocation || entries[0].Outcome != audit.OutcomeStarted || entries[1].Outcome != audit.OutcomeOK ||
		!strings.Contains(entries[1].Received, "12.35, -45.68") {
		t.Fatalf("the read is recorded as %+v", entries)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		tr, err := getTurn(context.Background(), s, id, turnID)
		if err != nil {
			t.Fatal(err)
		}
		x, err := sv.runner.exchange(s, tr)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(x.Reply, "12.35") || strings.Contains(x.Reply, "45.68") || !strings.Contains(x.Reply, "[a position]") || strings.Contains(x.Person, "12.3") {
			t.Errorf("the memory pass reads %q and %q", x.Person, x.Reply)
		}
	})
}

// Fixed rule 1, and the route's refusals: another person cannot answer a
// request, a position out of range is refused, and a request that does not
// wait is 409.
func TestTheLocationRouteRefusesWhatItCannotTake(t *testing.T) {
	g := newRig(t)
	sv, _ := g.serveGetLocation()
	sv.setPolicyFor(g.test.ID, ToolGetLocation, "always")
	g.setIn(g.test.ID, shipped(t), KeyLocationTimeout, "2s")
	id := sv.newChat(g.test.ID)
	body, _ := json.Marshal(SendBody{Text: whereAmI})
	resp := sv.request(g.test.ID, "POST", "chats/"+id+"/turns", string(body), nil)
	defer resp.Body.Close()
	turnID := resp.Header.Get("X-Turn-Id")
	path := "chats/" + id + "/turns/" + turnID + "/location"
	readEvents(t, resp.Body, func(e event) {
		if e.name != EventLocationRequest {
			return
		}
		var lr LocationRequest
		e.into(t, &lr)
		if lr.Status != LocationPending {
			return
		}
		sv.call(g.ordinary.ID, "POST", path, `{"request":"`+lr.ID+`","latitude":12.3,"longitude":-45.6}`, http.StatusNotFound, nil)
		sv.call(g.test.ID, "POST", path, `{"request":"`+lr.ID+`","latitude":91,"longitude":-45.6}`, http.StatusBadRequest, nil)
		sv.call(g.test.ID, "POST", path, `{"request":"`+lr.ID+`","latitude":12.3}`, http.StatusBadRequest, nil)
		sv.call(g.test.ID, "POST", path, `{"request":"`+lr.ID+`"}`, http.StatusBadRequest, nil)
		sv.call(g.test.ID, "POST", path, `{"request":"0000000000000000","latitude":12.3,"longitude":-45.6}`, http.StatusConflict, nil)
		sv.call(g.test.ID, "POST", path, `{"request":"`+lr.ID+`","latitude":12.3,"longitude":-45.6}`, http.StatusOK, nil)
		sv.call(g.test.ID, "POST", path, `{"request":"`+lr.ID+`","latitude":12.3,"longitude":-45.6}`, http.StatusConflict, nil)
	})
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM location_last").Scan(&n); err != nil || n != 0 {
			t.Errorf("the other person's database holds %d positions (%v)", n, err)
		}
	})
}

// PersonPosition, for the weather connector: without the policy always it
// gives only the home place and asks nobody.
func TestPersonPositionKeepsToThePolicy(t *testing.T) {
	g := newRig(t)
	g.with(g.test.ID, func(s *tenant.Store) {
		if err := keepLast(s, Position{Latitude: 12.4, Longitude: -45.6, Decimals: 2, ReadAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		p, err := PersonPosition(context.Background(), tools.Input{Store: s})
		if err != nil || p.Known || !strings.Contains(p.Why, "has not allowed") {
			t.Errorf("without the policy always PersonPosition gave %+v (%v)", p, err)
		}
		if _, err := s.DB().Exec("INSERT INTO tool_policies(tool, policy, updated_at) VALUES(?, 'always', ?)", ToolGetLocation, stamp()); err != nil {
			t.Fatal(err)
		}
		p, err = PersonPosition(context.Background(), tools.Input{Store: s})
		if err != nil || !p.Known || p.Source != SourceLastKnown || p.Latitude != 12.4 {
			t.Errorf("with the policy always and no page PersonPosition gave %+v (%v)", p, err)
		}
	})
}

func TestPositionWordsAndAges(t *testing.T) {
	cases := map[time.Duration]string{
		10 * time.Second: "less than a minute ago",
		90 * time.Second: "a minute ago",
		25 * time.Minute: "25 minutes ago",
		70 * time.Minute: "about an hour ago",
		5 * time.Hour:    "about 5 hours ago",
		72 * time.Hour:   "about 3 days ago",
	}
	for d, want := range cases {
		if got := ageWords(d); got != want {
			t.Errorf("ageWords(%s) = %q, want %q", d, got, want)
		}
	}
	if got := withoutPositionsIn("At 12.35, -45.68 and 12.4 it is calm; 2.35 is not one.", []float64{12.35, -45.68}, 2); got != "At [a position], [a position] and 12.4 it is calm; 2.35 is not one." {
		t.Errorf("the positions were taken out as %q", got)
	}
}
