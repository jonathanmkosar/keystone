package weather

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// Open-Meteo, the default source: forecasts, current conditions, past days,
// air quality and place names, with no key. Free for non-commercial use,
// with attribution.

// OpenMeteoAttribution is the line every Open-Meteo answer ends with.
const OpenMeteoAttribution = "Weather data by Open-Meteo.com, CC BY 4.0"

// geocodeCount is how many places of a name geocoding is asked for: the
// first is used, and the others are named so the model can see the name
// was not the only one.
const geocodeCount = 3

func (s Service) openMeteo() Source {
	o := s.Options
	return Source{
		ID: "openmeteo", Label: "Open-Meteo", Attribution: OpenMeteoAttribution,
		Service: ServiceOpenMeteo, Limits: o.OpenMeteo, ReservePercent: o.ReservePercent,
		Kinds: []Kind{Forecast, Current, History, AirQuality, Geocode},
		Fetch: func(ctx context.Context, hc *http.Client, q Query) (Answer, error) {
			return openMeteoFetch(ctx, hc, o, q)
		},
	}
}

// The values asked for each kind.
const (
	omDailyForecast = "weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max,precipitation_sum,wind_speed_10m_max"
	omDailyHistory  = "weather_code,temperature_2m_max,temperature_2m_min,precipitation_sum,wind_speed_10m_max"
	omHourly        = "temperature_2m,weather_code,precipitation_probability,precipitation,wind_speed_10m"
	omCurrent       = "temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,weather_code,wind_speed_10m,wind_direction_10m"
	omAir           = "us_aqi,european_aqi,pm2_5,pm10,ozone,nitrogen_dioxide,sulphur_dioxide,carbon_monoxide"
)

func openMeteoFetch(ctx context.Context, hc *http.Client, o Options, q Query) (Answer, error) {
	v := url.Values{}
	base := o.Endpoints.Forecast
	if q.Kind == Geocode {
		v.Set("name", q.Place)
		v.Set("count", strconv.Itoa(geocodeCount))
		v.Set("language", "en")
		v.Set("format", "json")
		body, err := get(ctx, hc, o.Endpoints.Geocoding+"?"+v.Encode(), nil, o.MaxBytes)
		if err != nil {
			return Answer{}, err
		}
		return readPlaces(body)
	}
	v.Set("latitude", q.At.Lat())
	v.Set("longitude", q.At.Lon())
	v.Set("timezone", "auto")
	if q.Kind != AirQuality && q.Units == Imperial {
		v.Set("temperature_unit", "fahrenheit")
		v.Set("wind_speed_unit", "mph")
		v.Set("precipitation_unit", "inch")
	}
	switch q.Kind {
	case Forecast:
		v.Set("daily", omDailyForecast)
		v.Set("forecast_days", strconv.Itoa(q.Days))
		if q.Hourly {
			v.Set("hourly", omHourly)
			v.Set("forecast_hours", strconv.Itoa(q.Hours))
		}
	case Current:
		v.Set("current", omCurrent)
	case History:
		base = o.Endpoints.History
		v.Set("daily", omDailyHistory)
		v.Set("start_date", q.Start)
		v.Set("end_date", q.End)
	case AirQuality:
		base = o.Endpoints.Air
		v.Set("current", omAir)
	default:
		return Answer{}, ErrNoSource
	}
	body, err := get(ctx, hc, base+"?"+v.Encode(), nil, o.MaxBytes)
	if err != nil {
		return Answer{}, err
	}
	return readOpenMeteo(body, q.Kind)
}

// unreadable is an answer that is not what Open-Meteo sends.
func unreadable() error {
	return &Failed{Outcome: sharedservice.Outcome{Why: sharedservice.Unavailable}, Reason: "its answer did not read as weather"}
}

type omSeries struct {
	Time   []string   `json:"time"`
	Code   []*float64 `json:"weather_code"`
	Max    []*float64 `json:"temperature_2m_max"`
	Min    []*float64 `json:"temperature_2m_min"`
	Chance []*float64 `json:"precipitation_probability_max"`
	Rain   []*float64 `json:"precipitation_sum"`
	Wind   []*float64 `json:"wind_speed_10m_max"`

	Temp       []*float64 `json:"temperature_2m"`
	HourChance []*float64 `json:"precipitation_probability"`
	HourRain   []*float64 `json:"precipitation"`
	HourWind   []*float64 `json:"wind_speed_10m"`
}

type omNow struct {
	Time     string   `json:"time"`
	Temp     *float64 `json:"temperature_2m"`
	Feels    *float64 `json:"apparent_temperature"`
	Humidity *float64 `json:"relative_humidity_2m"`
	Rain     *float64 `json:"precipitation"`
	Code     *float64 `json:"weather_code"`
	Wind     *float64 `json:"wind_speed_10m"`
	Dir      *float64 `json:"wind_direction_10m"`

	US   *float64 `json:"us_aqi"`
	EU   *float64 `json:"european_aqi"`
	PM25 *float64 `json:"pm2_5"`
	PM10 *float64 `json:"pm10"`
	O3   *float64 `json:"ozone"`
	NO2  *float64 `json:"nitrogen_dioxide"`
	SO2  *float64 `json:"sulphur_dioxide"`
	CO   *float64 `json:"carbon_monoxide"`
}

func at(xs []*float64, i int) *float64 {
	if i < len(xs) {
		return xs[i]
	}
	return nil
}

func readOpenMeteo(body []byte, k Kind) (Answer, error) {
	var r struct {
		Timezone string    `json:"timezone"`
		Daily    *omSeries `json:"daily"`
		Hourly   *omSeries `json:"hourly"`
		Current  *omNow    `json:"current"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return Answer{}, unreadable()
	}
	a := Answer{TimeZone: r.Timezone}
	switch k {
	case Forecast, History:
		if r.Daily == nil {
			return Answer{}, unreadable()
		}
		for i, t := range r.Daily.Time {
			a.Days = append(a.Days, Day{Date: t, Code: at(r.Daily.Code, i), Max: at(r.Daily.Max, i), Min: at(r.Daily.Min, i),
				RainChance: at(r.Daily.Chance, i), Rain: at(r.Daily.Rain, i), Wind: at(r.Daily.Wind, i)})
		}
		if r.Hourly != nil {
			for i, t := range r.Hourly.Time {
				a.Hours = append(a.Hours, Hour{Time: t, Code: at(r.Hourly.Code, i), Temp: at(r.Hourly.Temp, i), RainChance: at(r.Hourly.HourChance, i),
					Rain: at(r.Hourly.HourRain, i), Wind: at(r.Hourly.HourWind, i)})
			}
		}
	case Current:
		c := r.Current
		if c == nil {
			return Answer{}, unreadable()
		}
		a.Now = &Now{Time: c.Time, Code: c.Code, Temp: c.Temp, Feels: c.Feels, Humidity: c.Humidity, Rain: c.Rain, Wind: c.Wind, Direction: c.Dir}
	case AirQuality:
		c := r.Current
		if c == nil {
			return Answer{}, unreadable()
		}
		a.Air = &Air{Time: c.Time, US: c.US, EU: c.EU, PM25: c.PM25, PM10: c.PM10, Ozone: c.O3, NO2: c.NO2, SO2: c.SO2, CO: c.CO}
	}
	return a, nil
}

func readPlaces(body []byte) (Answer, error) {
	var r struct {
		Results []struct {
			Name        string  `json:"name"`
			Latitude    float64 `json:"latitude"`
			Longitude   float64 `json:"longitude"`
			Country     string  `json:"country"`
			CountryCode string  `json:"country_code"`
			Admin1      string  `json:"admin1"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return Answer{}, unreadable()
	}
	a := Answer{Places: []Place{}}
	for _, p := range r.Results {
		if p.Latitude < -90 || p.Latitude > 90 || p.Longitude < -180 || p.Longitude > 180 {
			continue
		}
		a.Places = append(a.Places, Place{Name: clip(oneLine(p.Name), 100), Region: clip(oneLine(p.Admin1), 100), Country: clip(oneLine(p.Country), 100),
			CountryCode: clip(oneLine(p.CountryCode), 2), Latitude: p.Latitude, Longitude: p.Longitude})
	}
	return a, nil
}
