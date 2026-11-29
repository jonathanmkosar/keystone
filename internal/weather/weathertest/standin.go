// Package weathertest is a stand-in for the weather sources (P7-11),
// served on this machine for tests and verify only.
package weathertest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"

	"github.com/jonathanmkosar/keystone/internal/weather"
)

// Standin is a stand-in for Open-Meteo and the National Weather Service,
// served on this machine for tests and verify. It answers with invented
// weather, for invented places, and keeps every request it was sent. It is
// never reached by the server Keystone ships.
type Standin struct {
	*httptest.Server
	mu   sync.Mutex
	got  []Request
	code map[string]int // path â†’ a status to answer with instead
	wait string         // the Retry-After of a 429
}

// Request is one request the stand-in was sent.
type Request struct {
	Path      string
	Query     url.Values
	UserAgent string
}

// NewStandin serves a stand-in. Close it when done.
func NewStandin() *Standin {
	s := &Standin{code: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Endpoints are the stand-in's addresses, as the options name them.
func (s *Standin) Endpoints() weather.Endpoints {
	return weather.Endpoints{Forecast: s.URL + "/v1/forecast", History: s.URL + "/v1/archive", Air: s.URL + "/v1/air-quality",
		Geocoding: s.URL + "/v1/search", Alerts: s.URL}
}

// Fail makes the stand-in answer every request for path with code, and a
// 429 with Retry-After wait. Code 0 answers again.
func (s *Standin) Fail(path string, code int, wait string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code[path] = code
	s.wait = wait
}

// Requests are the requests the stand-in was sent, in order.
func (s *Standin) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.got...)
}

// Count is how many requests were sent for path.
func (s *Standin) Count(path string) int {
	n := 0
	for _, r := range s.Requests() {
		if r.Path == path {
			n++
		}
	}
	return n
}

// The stand-in's invented places. Riverton is in an invented country, and
// Lakeview's coordinates are in the United States.
const (
	StandinNoPlace = "Nowhere At All"
)

func (s *Standin) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	s.mu.Lock()
	s.got = append(s.got, Request{Path: r.URL.Path, Query: q, UserAgent: r.Header.Get("User-Agent")})
	code, wait := s.code[r.URL.Path], s.wait
	s.mu.Unlock()
	if code != 0 {
		if wait != "" {
			w.Header().Set("Retry-After", wait)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`{"error":true,"reason":"The stand-in refuses this request."}`))
		return
	}
	var out any
	switch r.URL.Path {
	case "/v1/search":
		switch name := q.Get("name"); {
		case strings.EqualFold(name, StandinNoPlace):
			out = map[string]any{"generationtime_ms": 0.1}
		case strings.HasPrefix(strings.ToLower(name), "lakeview"):
			out = map[string]any{"results": []map[string]any{
				{"name": "Lakeview", "latitude": 41.23456, "longitude": -87.65432, "country": "United States", "country_code": "US", "admin1": "Example State"},
			}}
		default:
			out = map[string]any{"results": []map[string]any{
				{"name": "Riverton", "latitude": 12.34567, "longitude": -45.67891, "country": "Exampleland", "country_code": "XL", "admin1": "North Province"},
				{"name": "Riverton", "latitude": -3.21, "longitude": 101.5, "country": "Otherland", "country_code": "OL", "admin1": "South Province"},
			}}
		}
	case "/v1/forecast":
		switch {
		case q.Get("current") != "":
			out = map[string]any{"timezone": "Etc/Example", "current": map[string]any{"time": "2026-11-29T14:00", "temperature_2m": 9.14, "apparent_temperature": 7.0,
				"relative_humidity_2m": 81, "precipitation": 0.2, "weather_code": 61, "wind_speed_10m": 12.4, "wind_direction_10m": 225}}
		default:
			daily := map[string]any{"time": []string{"2026-11-29", "2026-11-30"}, "weather_code": []any{2, 63}, "temperature_2m_max": []any{11.3, 9.0},
				"temperature_2m_min": []any{4.1, nil}, "precipitation_probability_max": []any{20, 80}, "precipitation_sum": []any{0.4, 6.2}, "wind_speed_10m_max": []any{18.2, 30.0}}
			res := map[string]any{"timezone": "Etc/Example", "daily": daily}
			if q.Get("hourly") != "" {
				res["hourly"] = map[string]any{"time": []string{"2026-11-29T14:00", "2026-11-29T15:00"}, "temperature_2m": []any{9.1, 8.7},
					"weather_code": []any{61, 3}, "precipitation_probability": []any{40, 10}, "precipitation": []any{0.2, 0}, "wind_speed_10m": []any{12, 11}}
			}
			out = res
		}
	case "/v1/archive":
		out = map[string]any{"timezone": "Etc/Example", "daily": map[string]any{"time": []string{q.Get("start_date"), q.Get("end_date")}, "weather_code": []any{3, 0},
			"temperature_2m_max": []any{7.5, 8.0}, "temperature_2m_min": []any{1.0, 2.5}, "precipitation_sum": []any{1.2, 0}, "wind_speed_10m_max": []any{22, 9}}}
	case "/v1/air-quality":
		out = map[string]any{"timezone": "Etc/Example", "current": map[string]any{"time": "2026-11-29T14:00", "us_aqi": 42, "european_aqi": 18,
			"pm2_5": 8.1, "pm10": 12, "ozone": 50, "nitrogen_dioxide": 9, "sulphur_dioxide": 1, "carbon_monoxide": 180}}
	case "/alerts/active":
		w.Header().Set("Content-Type", "application/geo+json")
		out = map[string]any{"features": []map[string]any{{"properties": map[string]any{
			"event": "Wind Advisory", "severity": "Moderate", "urgency": "Expected", "headline": "Wind Advisory until evening",
			"areaDesc": "Example County", "onset": "2026-11-29T12:00:00-06:00", "ends": "2026-11-29T18:00:00-06:00",
			"description": "Gusts up to 45 mph are expected over the invented county.", "instruction": "Secure loose objects.", "senderName": "Invented Forecast Office",
		}}}}
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
