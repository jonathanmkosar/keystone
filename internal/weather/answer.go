package weather

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Answer is what a source gives, in one shape whichever source it is.
// Values a source left out are nil, and are left out of the words.
type Answer struct {
	// Source is the label of the source that answered, and Attribution the
	// line the words end with.
	Source, Attribution string
	// Units is Metric or Imperial.
	Units string
	// TimeZone is the place's, which every time is local to.
	TimeZone string

	Days  []Day
	Hours []Hour
	Now   *Now
	Air   *Air
	// Alerts are active watches and warnings; NoAlerts says why there is
	// no list, such as a place no source covers.
	Alerts   []Alert
	NoAlerts string
	// Places are what geocoding found for a name, the best first.
	Places []Place
}

// Day is one day's values. Code is a WMO weather code.
type Day struct {
	Date                                   string
	Code, Max, Min, RainChance, Rain, Wind *float64
}

// Hour is one hour's values.
type Hour struct {
	Time                               string
	Code, Temp, RainChance, Rain, Wind *float64
}

// Now is the conditions now. Direction is where the wind comes from, in
// degrees.
type Now struct {
	Time                                               string
	Code, Temp, Feels, Humidity, Rain, Wind, Direction *float64
}

// Air is the air quality now: the US and European indexes, and the parts in
// micrograms a cubic metre.
type Air struct {
	Time                                    string
	US, EU, PM25, PM10, Ozone, NO2, SO2, CO *float64
}

// Alert is one watch or warning, in the service's own words.
type Alert struct {
	Event, Severity, Urgency, Headline, Area string
	From, Until                              string
	Description, Instruction, Sender         string
}

// Place is one place geocoding found.
type Place struct {
	Name, Region, Country, CountryCode string
	Latitude, Longitude                float64
}

// Label is the place's name with its region and country.
func (p Place) Label() string {
	parts := []string{p.Name}
	for _, x := range []string{p.Region, p.Country} {
		if x != "" && x != p.Name {
			parts = append(parts, x)
		}
	}
	return strings.Join(parts, ", ")
}

// Where is the place a call is for, as the model reads it.
type Where struct {
	At Point
	// Label names the place, such as a geocoded name; empty for bare
	// coordinates.
	Label string
	// From says how it was found, such as "the place given" or "the
	// person's home place".
	From string
	// Country is the country code geocoding gave, when it did.
	Country string
	// Others are other places of the same name geocoding found.
	Others []string
	// FoundBy is the source that geocoded it, when one did.
	FoundBy string
}

// Words is the line that starts an answer.
func (w Where) Words() string {
	at := fmt.Sprintf("%s, %s, rounded to about %s", w.At.Lat(), w.At.Lon(), w.At.Distance())
	s := "For " + at
	if w.Label != "" {
		s = "For " + w.Label + " (" + at + ")"
	}
	if w.From != "" {
		s += ": " + w.From
	}
	s += "."
	if len(w.Others) > 0 {
		s += " Other places of that name: " + strings.Join(w.Others, "; ") + "."
	}
	return s
}

// unitWords are the units an answer's values are in.
type unitWords struct{ temp, wind, rain string }

func unitsOf(u string) unitWords {
	if u == Imperial {
		return unitWords{temp: "°F", wind: "mph", rain: "in"}
	}
	return unitWords{temp: "°C", wind: "km/h", rain: "mm"}
}

// num writes a value with at most one decimal.
func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

// whole writes a value as a whole number.
func whole(v float64) string { return strconv.FormatFloat(math.Round(v), 'f', 0, 64) }

// Text is the answer as the model reads it: where, the values in the
// person's units, and the line naming the source.
func (a Answer) Text(q Query, w Where, alertChars int) string {
	u := unitsOf(a.Units)
	var b strings.Builder
	b.WriteString(w.Words())
	b.WriteString("\n")
	zone := ""
	if a.TimeZone != "" {
		zone = " Times are local to the place (" + a.TimeZone + ")."
	}
	switch q.Kind {
	case Forecast:
		fmt.Fprintf(&b, "Forecast for %d days, in %s, %s and %s.%s\n", len(a.Days), u.temp, u.wind, u.rain, zone)
		for _, d := range a.Days {
			b.WriteString("- " + dayLine(d, u, true) + "\n")
		}
		if len(a.Hours) > 0 {
			fmt.Fprintf(&b, "Hour by hour, the next %d hours:\n", len(a.Hours))
			for _, h := range a.Hours {
				b.WriteString("- " + hourLine(h, u) + "\n")
			}
		}
	case History:
		fmt.Fprintf(&b, "Past days, from %s to %s, in %s, %s and %s.%s\n", q.Start, q.End, u.temp, u.wind, u.rain, zone)
		for _, d := range a.Days {
			b.WriteString("- " + dayLine(d, u, false) + "\n")
		}
		if len(a.Days) == 0 {
			b.WriteString("No values were given for those days.\n")
		}
	case Current:
		if a.Now == nil {
			b.WriteString("No conditions were given.\n")
			break
		}
		b.WriteString(nowLine(*a.Now, u) + zone + "\n")
	case AirQuality:
		if a.Air == nil {
			b.WriteString("No air quality was given.\n")
			break
		}
		b.WriteString(airLine(*a.Air) + zone + "\n")
	case Alerts:
		switch {
		case a.NoAlerts != "":
			b.WriteString(a.NoAlerts + "\n")
		case len(a.Alerts) == 0:
			b.WriteString("No watches or warnings are active for this place.\n")
		default:
			fmt.Fprintf(&b, "%d active watches and warnings:\n", len(a.Alerts))
			for _, al := range a.Alerts {
				b.WriteString("- " + alertLine(al, alertChars) + "\n")
			}
		}
	}
	if w.FoundBy != "" && w.FoundBy != a.Source {
		b.WriteString("The place was found by " + w.FoundBy + "'s place search.\n")
	}
	if a.Attribution != "" && !(q.Kind == Alerts && a.NoAlerts != "") {
		b.WriteString(a.Attribution)
	}
	return strings.TrimRight(b.String(), "\n")
}

func dateWords(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return s
	}
	return t.Format("Monday 2 January 2006")
}

func dayLine(d Day, u unitWords, chance bool) string {
	parts := []string{}
	if d.Code != nil {
		parts = append(parts, Condition(int(*d.Code)))
	}
	switch {
	case d.Min != nil && d.Max != nil:
		parts = append(parts, num(*d.Min)+" to "+num(*d.Max)+" "+u.temp)
	case d.Max != nil:
		parts = append(parts, "high "+num(*d.Max)+" "+u.temp)
	case d.Min != nil:
		parts = append(parts, "low "+num(*d.Min)+" "+u.temp)
	}
	rain := ""
	if chance && d.RainChance != nil {
		rain = "rain chance " + whole(*d.RainChance) + "%"
	}
	if d.Rain != nil {
		if rain != "" {
			rain += ", "
		}
		rain += num(*d.Rain) + " " + u.rain + " of rain"
	}
	if rain != "" {
		parts = append(parts, rain)
	}
	if d.Wind != nil {
		parts = append(parts, "wind up to "+whole(*d.Wind)+" "+u.wind)
	}
	if len(parts) == 0 {
		parts = append(parts, "no values given")
	}
	return dateWords(d.Date) + ": " + strings.Join(parts, "; ")
}

func hourLine(h Hour, u unitWords) string {
	parts := []string{}
	if h.Temp != nil {
		parts = append(parts, num(*h.Temp)+" "+u.temp)
	}
	if h.Code != nil {
		parts = append(parts, Condition(int(*h.Code)))
	}
	if h.RainChance != nil {
		parts = append(parts, "rain chance "+whole(*h.RainChance)+"%")
	}
	if h.Rain != nil {
		parts = append(parts, num(*h.Rain)+" "+u.rain)
	}
	if h.Wind != nil {
		parts = append(parts, "wind "+whole(*h.Wind)+" "+u.wind)
	}
	return strings.Replace(h.Time, "T", " ", 1) + ": " + strings.Join(parts, ", ")
}

func nowLine(n Now, u unitWords) string {
	parts := []string{}
	if n.Code != nil {
		parts = append(parts, Condition(int(*n.Code)))
	}
	if n.Temp != nil {
		parts = append(parts, num(*n.Temp)+" "+u.temp)
	}
	if n.Feels != nil {
		parts = append(parts, "feels like "+num(*n.Feels)+" "+u.temp)
	}
	if n.Humidity != nil {
		parts = append(parts, "humidity "+whole(*n.Humidity)+"%")
	}
	if n.Rain != nil {
		parts = append(parts, num(*n.Rain)+" "+u.rain+" of rain in the last interval")
	}
	if n.Wind != nil {
		w := "wind " + whole(*n.Wind) + " " + u.wind
		if n.Direction != nil {
			w += " from the " + compass(*n.Direction) + " (" + whole(*n.Direction) + "°)"
		}
		parts = append(parts, w)
	}
	head := "Now"
	if n.Time != "" {
		head += " (as of " + strings.Replace(n.Time, "T", " ", 1) + ")"
	}
	if len(parts) == 0 {
		return head + ": no values given."
	}
	return head + ": " + strings.Join(parts, ", ") + "."
}

func airLine(a Air) string {
	head := "Air quality now"
	if a.Time != "" {
		head += " (as of " + strings.Replace(a.Time, "T", " ", 1) + ")"
	}
	var idx []string
	if a.US != nil {
		idx = append(idx, "US AQI "+whole(*a.US)+" ("+usBand(*a.US)+")")
	}
	if a.EU != nil {
		idx = append(idx, "European AQI "+whole(*a.EU)+" ("+euBand(*a.EU)+")")
	}
	var parts []string
	for _, p := range []struct {
		name string
		v    *float64
	}{{"PM2.5", a.PM25}, {"PM10", a.PM10}, {"ozone", a.Ozone}, {"nitrogen dioxide", a.NO2}, {"sulphur dioxide", a.SO2}, {"carbon monoxide", a.CO}} {
		if p.v != nil {
			parts = append(parts, p.name+" "+num(*p.v)+" µg/m³")
		}
	}
	s := head + ": "
	if len(idx) == 0 && len(parts) == 0 {
		return s + "no values given."
	}
	if len(idx) > 0 {
		s += strings.Join(idx, ", ") + "."
	}
	if len(parts) > 0 {
		if len(idx) > 0 {
			s += " "
		}
		s += "Parts: " + strings.Join(parts, ", ") + "."
	}
	return s
}

func alertLine(a Alert, most int) string {
	s := a.Event
	if s == "" {
		s = "An alert"
	}
	var tags []string
	for _, t := range []string{a.Severity, a.Urgency} {
		if t != "" && !strings.EqualFold(t, "unknown") {
			tags = append(tags, strings.ToLower(t))
		}
	}
	if len(tags) > 0 {
		s += " (" + strings.Join(tags, ", ") + ")"
	}
	if a.Headline != "" {
		s += ": " + a.Headline
	}
	if a.Area != "" {
		s += ". Area: " + clip(a.Area, 300)
	}
	if a.From != "" || a.Until != "" {
		s += ". From " + orUnknown(a.From) + " until " + orUnknown(a.Until)
	}
	if a.Description != "" {
		s += ". " + clip(oneLine(a.Description), most)
	}
	if a.Instruction != "" {
		s += " What to do: " + clip(oneLine(a.Instruction), most)
	}
	if a.Sender != "" {
		s += " (" + a.Sender + ")"
	}
	return s
}

func orUnknown(s string) string {
	if s == "" {
		return "a time not given"
	}
	return s
}

func usBand(v float64) string {
	switch {
	case v <= 50:
		return "good"
	case v <= 100:
		return "moderate"
	case v <= 150:
		return "unhealthy for sensitive groups"
	case v <= 200:
		return "unhealthy"
	case v <= 300:
		return "very unhealthy"
	}
	return "hazardous"
}

func euBand(v float64) string {
	switch {
	case v <= 20:
		return "good"
	case v <= 40:
		return "fair"
	case v <= 60:
		return "moderate"
	case v <= 80:
		return "poor"
	case v <= 100:
		return "very poor"
	}
	return "extremely poor"
}

func compass(deg float64) string {
	names := []string{"north", "north-east", "east", "south-east", "south", "south-west", "west", "north-west"}
	i := int(math.Mod(math.Round(math.Mod(deg, 360)/45)+8, 8))
	return names[i]
}

// Condition is a WMO weather code in words.
func Condition(code int) string {
	switch code {
	case 0:
		return "clear sky"
	case 1:
		return "mainly clear"
	case 2:
		return "partly cloudy"
	case 3:
		return "overcast"
	case 45, 48:
		return "fog"
	case 51:
		return "light drizzle"
	case 53:
		return "drizzle"
	case 55:
		return "heavy drizzle"
	case 56, 57:
		return "freezing drizzle"
	case 61:
		return "light rain"
	case 63:
		return "rain"
	case 65:
		return "heavy rain"
	case 66, 67:
		return "freezing rain"
	case 71:
		return "light snow"
	case 73:
		return "snow"
	case 75:
		return "heavy snow"
	case 77:
		return "snow grains"
	case 80:
		return "light showers"
	case 81:
		return "showers"
	case 82:
		return "violent showers"
	case 85:
		return "light snow showers"
	case 86:
		return "heavy snow showers"
	case 95:
		return "thunderstorm"
	case 96, 99:
		return "thunderstorm with hail"
	}
	return "weather code " + strconv.Itoa(code)
}
