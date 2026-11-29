package weather

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// The weather connector's tools, as the connector lists them. A chat
// offers each as weather_<tool>. They only read, and their words are
// Keystone's own; their results are outside content.

// Def is one tool.
type Def struct {
	Tool, Title, Description string
	Schema                   json.RawMessage
	Kind                     Kind
}

const placeProps = `"place":{"type":"string","description":"A place's name, such as a town with its region or country. Leave it out, and the coordinates, to use the person's own position or their home place."},` +
	`"latitude":{"type":"number","description":"The latitude in decimal degrees, with longitude, in place of a name."},` +
	`"longitude":{"type":"number","description":"The longitude in decimal degrees, with latitude."}`

const whereWords = " Give a place's name or its coordinates; with neither, it uses the person's position if they let Keystone read it for their account, then their home place. " +
	"To use where the person is now otherwise, call get_location first and pass its coordinates. " +
	"In a chat that was given content from a sensitive space it answers only for the person's position or home place, with no place or coordinates given."

// Defs are the tools, with the install's bounds in their words.
func Defs(o Options) []Def {
	return []Def{
		{Tool: string(Forecast), Title: "Weather forecast", Kind: Forecast,
			Description: fmt.Sprintf("The weather forecast for a place: each day's conditions, low and high temperature, chance and amount of rain, and strongest wind, for up to %d days, and hour by hour when asked, in the person's units.", o.MaxDays) + whereWords,
			Schema:      schema(placeProps+fmt.Sprintf(`,"days":{"type":"integer","minimum":1,"maximum":%d,"description":"How many days, from today: %d when left out."},"hourly":{"type":"boolean","description":"Also give the forecast hour by hour, for up to %d hours."}`, o.MaxDays, o.DefaultDays, o.HourlyMax), "")},
		{Tool: string(Current), Title: "Weather now", Kind: Current,
			Description: "The weather at a place now: conditions, temperature and how it feels, humidity, rain and wind, in the person's units." + whereWords,
			Schema:      schema(placeProps, "")},
		{Tool: string(History), Title: "Past weather", Kind: History,
			Description: fmt.Sprintf("The weather on past days at a place: each day's conditions, low and high temperature, rain and strongest wind, for up to %d days at once, in the person's units. The last few days may not be there yet.", o.HistoryMaxDays) + whereWords,
			Schema:      schema(placeProps+`,"start_date":{"type":"string","description":"The first day, as 2006-01-02."},"end_date":{"type":"string","description":"The last day, as 2006-01-02, no later than today."}`, `"start_date","end_date"`)},
		{Tool: string(AirQuality), Title: "Air quality", Kind: AirQuality,
			Description: "The air quality at a place now: the US and European air quality indexes, and the fine particles, ozone and other parts they are made of." + whereWords,
			Schema:      schema(placeProps, "")},
		{Tool: string(Alerts), Title: "Weather alerts", Kind: Alerts,
			Description: "Active weather watches and warnings for a place, in the words of the National Weather Service, which covers the United States alone; for a place elsewhere it says there is no source." + whereWords,
			Schema:      schema(placeProps, "")},
	}
}

func schema(props, required string) json.RawMessage {
	s := `{"type":"object","properties":{` + props + `},"additionalProperties":false`
	if required != "" {
		s += `,"required":[` + required + `]`
	}
	return json.RawMessage(s + "}")
}

// Find is the tool of a name.
func Find(o Options, tool string) (Def, bool) {
	for _, d := range Defs(o) {
		if d.Tool == tool {
			return d, true
		}
	}
	return Def{}, false
}

// Args are what a call of a tool was given, checked.
type Args struct {
	Place               string
	Latitude, Longitude *float64
	Days                int
	Hourly              bool
	Start, End          string
}

// Given says the call names a place or coordinates.
func (a Args) Given() bool { return a.Place != "" || a.Latitude != nil }

// placeMost is the longest place name a call may give.
const placeMost = 120

// ParseArgs reads and checks a call's arguments. today is the date past
// days may not go beyond.
func ParseArgs(d Def, raw json.RawMessage, o Options, today time.Time) (Args, error) {
	var in struct {
		Place     *string  `json:"place"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
		Days      *int     `json:"days"`
		Hourly    *bool    `json:"hourly"`
		Start     *string  `json:"start_date"`
		End       *string  `json:"end_date"`
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage("{}")
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return Args{}, errors.New("the arguments must be a JSON object, as the tool's definition says")
	}
	var a Args
	if in.Place != nil {
		a.Place = strings.Join(strings.Fields(*in.Place), " ")
		if utf8.RuneCountInString(a.Place) > placeMost || oneLine(a.Place) != a.Place {
			return Args{}, fmt.Errorf("place must be one line of at most %d characters: a place's name", placeMost)
		}
	}
	switch {
	case (in.Latitude == nil) != (in.Longitude == nil):
		return Args{}, errors.New("give latitude and longitude together, or neither")
	case in.Latitude != nil && (math.IsNaN(*in.Latitude) || math.Abs(*in.Latitude) > 90 || math.IsNaN(*in.Longitude) || math.Abs(*in.Longitude) > 180):
		return Args{}, errors.New("latitude is from -90 to 90 and longitude from -180 to 180")
	case in.Latitude != nil && a.Place != "":
		return Args{}, errors.New("give a place's name or its coordinates, not both")
	}
	a.Latitude, a.Longitude = in.Latitude, in.Longitude
	switch d.Kind {
	case Forecast:
		a.Days = o.DefaultDays
		if in.Days != nil {
			if *in.Days < 1 || *in.Days > o.MaxDays {
				return Args{}, fmt.Errorf("days is from 1 to %d", o.MaxDays)
			}
			a.Days = *in.Days
		}
		a.Hourly = in.Hourly != nil && *in.Hourly
	case History:
		if in.Start == nil || in.End == nil {
			return Args{}, errors.New("start_date and end_date are needed, each as 2006-01-02")
		}
		start, err1 := time.Parse("2006-01-02", strings.TrimSpace(*in.Start))
		end, err2 := time.Parse("2006-01-02", strings.TrimSpace(*in.End))
		last := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
		switch {
		case err1 != nil || err2 != nil:
			return Args{}, errors.New("start_date and end_date are each a date written as 2006-01-02")
		case end.Before(start):
			return Args{}, errors.New("end_date is before start_date")
		case end.After(last):
			return Args{}, fmt.Errorf("end_date is after today (%s): use weather_forecast for days to come", last.Format("2006-01-02"))
		case int(end.Sub(start).Hours()/24)+1 > o.HistoryMaxDays:
			return Args{}, fmt.Errorf("one call gives at most %d days: ask for a shorter span", o.HistoryMaxDays)
		}
		a.Start, a.End = start.Format("2006-01-02"), end.Format("2006-01-02")
	}
	return a, nil
}

// Position is the person's position as the connector is handed it: the one
// get_location finds (turn.PersonPosition), or their home place.
type Position struct {
	// Known is false when nothing is known.
	Known bool
	// Coordinates says Latitude and Longitude hold the position; a home
	// place written as a name has none, and Place holds it.
	Coordinates         bool
	Latitude, Longitude float64
	Place               string
	// Source is now, last known or home, as get_location says it.
	Source string
	// Why says, in a clause, why the position now is not known.
	Why string
}
