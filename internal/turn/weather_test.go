package turn

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/adapters/fake"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/weather"
	"github.com/jonathanmkosar/keystone/internal/weather/weathertest"
	"github.com/jonathanmkosar/keystone/settings"
)

// The built-in weather connector in a turn (P7-11): asked with no place,
// it takes the person's position as get_location finds it, then their
// weather.home, rounded to location.decimals; the call is in the person's
// audit log and its result is outside content. The weather sources are a
// stand-in on this machine, and every place is invented.

const weatherScripts = `{"test_data":true,"scripts":[
	{"name":"the weather","when":{"user_text":"What is the weather?"},"steps":[
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"tool_call","id":"call_weather","name":"weather_current","input":{}}]},"stop_reason":"tool_call","usage":{"input_tokens":10,"output_tokens":5}}},
		{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"Light rain."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]},
	{"name":"anything else","when":{},"steps":[{"reply":{"message":{"role":"assistant","blocks":[{"type":"text","text":"A plain answer."}]},"stop_reason":"end","usage":{"input_tokens":10,"output_tokens":5}}}]}
]}`

func TestWeatherInATurnTakesThePositionThenTheHomePlace(t *testing.T) {
	g := newRig(t)
	sv := weathertest.NewStandin()
	t.Cleanup(sv.Close)
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.StreamPoll = 50 * time.Millisecond
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	o, err := connectors.ReadOptions(func(key string) (string, bool) {
		s, ok := settings.Lookup(reg, key)
		return s.Default, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	o.Install = g.install
	o.Weather.Endpoints, o.Weather.OnThisMachine = sv.Endpoints(), true
	o.Weather.Locate = func(ctx context.Context, in tools.Input) (weather.Position, error) {
		p, err := PersonPosition(ctx, in)
		return weather.Position{Known: p.Known, Coordinates: p.Coordinates, Latitude: p.Latitude, Longitude: p.Longitude, Place: p.Place, Source: p.Source, Why: p.Why}, err
	}
	if err := o.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	set, err := adapters.Fake(g.fx.Scripts, fake.Options{DeltaSize: 12})
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(Options{Install: g.install, Config: cfg, PageLimit: 50, TestProvider: scripted(t, weatherScripts), Adapters: set, Tools: tools.New(), Connectors: connectors.NewPool(o, t.Logf)})
	runner.Recover()
	h, err := api.Handler(api.Options{Install: g.install, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute}, append(append(Routes(runner), ApprovalRoutes(runner)...), LocationRoutes(runner)...))
	if err != nil {
		t.Fatal(err)
	}
	served := &served{g: g, runner: runner, server: httptest.NewServer(h), tokens: map[string]string{}}
	t.Cleanup(served.stop)
	g.with(g.test.ID, func(s *tenant.Store) {
		token, _, err := signin.SignIn(s, g.fx.Password, g.signIn)
		if err != nil {
			t.Fatal(err)
		}
		served.tokens[g.test.ID] = token
		// The home place, as invented coordinates more exact than the
		// person's two decimals, and a short wait for a page.
		for key, v := range map[string]string{KeyWeatherHome: "12.34567, -45.67891", KeyLocationTimeout: "1s"} {
			if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, key, v); err != nil {
				t.Fatal(err)
			}
		}
	})

	// Without get_location allowed for the account: the home place, and the
	// page is not asked.
	events, _, requestID := served.send(g.test.ID, served.newChat(g.test.ID), `{"text":"What is the weather?"}`)
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	r := results(t, events)["call_weather"]
	if r.IsError || !strings.Contains(said(r), "For 12.35, -45.68, rounded to about 1 km: the person's home place, as they set it.") ||
		!strings.Contains(said(r), weather.OpenMeteoAttribution) || !tools.IsOutside(seam.Block{Type: seam.BlockToolResult, Content: r.Content}) {
		t.Errorf("the weather with the home place gave %+v", r)
	}
	for _, e := range events {
		if e.name == EventLocationRequest {
			t.Error("the page was asked for the position without get_location allowed")
		}
	}
	reqs := sv.Requests()
	if len(reqs) != 1 || reqs[0].Query.Get("latitude") != "12.35" || reqs[0].Query.Get("longitude") != "-45.68" {
		t.Errorf("the stand-in was sent %+v", reqs)
	}
	var outcomes []string
	for _, e := range g.toolEntries(requestID) {
		outcomes = append(outcomes, e.Action+":"+string(e.Outcome))
	}
	if got := strings.Join(outcomes, " "); got != "weather_current:started weather_current:ok" {
		t.Errorf("the call is in the person's audit log as %s", got)
	}

	// With get_location allowed always and no answer from the page: the last
	// position Keystone knew.
	g.with(g.test.ID, func(s *tenant.Store) {
		if _, err := s.DB().Exec("INSERT INTO tool_policies(tool, policy, updated_at) VALUES(?, 'always', ?)", ToolGetLocation, stamp()); err != nil {
			t.Fatal(err)
		}
		if err := keepLast(s, Position{Latitude: 41.2345, Longitude: -87.6543, Decimals: 4, ReadAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	})
	events, _, _ = served.send(g.test.ID, served.newChat(g.test.ID), `{"text":"What is the weather?"}`)
	if r := results(t, events)["call_weather"]; r.IsError || !strings.Contains(said(r), "For 41.23, -87.65, rounded to about 1 km: the person's last known position.") {
		t.Errorf("the weather with the last known position gave %+v", r)
	}
	if reqs := sv.Requests(); len(reqs) != 2 || reqs[1].Query.Get("latitude") != "41.23" {
		t.Errorf("the stand-in was sent %+v", reqs)
	}
}
