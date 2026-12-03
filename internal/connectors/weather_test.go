package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/weather"
	"github.com/jonathanmkosar/keystone/internal/weather/weathertest"
)

// The built-in weather connector (P7-11), on a stand-in for Open-Meteo and
// the Weather Service on this machine only, with invented places.

type weatherRig struct {
	*sharedRig
	sv  *weathertest.Standin
	pos weather.Position
}

func newWeatherRig(t *testing.T, change func(o *Options)) *weatherRig {
	t.Helper()
	g := &weatherRig{sharedRig: newSharedRig(t)}
	g.sv = weathertest.NewStandin()
	t.Cleanup(g.sv.Close)
	g.o.Weather.Endpoints = g.sv.Endpoints()
	g.o.Weather.OnThisMachine = true
	g.o.Weather.Locate = func(ctx context.Context, in tools.Input) (weather.Position, error) { return g.pos, nil }
	if change != nil {
		change(&g.o)
	}
	g.p.Close()
	g.p = NewPool(g.o, t.Logf)
	t.Cleanup(g.p.Close)
	if err := g.o.EnsureBuiltins(bg()); err != nil {
		t.Fatal(err)
	}
	return g
}

// run calls one of person s's offered tools in a chat.
func (g *weatherRig) run(s *tenant.Store, chatID, tool, args string) (string, error) {
	g.t.Helper()
	_, run := g.p.ForCall(bg(), s, chatID, nil, nil)
	tl, ok := run[tool]
	if !ok {
		g.t.Fatalf("%s was not offered", tool)
	}
	return tl.Run(bg(), tools.Input{Store: s, ChatID: chatID, Args: json.RawMessage(args)})
}

func (g *weatherRig) chat(s *tenant.Store) string {
	g.t.Helper()
	c, err := chat.Create(s)
	if err != nil {
		g.t.Fatal(err)
	}
	return c.ID
}

func (g *weatherRig) last(path string) weathertest.Request {
	g.t.Helper()
	var out weathertest.Request
	found := false
	for _, r := range g.sv.Requests() {
		if r.Path == path {
			out, found = r, true
		}
	}
	if !found {
		g.t.Fatalf("nothing was sent to %s", path)
	}
	return out
}

func TestANewInstallHasWeatherForEveryone(t *testing.T) {
	g := newWeatherRig(t, nil)
	k, err := g.set.Get(bg(), WeatherName)
	if err != nil || k.Transport != TransportBuiltin || k.For != sharedconnectors.ForEveryone || !k.Enabled || !k.Outside ||
		k.AddedBy != sharedconnectors.ByKeystone || len(k.Tools) != 5 || k.Secret != "" {
		t.Fatalf("the install's weather connector is %+v, %v", k, err)
	}
	for _, s := range []*tenant.Store{g.ones, g.twos} {
		defs, run := g.p.ForCall(bg(), s, g.chat(s), nil, nil)
		if names(run, "weather_") != 5 {
			t.Errorf("%s was offered %d weather tools", s.TenantID(), names(run, "weather_"))
		}
		for _, name := range []string{"weather_forecast", "weather_current", "weather_history", "weather_air_quality", "weather_alerts"} {
			if tl := run[name]; !tl.ReadOnly || tl.Inside {
				t.Errorf("%s reads only %v, inside %v", name, tl.ReadOnly, tl.Inside)
			}
		}
		// Its words are Keystone's own, so it is offered with its line.
		for _, d := range defs {
			if d.Name == "weather_forecast" && !strings.Contains(d.Description, "The weather forecast for a place") {
				t.Errorf("weather_forecast is offered as %q", d.Description)
			}
		}
	}
	// Made once: a second start keeps it, and keeps it off once the admin
	// switched it off.
	e := k.Entry
	e.Enabled = false
	if _, err := g.set.Update(bg(), e); err != nil {
		t.Fatal(err)
	}
	if err := g.o.EnsureBuiltins(bg()); err != nil {
		t.Fatal(err)
	}
	all, _ := g.set.List(bg())
	if len(all) != 1 || all[0].Enabled {
		t.Errorf("after a second start the admin's connectors are %+v", all)
	}
	if _, run := g.p.ForCall(bg(), g.twos, g.chat(g.twos), nil, nil); names(run, "weather_") != 0 {
		t.Error("weather switched off by the admin was offered")
	}
	e.Enabled = true
	if _, err := g.set.Update(bg(), e); err != nil {
		t.Fatal(err)
	}
	// Switched off for person one alone.
	if err := tenantsettings.Set(bg(), g.ones, g.reg, tenantsettings.Admin, GeneralOffKey, WeatherName); err != nil {
		t.Fatal(err)
	}
	if _, run := g.p.ForCall(bg(), g.ones, g.chat(g.ones), nil, nil); names(run, "weather_") != 0 {
		t.Error("weather switched off for person one was offered to them")
	}
	if _, run := g.p.ForCall(bg(), g.twos, g.chat(g.twos), nil, nil); names(run, "weather_") != 5 {
		t.Error("weather switched off for person one was not offered to person two")
	}
	// It is switched off, never removed, and takes no token, address or
	// other name.
	if err := g.set.Remove(bg(), WeatherName); !errors.Is(err, sharedconnectors.ErrBad) {
		t.Errorf("removing weather gave %v", err)
	}
	if _, err := g.set.SetToken(bg(), WeatherName, "an invented token"); !errors.Is(err, sharedconnectors.ErrBad) {
		t.Errorf("a token for weather gave %v", err)
	}
	e.URL = "https://weather.example/mcp"
	if _, err := g.set.Update(bg(), e); !errors.Is(err, sharedconnectors.ErrBad) {
		t.Errorf("an address for weather gave %v", err)
	}
	if err := CheckShared(sharedconnectors.Entry{Name: "tides", Transport: TransportBuiltin, For: sharedconnectors.ForEveryone}); !errors.Is(err, ErrBad) {
		t.Errorf("a built-in connector Keystone does not have gave %v", err)
	}
	// The admin's check keeps its tools; the policies screen lists them.
	if k, err := g.o.ListShared(bg(), WeatherName); err != nil || len(k.Tools) != 5 || k.Problem != "" {
		t.Errorf("the admin's check gave %+v, %v", k, err)
	}
	known := g.p.Known(bg(), g.twos)
	if !slices.ContainsFunc(known, func(i tools.Info) bool { return i.Name == "weather_alerts" && i.ReadOnly && !i.Inside }) {
		t.Errorf("the policies list %+v", known)
	}
	// A person's own connector cannot take its name.
	g.want(g.call(g.two, "POST", "connectors", Body{Name: WeatherName, URL: "https://weather.example/mcp", Check: new(bool)}, nil), 409, "reserved")
}

func TestAPlaceIsGeocodedAndRoundedBeforeItLeaves(t *testing.T) {
	g := newWeatherRig(t, nil)
	res, err := g.run(g.ones, g.chat(g.ones), "weather_forecast", `{"place":"Riverton","days":2}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"comes from outside Keystone", "For Riverton, North Province, Exampleland (12.35, -45.68, rounded to about 1 km): the place given.",
		"Other places of that name: Riverton, South Province, Otherland.", "Forecast for 2 days, in °F, mph and in", weather.OpenMeteoAttribution} {
		if !strings.Contains(res, want) {
			t.Errorf("the forecast\n%s\nlacks %q", res, want)
		}
	}
	if r := g.last("/v1/search"); r.Query.Get("name") != "Riverton" {
		t.Errorf("the place search was sent %v", r.Query)
	}
	if r := g.last("/v1/forecast"); r.Query.Get("latitude") != "12.35" || r.Query.Get("longitude") != "-45.68" || r.Query.Get("forecast_days") != "2" || r.Query.Get("temperature_unit") != "fahrenheit" {
		t.Errorf("the forecast was sent %v", r.Query)
	}
	// Person two keeps three decimals and metric units; imperial is the default.
	for key, v := range map[string]string{keyLocationDecimals: "3", KeyWeatherUnits: weather.Metric} {
		if err := tenantsettings.Set(bg(), g.twos, g.reg, tenantsettings.Person, key, v); err != nil {
			t.Fatal(err)
		}
	}
	res, err = g.run(g.twos, g.chat(g.twos), "weather_current", `{"latitude":12.3456789,"longitude":-45.6789123}`)
	if err != nil {
		t.Fatal(err)
	}
	r := g.last("/v1/forecast")
	if r.Query.Get("latitude") != "12.346" || r.Query.Get("longitude") != "-45.679" || r.Query.Get("temperature_unit") != "" {
		t.Errorf("person two's call was sent %v", r.Query)
	}
	if !strings.Contains(res, "For 12.346, -45.679, rounded to about 110 m: the coordinates given.") || !strings.Contains(res, "°C") {
		t.Errorf("person two's answer reads\n%s", res)
	}
	// No coordinates more exact than the setting were sent anywhere.
	for _, r := range g.sv.Requests() {
		for _, key := range []string{"latitude", "longitude"} {
			if v := r.Query.Get(key); v != "" && len(v[strings.Index(v, ".")+1:]) > 3 {
				t.Errorf("%s was sent %s %s", r.Path, key, v)
			}
		}
	}
	// Each call is counted for the admin, for its person.
	k, _ := g.set.Get(bg(), WeatherName)
	st, err := g.o.Standing(bg(), k)
	if err != nil || st.Day != 2 || len(st.Use) != 2 {
		t.Errorf("the admin's counts are %+v, %v", st, err)
	}
}

func TestWithNoPlaceThePositionThenTheHomePlace(t *testing.T) {
	g := newWeatherRig(t, nil)
	id := g.chat(g.ones)
	g.pos = weather.Position{Known: true, Coordinates: true, Latitude: 41.23456, Longitude: -87.65432, Source: "now"}
	res, err := g.run(g.ones, id, "weather_current", `{}`)
	if err != nil || !strings.Contains(res, "For 41.23, -87.65, rounded to about 1 km: the person's position, read from their device just now.") {
		t.Errorf("with the position the answer is\n%s\n%v", res, err)
	}
	if r := g.last("/v1/forecast"); r.Query.Get("latitude") != "41.23" {
		t.Errorf("the position was sent as %v", r.Query)
	}
	g.pos = weather.Position{Known: true, Place: "Riverton", Source: "home", Why: "the person has not allowed Keystone to read their location for their account"}
	res, err = g.run(g.ones, id, "weather_air_quality", `{}`)
	if err != nil || !strings.Contains(res, "For Riverton, North Province, Exampleland (12.35, -45.68, rounded to about 1 km): the person's home place, as they set it.") ||
		!strings.Contains(res, "US AQI 42 (good)") {
		t.Errorf("with the home place the answer is\n%s\n%v", res, err)
	}
	g.pos = weather.Position{Why: "no page of theirs has this chat open"}
	if _, err := g.run(g.ones, id, "weather_current", `{}`); err == nil || !strings.Contains(err.Error(), "no page of theirs has this chat open") ||
		!strings.Contains(err.Error(), "call get_location") {
		t.Errorf("with no position the call gave %v", err)
	}
}

func TestTwoPeopleAskingAboutOnePlaceMakeOneCall(t *testing.T) {
	g := newWeatherRig(t, nil)
	for _, s := range []*tenant.Store{g.ones, g.twos} {
		if _, err := g.run(s, g.chat(s), "weather_current", `{"place":"Riverton"}`); err != nil {
			t.Fatal(err)
		}
	}
	if g.sv.Count("/v1/search") != 1 || g.sv.Count("/v1/forecast") != 1 {
		t.Errorf("two people made %d place searches and %d forecasts", g.sv.Count("/v1/search"), g.sv.Count("/v1/forecast"))
	}
	// Open-Meteo is counted once a call, for the install.
	st, err := sharedservice.Open(g.install.AdminFolder()).Stand(bg(), sharedservice.Call{Service: weather.ServiceOpenMeteo, Rules: g.o.Shared.Rules, Now: g.now})
	if err != nil || st.Minute != 2 {
		t.Errorf("Open-Meteo stands as %+v, %v", st, err)
	}
}

func TestOpenMeteoAtItsReserveSaysWhenWeatherIsBack(t *testing.T) {
	g := newWeatherRig(t, func(o *Options) {
		o.Weather.OpenMeteo = sharedservice.Limits{PerMinute: 5}
		o.Weather.CacheFor = 0
	})
	id := g.chat(g.ones)
	for i := range 4 {
		if _, err := g.run(g.ones, id, "weather_current", `{"latitude":12.3,"longitude":-45.6}`); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	_, err := g.run(g.twos, g.chat(g.twos), "weather_current", `{"latitude":12.3,"longitude":-45.6}`)
	if err == nil || !strings.Contains(err.Error(), "Weather is not available now: Open-Meteo takes no calls now") ||
		!strings.Contains(err.Error(), "Weather is expected back at 10:01 UTC on 28 November 2026") {
		t.Fatalf("the fifth call gave %v", err)
	}
	g.at(61 * 1e9)
	if _, err := g.run(g.twos, g.chat(g.twos), "weather_current", `{"latitude":12.3,"longitude":-45.6}`); err != nil {
		t.Errorf("after the minute the call gave %v", err)
	}
}

func TestWeatherInAHeldChatTakesNoPlaceFromTheChat(t *testing.T) {
	g := newWeatherRig(t, nil)
	id := g.chat(g.ones)
	if _, err := g.ones.DB().Exec("INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('turn-held', ?, 'done', 'req', 'person', '{}', '2026-11-28T10:00:00.000Z')", id); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ones.DB().Exec("INSERT INTO turn_recall(turn_id, chat_id, sensitive) VALUES('turn-held', ?, 1)", id); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{`{"place":"Riverton"}`, `{"latitude":12.3,"longitude":-45.6}`} {
		if _, err := g.run(g.ones, id, "weather_forecast", args); !errors.Is(err, errHeldPlace) && (err == nil || !strings.Contains(err.Error(), "sensitive space")) {
			t.Errorf("%s in a held chat gave %v", args, err)
		}
	}
	if n := len(g.sv.Requests()); n != 0 {
		t.Fatalf("a held chat's place or coordinates were sent: %d requests", n)
	}
	g.pos = weather.Position{Known: true, Coordinates: true, Latitude: 41.23456, Longitude: -87.65432, Source: "last known"}
	if res, err := g.run(g.ones, id, "weather_current", `{}`); err != nil || !strings.Contains(res, "the person's last known position") {
		t.Errorf("the position in a held chat gave\n%s\n%v", res, err)
	}
	g.pos = weather.Position{Known: true, Place: "Riverton", Source: "home"}
	if res, err := g.run(g.ones, id, "weather_current", `{}`); err != nil || !strings.Contains(res, "the person's home place") {
		t.Errorf("the home place in a held chat gave\n%s\n%v", res, err)
	}
	g.pos = weather.Position{Why: "the person has not allowed Keystone to read their location for their account"}
	if _, err := g.run(g.ones, id, "weather_current", `{}`); err == nil || !strings.Contains(err.Error(), "Weather home place") {
		t.Errorf("with nothing known a held chat gave %v", err)
	}
	// Another chat of theirs, not held, takes a place.
	if _, err := g.run(g.ones, g.chat(g.ones), "weather_current", `{"place":"Riverton"}`); err != nil {
		t.Errorf("a chat that is not held gave %v", err)
	}
}

func TestAlertsInTheUnitedStatesAndElsewhere(t *testing.T) {
	g := newWeatherRig(t, nil)
	id := g.chat(g.ones)
	res, err := g.run(g.ones, id, "weather_alerts", `{"latitude":41.23456,"longitude":-87.65432}`)
	if err != nil || !strings.Contains(res, "Wind Advisory") || !strings.Contains(res, weather.NWSAttribution) {
		t.Errorf("US alerts gave\n%s\n%v", res, err)
	}
	if r := g.last("/alerts/active"); r.Query.Get("point") != "41.23,-87.65" || r.UserAgent != g.o.Weather.UserAgent {
		t.Errorf("the Weather Service was sent %+v", r)
	}
	// Outside the United States nothing is sent.
	res, err = g.run(g.ones, id, "weather_alerts", `{"place":"Riverton"}`)
	if err != nil || !strings.Contains(res, weather.NotCovered) || strings.Contains(res, weather.NWSAttribution) || g.sv.Count("/alerts/active") != 1 {
		t.Errorf("alerts outside the US gave\n%s\n%v", res, err)
	}
	// A place geocoded in the United States is asked for: it rounds to the
	// point asked for above, so the install's cache answers.
	res, err = g.run(g.ones, id, "weather_alerts", `{"place":"Lakeview"}`)
	if err != nil || !strings.Contains(res, "For Lakeview, Example State, United States (41.23, -87.65") || !strings.Contains(res, "Wind Advisory") || g.sv.Count("/alerts/active") != 1 {
		t.Errorf("alerts for a US place gave\n%s\n%v with %d calls", res, err, g.sv.Count("/alerts/active"))
	}
	if _, err := g.run(g.ones, id, "weather_alerts", `{"latitude":41.3,"longitude":-87.7}`); err != nil || g.sv.Count("/alerts/active") != 2 {
		t.Errorf("alerts for another US point gave %v with %d calls", err, g.sv.Count("/alerts/active"))
	}
}
