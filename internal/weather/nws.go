package weather

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// The National Weather Service, the source of alerts: active watches and
// warnings in the United States, with no key. It asks every caller to say
// who it is in the User-Agent header (weather.user_agent).

// NWSAttribution is the line every alerts answer from the Weather Service
// ends with.
const NWSAttribution = "Alerts from the U.S. National Weather Service (weather.gov)"

// NotCovered is what an alerts answer says for a place the Weather Service
// does not cover.
const NotCovered = "There is no source of weather alerts for this place: the National Weather Service, the only one Keystone has, covers the United States alone."

func (s Service) weatherService() Source {
	o := s.Options
	return Source{
		ID: "nws", Label: "the National Weather Service", Attribution: NWSAttribution, Service: ServiceNWS,
		Kinds: []Kind{Alerts},
		Fetch: func(ctx context.Context, hc *http.Client, q Query) (Answer, error) { return nwsFetch(ctx, hc, o, q) },
	}
}

func nwsFetch(ctx context.Context, hc *http.Client, o Options, q Query) (Answer, error) {
	v := url.Values{}
	v.Set("point", q.At.Lat()+","+q.At.Lon())
	h := http.Header{}
	h.Set("User-Agent", o.UserAgent)
	h.Set("Accept", "application/geo+json")
	body, err := get(ctx, hc, strings.TrimRight(o.Endpoints.Alerts, "/")+"/alerts/active?"+v.Encode(), h, o.MaxBytes)
	var f *Failed
	if errors.As(err, &f) && f.Answered && (f.Status == http.StatusBadRequest || f.Status == http.StatusNotFound) {
		// A point it does not cover is refused: a plain answer, not a failure.
		return Answer{NoAlerts: NotCovered}, nil
	}
	if err != nil {
		return Answer{}, err
	}
	var r struct {
		Features []struct {
			Properties struct {
				Event       string `json:"event"`
				Severity    string `json:"severity"`
				Urgency     string `json:"urgency"`
				Headline    string `json:"headline"`
				Area        string `json:"areaDesc"`
				Onset       string `json:"onset"`
				Effective   string `json:"effective"`
				Ends        string `json:"ends"`
				Expires     string `json:"expires"`
				Description string `json:"description"`
				Instruction string `json:"instruction"`
				Sender      string `json:"senderName"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return Answer{}, unreadable()
	}
	a := Answer{Alerts: []Alert{}}
	for _, ft := range r.Features {
		p := ft.Properties
		from := p.Onset
		if from == "" {
			from = p.Effective
		}
		until := p.Ends
		if until == "" {
			until = p.Expires
		}
		a.Alerts = append(a.Alerts, Alert{Event: oneLine(p.Event), Severity: oneLine(p.Severity), Urgency: oneLine(p.Urgency), Headline: oneLine(p.Headline),
			Area: oneLine(p.Area), From: from, Until: until, Description: strings.TrimSpace(p.Description), Instruction: strings.TrimSpace(p.Instruction), Sender: oneLine(p.Sender)})
	}
	return a, nil
}

// usCountries are the country codes geocoding gives for the places the
// Weather Service covers: the states and the territories.
var usCountries = []string{"US", "PR", "GU", "VI", "AS", "MP", "UM"}

// box is a stretch of latitude and longitude.
type box struct{ south, north, west, east float64 }

// usBoxes hold, roughly, every place the Weather Service covers: the lower
// 48 states, Alaska (on both sides of the 180th meridian), Hawaii, Puerto
// Rico and the Virgin Islands, Guam and the Northern Marianas, and American
// Samoa. They take in a little of the neighbours, which the Weather Service
// then answers for with nothing; they keep a place far from the United
// States from being sent there at all.
var usBoxes = []box{
	{24.3, 49.5, -125.0, -66.8},
	{51.0, 71.6, -180.0, -129.9},
	{51.0, 53.1, 172.0, 180.0},
	{18.8, 22.4, -160.4, -154.6},
	{17.5, 18.7, -67.4, -64.4},
	{13.1, 20.7, 144.5, 146.2},
	{-14.7, -10.9, -171.2, -168.0},
}

// Covered says the Weather Service may have alerts for a place: by the
// country geocoding gave, or else by its coordinates.
func Covered(p Point, country string) bool {
	if country != "" {
		for _, c := range usCountries {
			if strings.EqualFold(country, c) {
				return true
			}
		}
		return false
	}
	for _, b := range usBoxes {
		if p.Latitude >= b.south && p.Latitude <= b.north && p.Longitude >= b.west && p.Longitude <= b.east {
			return true
		}
	}
	return false
}
