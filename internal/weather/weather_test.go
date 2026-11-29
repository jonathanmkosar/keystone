package weather_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/sharedservice"
	"github.com/jonathanmkosar/keystone/internal/weather"
	"github.com/jonathanmkosar/keystone/internal/weather/weathertest"
	"github.com/jonathanmkosar/keystone/settings"
)

// The weather sources (P7-11), on a stand-in on this machine only: invented
// places and invented weather.

func options(t *testing.T, sv *weathertest.Standin) weather.Options {
	t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	o, err := weather.ReadOptions(func(key string) (string, bool) {
		s, ok := settings.Lookup(reg, key)
		return s.Default, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	o.Endpoints = sv.Endpoints()
	return o
}

var rules = sharedservice.Rules{ReservePercent: 20, CoolingFor: time.Minute, CoolingMax: 10 * time.Minute, FailAfter: 3,
	FailCooldown: 15 * time.Minute, TestFirst: 30 * time.Minute, TestMax: 2 * time.Hour}

type rig struct {
	sv     *weathertest.Standin
	svc    weather.Service
	ledger *sharedservice.Ledger
	now    time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	sv := weathertest.NewStandin()
	t.Cleanup(sv.Close)
	o := options(t, sv)
	return &rig{sv: sv, svc: weather.Service{Options: o, HTTP: &http.Client{Transport: &http.Transport{Proxy: nil}}, Cache: weather.NewCache(o.CacheMax)},
		ledger: sharedservice.Open(t.TempDir()), now: time.Date(2026, 11, 29, 14, 0, 0, 0, time.UTC)}
}

func (g *rig) call(q weather.Query) weather.Call {
	return weather.Call{Query: q, Person: "0123456789abcdef", Ledger: g.ledger, Rules: rules, Now: g.now}
}

var riverton = weather.Round(12.34567, -45.67891, 2)

func TestEachKindAnswersWithItsAttribution(t *testing.T) {
	g := newRig(t)
	w := weather.Where{At: riverton, Label: "Riverton, North Province, Exampleland", From: "the place given"}
	for _, c := range []struct {
		q    weather.Query
		want []string
	}{
		{weather.Query{Kind: weather.Forecast, At: riverton, Units: weather.Metric, Days: 2, Hourly: true, Hours: 48},
			[]string{"Forecast for 2 days, in °C, km/h and mm", "Sunday 29 November 2026: partly cloudy; 4.1 to 11.3 °C; rain chance 20%, 0.4 mm of rain; wind up to 18 km/h",
				"Monday 30 November 2026: rain; high 9 °C", "Hour by hour, the next 2 hours", "2026-11-29 14:00: 9.1 °C, light rain, rain chance 40%"}},
		{weather.Query{Kind: weather.Current, At: riverton, Units: weather.Metric},
			[]string{"Now (as of 2026-11-29 14:00): light rain, 9.1 °C, feels like 7 °C, humidity 81%", "wind 12 km/h from the south-west (225°)"}},
		{weather.Query{Kind: weather.History, At: riverton, Units: weather.Metric, Start: "2026-11-01", End: "2026-11-02"},
			[]string{"Past days, from 2026-11-01 to 2026-11-02", "Sunday 1 November 2026: overcast; 1 to 7.5 °C; 1.2 mm of rain; wind up to 22 km/h"}},
		{weather.Query{Kind: weather.AirQuality, At: riverton, Units: weather.Metric},
			[]string{"US AQI 42 (good), European AQI 18 (good)", "PM2.5 8.1 µg/m³"}},
	} {
		a, err := g.svc.Ask(context.Background(), g.call(c.q))
		if err != nil {
			t.Fatalf("%s: %v", c.q.Kind, err)
		}
		text := a.Text(c.q, w, 600)
		for _, want := range append(c.want, "For Riverton, North Province, Exampleland (12.35, -45.68, rounded to about 1 km): the place given.", weather.OpenMeteoAttribution) {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the answer\n%s\nlacks %q", c.q.Kind, text, want)
			}
		}
	}
	// Every request carried the coordinates with two decimals exactly.
	for _, r := range g.sv.Requests() {
		if r.Query.Get("latitude") != "12.35" || r.Query.Get("longitude") != "-45.68" {
			t.Errorf("%s was sent %s, %s", r.Path, r.Query.Get("latitude"), r.Query.Get("longitude"))
		}
		if r.Query.Get("timezone") != "auto" {
			t.Errorf("%s was not asked for the place's time zone", r.Path)
		}
	}
}

func TestImperialUnitsAreAskedFor(t *testing.T) {
	g := newRig(t)
	q := weather.Query{Kind: weather.Current, At: riverton, Units: weather.Imperial}
	a, err := g.svc.Ask(context.Background(), g.call(q))
	if err != nil {
		t.Fatal(err)
	}
	r := g.sv.Requests()[0]
	if r.Query.Get("temperature_unit") != "fahrenheit" || r.Query.Get("wind_speed_unit") != "mph" || r.Query.Get("precipitation_unit") != "inch" {
		t.Errorf("imperial units were asked as %v", r.Query)
	}
	if text := a.Text(q, weather.Where{At: riverton}, 600); !strings.Contains(text, "9.1 °F") || !strings.Contains(text, "12 mph") {
		t.Errorf("the imperial answer reads\n%s", text)
	}
}

func TestAPlaceIsFoundByName(t *testing.T) {
	g := newRig(t)
	a, err := g.svc.Ask(context.Background(), g.call(weather.Query{Kind: weather.Geocode, Place: "Riverton"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Places) != 2 || a.Places[0].Label() != "Riverton, North Province, Exampleland" || a.Places[0].CountryCode != "XL" || a.Source != "Open-Meteo" {
		t.Errorf("geocoding gave %+v", a)
	}
	if r := g.sv.Requests()[0]; r.Path != "/v1/search" || r.Query.Get("name") != "Riverton" {
		t.Errorf("geocoding asked %+v", r)
	}
	none, err := g.svc.Ask(context.Background(), g.call(weather.Query{Kind: weather.Geocode, Place: weathertest.StandinNoPlace}))
	if err != nil || len(none.Places) != 0 {
		t.Errorf("a name with no place gave %+v, %v", none, err)
	}
}

func TestAlertsComeFromTheWeatherServiceWithItsUserAgent(t *testing.T) {
	g := newRig(t)
	lakeview := weather.Round(41.23456, -87.65432, 3)
	q := weather.Query{Kind: weather.Alerts, At: lakeview, Units: weather.Metric}
	a, err := g.svc.Ask(context.Background(), g.call(q))
	if err != nil {
		t.Fatal(err)
	}
	text := a.Text(q, weather.Where{At: lakeview}, 600)
	for _, want := range []string{"1 active watches and warnings", "Wind Advisory (moderate, expected): Wind Advisory until evening", "Area: Example County",
		"Gusts up to 45 mph", "What to do: Secure loose objects.", weather.NWSAttribution} {
		if !strings.Contains(text, want) {
			t.Errorf("the alerts read\n%s\nand lack %q", text, want)
		}
	}
	r := g.sv.Requests()[0]
	if r.Path != "/alerts/active" || r.Query.Get("point") != "41.235,-87.654" || r.UserAgent != g.svc.Options.UserAgent {
		t.Errorf("the Weather Service was asked %+v", r)
	}
	// A point it refuses is a plain answer, not a failure.
	g.sv.Fail("/alerts/active", http.StatusNotFound, "")
	q.At = weather.Round(41.3, -87.7, 1)
	a, err = g.svc.Ask(context.Background(), g.call(q))
	if err != nil || a.NoAlerts != weather.NotCovered {
		t.Errorf("a refused point gave %+v, %v", a, err)
	}
}

func TestTheUnitedStatesIsCovered(t *testing.T) {
	for _, c := range []struct {
		lat, lon float64
		country  string
		want     bool
	}{
		{41.2, -87.6, "", true}, {61.2, -149.9, "", true}, {21.3, -157.8, "", true}, {18.4, -66.1, "", true}, {13.4, 144.8, "", true},
		{12.35, -45.68, "", false}, {51.5, -0.1, "", false}, {-33.9, 151.2, "", false},
		{41.2, -87.6, "XL", false}, {12.35, -45.68, "US", true}, {18.4, -66.1, "PR", true},
	} {
		if got := weather.Covered(weather.Round(c.lat, c.lon, 2), c.country); got != c.want {
			t.Errorf("Covered(%v, %v, %q) = %v", c.lat, c.lon, c.country, got)
		}
	}
}

func TestTwoAsksForOnePlaceMakeOneCall(t *testing.T) {
	g := newRig(t)
	q := weather.Query{Kind: weather.Current, At: riverton, Units: weather.Metric}
	for _, person := range []string{"0123456789abcdef", "fedcba9876543210"} {
		c := g.call(q)
		c.Person = person
		if _, err := g.svc.Ask(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}
	if n := g.sv.Count("/v1/forecast"); n != 1 {
		t.Errorf("two people asking for one place made %d calls", n)
	}
	// Other units are another answer.
	q.Units = weather.Imperial
	if _, err := g.svc.Ask(context.Background(), g.call(q)); err != nil {
		t.Fatal(err)
	}
	// Past weather.cache_for, it is asked again.
	q.Units = weather.Metric
	g.now = g.now.Add(g.svc.Options.CacheFor + time.Second)
	if _, err := g.svc.Ask(context.Background(), g.call(q)); err != nil {
		t.Fatal(err)
	}
	if n := g.sv.Count("/v1/forecast"); n != 3 {
		t.Errorf("after other units and the cache's time there were %d calls, want 3", n)
	}
}

// keyed is a source with a key, as P7-12 adds them, that counts its calls.
func keyed(calls *int) weather.Source {
	return weather.Source{ID: "keyed", Label: "An invented keyed source", Attribution: "Weather by an invented keyed source", Service: "weather.keyed",
		Kinds: []weather.Kind{weather.Current},
		Fetch: func(ctx context.Context, _ *http.Client, q weather.Query) (weather.Answer, error) {
			*calls++
			t := 5.0
			return weather.Answer{Now: &weather.Now{Temp: &t}}, nil
		}}
}

func TestTheReserveStopsOpenMeteoAndTheNextSourceAnswers(t *testing.T) {
	g := newRig(t)
	g.svc.Options.OpenMeteo = sharedservice.Limits{PerMinute: 5}
	g.svc.Options.CacheFor = 0 // each call reaches a source
	q := weather.Query{Kind: weather.Current, At: riverton, Units: weather.Metric}
	for i := range 4 {
		if _, err := g.svc.Ask(context.Background(), g.call(q)); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	// The fifth is past five less 20%: Open-Meteo is out until the minute ends.
	_, err := g.svc.Ask(context.Background(), g.call(q))
	var u *weather.Unavailable
	if !errors.As(err, &u) || !strings.Contains(err.Error(), "Open-Meteo takes no calls now") || !strings.Contains(err.Error(), "held in reserve") ||
		!strings.Contains(err.Error(), "Weather is expected back at 14:01 UTC on 29 November 2026") {
		t.Fatalf("the fifth call gave %v", err)
	}
	// With a keyed source after it, that one answers.
	calls := 0
	c := g.call(q)
	c.Keyed = []weather.Source{keyed(&calls)}
	a, err := g.svc.Ask(context.Background(), c)
	if err != nil || calls != 1 || a.Source != "An invented keyed source" || !strings.Contains(a.Text(q, weather.Where{At: riverton}, 600), "Weather by an invented keyed source") {
		t.Fatalf("the next source gave %+v, %v (%d calls)", a, err, calls)
	}
	if n := g.sv.Count("/v1/forecast"); n != 4 {
		t.Errorf("Open-Meteo took %d calls, want 4", n)
	}
	// Put first, the keyed source answers before Open-Meteo is asked.
	g.now = g.now.Add(time.Minute)
	c = g.call(q)
	c.Keyed, c.KeyedFirst = []weather.Source{keyed(&calls)}, true
	if _, err := g.svc.Ask(context.Background(), c); err != nil || calls != 2 || g.sv.Count("/v1/forecast") != 4 {
		t.Errorf("first, the keyed source gave %v with %d calls, and Open-Meteo took %d", err, calls, g.sv.Count("/v1/forecast"))
	}
	// Each person's calls are counted for the install.
	st, err := g.ledger.Stand(context.Background(), sharedservice.Call{Service: weather.ServiceOpenMeteo, Limits: g.svc.Options.OpenMeteo, Rules: rules, Now: g.now.Add(-time.Minute)})
	if err != nil || st.Minute != 4 || len(st.Use) != 1 || st.Use[0].Calls != 4 {
		t.Errorf("Open-Meteo stands as %+v, %v", st, err)
	}
}

func TestARateLimitCoolsASourceAndARefusalStops(t *testing.T) {
	g := newRig(t)
	q := weather.Query{Kind: weather.Current, At: riverton, Units: weather.Metric}
	g.sv.Fail("/v1/forecast", http.StatusTooManyRequests, "120")
	_, err := g.svc.Ask(context.Background(), g.call(q))
	if err == nil || !strings.Contains(err.Error(), "Open-Meteo could not answer (it is limiting calls)") {
		t.Fatalf("a rate limit gave %v", err)
	}
	g.sv.Fail("/v1/forecast", 0, "")
	_, err = g.svc.Ask(context.Background(), g.call(q))
	if err == nil || !strings.Contains(err.Error(), "cooling") || !strings.Contains(err.Error(), "expected back at 14:02 UTC") {
		t.Fatalf("while cooling, a call gave %v", err)
	}
	if n := g.sv.Count("/v1/forecast"); n != 1 {
		t.Errorf("a cooling source was called: %d calls", n)
	}
	// A refusal of what was asked stops the call with its reason, and the
	// keyed source is not tried.
	g.now = g.now.Add(3 * time.Minute)
	g.sv.Fail("/v1/forecast", http.StatusBadRequest, "")
	calls := 0
	c := g.call(q)
	c.Keyed = []weather.Source{keyed(&calls)}
	_, err = g.svc.Ask(context.Background(), c)
	if err == nil || !strings.Contains(err.Error(), "Open-Meteo refused it: The stand-in refuses this request.") || calls != 0 {
		t.Errorf("a refusal gave %v, and the next source took %d calls", err, calls)
	}
	// A refusal is an answer: the source stays ready.
	st, _ := g.ledger.Stand(context.Background(), sharedservice.Call{Service: weather.ServiceOpenMeteo, Rules: rules, Now: g.now})
	if st.State.Name() != sharedservice.StateReady {
		t.Errorf("after a refusal Open-Meteo is %s", st.State.Name())
	}
}

func TestArgumentsAreChecked(t *testing.T) {
	g := newRig(t)
	o := g.svc.Options
	today := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	forecast, _ := weather.Find(o, "forecast")
	history, _ := weather.Find(o, "history")
	a, err := weather.ParseArgs(forecast, nil, o, today)
	if err != nil || a.Days != o.DefaultDays || a.Given() {
		t.Errorf("no arguments gave %+v, %v", a, err)
	}
	a, err = weather.ParseArgs(forecast, json.RawMessage(`{"place":"  Riverton,   Exampleland ","days":3,"hourly":true}`), o, today)
	if err != nil || a.Place != "Riverton, Exampleland" || a.Days != 3 || !a.Hourly || !a.Given() {
		t.Errorf("a place gave %+v, %v", a, err)
	}
	for raw, want := range map[string]string{
		`{"latitude":12.3}`:                               "together",
		`{"latitude":91,"longitude":0}`:                   "from -90 to 90",
		`{"place":"Riverton","latitude":1,"longitude":2}`: "not both",
		`{"days":17}`:                                     "days is from 1 to 16",
		`{"place":"` + strings.Repeat("x", 121) + `"}`:    "one line of at most 120",
		`[1]`: "a JSON object",
	} {
		if _, err := weather.ParseArgs(forecast, json.RawMessage(raw), o, today); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gave %v, want %q", raw, err, want)
		}
	}
	for raw, want := range map[string]string{
		`{}`: "start_date and end_date are needed",
		`{"start_date":"2026-11-10","end_date":"2026-11-01"}`:  "before start_date",
		`{"start_date":"2026-11-10","end_date":"2026-11-30"}`:  "after today (2026-11-29)",
		`{"start_date":"2026-01-01","end_date":"2026-11-01"}`:  "at most 31 days",
		`{"start_date":"10 November","end_date":"2026-11-11"}`: "written as 2006-01-02",
	} {
		if _, err := weather.ParseArgs(history, json.RawMessage(raw), o, today); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s gave %v, want %q", raw, err, want)
		}
	}
	if a, err := weather.ParseArgs(history, json.RawMessage(`{"start_date":"2026-11-01","end_date":"2026-11-29"}`), o, today); err != nil || a.Start != "2026-11-01" {
		t.Errorf("a span to today gave %+v, %v", a, err)
	}
}

func TestTheShippedUserAgentNamesTheSoftwareOnly(t *testing.T) {
	g := newRig(t)
	ua := g.svc.Options.UserAgent
	if !strings.HasPrefix(ua, "Keystone") || strings.ContainsAny(ua, "@") || strings.Contains(strings.ToLower(ua), "http") {
		t.Errorf("the shipped weather.user_agent is %q", ua)
	}
}

func TestRoundingKeepsItsDecimals(t *testing.T) {
	for _, c := range []struct {
		lat, lon float64
		d        int
		la, lo   string
	}{
		{12.34567, -45.67891, 2, "12.35", "-45.68"}, {12.34567, -45.67891, 1, "12.3", "-45.7"}, {12.34567, -45.67891, 4, "12.3457", "-45.6789"},
		{12.34567, -45.67891, 9, "12.3457", "-45.6789"}, {-0.001, 0.004, 2, "0.00", "0.00"}, {38.6, 1, 2, "38.60", "1.00"},
	} {
		p := weather.Round(c.lat, c.lon, c.d)
		if p.Lat() != c.la || p.Lon() != c.lo {
			t.Errorf("Round(%v, %v, %d) is %s, %s", c.lat, c.lon, c.d, p.Lat(), p.Lon())
		}
	}
}
