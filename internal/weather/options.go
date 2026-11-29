package weather

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// Endpoints are the addresses the sources with no key are reached at.
type Endpoints struct {
	Forecast  string // weather.openmeteo_forecast_endpoint: forecasts and current conditions
	History   string // weather.openmeteo_history_endpoint
	Air       string // weather.openmeteo_air_endpoint
	Geocoding string // weather.openmeteo_geocoding_endpoint
	Alerts    string // weather.nws_endpoint: the Weather Service's API
}

// Options are the install's weather settings, in settings/agents.json. The
// person's own (weather.units, weather.home) are read by the connector when
// a call is made.
type Options struct {
	Endpoints Endpoints
	// UserAgent is what every call to the Weather Service says it is
	// (weather.user_agent). The shipped value names the software only.
	UserAgent string
	// MaxDays and DefaultDays bound a forecast's days; HourlyMax its hours.
	MaxDays, DefaultDays, HourlyMax int
	// HistoryMaxDays is the longest span of past days one call asks for.
	HistoryMaxDays int
	// AlertChars is the most characters of one alert's text an answer keeps.
	AlertChars int
	// CacheMax is the most answers the cache keeps.
	CacheMax int
	// MaxBytes is the most bytes of one answer read from a source.
	MaxBytes int64
	// CacheFor keeps forecasts, conditions, air quality and alerts;
	// HistoryCacheFor keeps past days and place names.
	CacheFor, HistoryCacheFor time.Duration
	// Timeout is how long one call to a source may take.
	Timeout time.Duration
	// OpenMeteo are Open-Meteo's limits, counted for the whole install, and
	// ReservePercent the share of each held back.
	OpenMeteo      sharedservice.Limits
	ReservePercent int
}

// Keys are the settings ReadOptions reads.
var Keys = []string{
	"weather.max_days", "weather.default_days", "weather.hourly_max", "weather.history_max_days", "weather.alert_chars",
	"weather.cache_max", "weather.max_bytes", "weather.cache_for", "weather.history_cache_for", "weather.timeout",
	"weather.user_agent", "weather.openmeteo_per_minute", "weather.openmeteo_per_hour", "weather.openmeteo_per_day",
	"weather.reserve_percent", "weather.openmeteo_forecast_endpoint", "weather.openmeteo_history_endpoint",
	"weather.openmeteo_air_endpoint", "weather.openmeteo_geocoding_endpoint", "weather.nws_endpoint",
}

// ReadOptions reads the options from wherever setting values are kept.
func ReadOptions(get func(key string) (string, bool)) (Options, error) {
	v := map[string]string{}
	for _, key := range Keys {
		s, ok := get(key)
		if !ok {
			return Options{}, fmt.Errorf("the %s setting is missing", key)
		}
		v[key] = s
	}
	var o Options
	var err error
	num := func(key string, into *int) {
		if err == nil {
			if *into, err = strconv.Atoi(v[key]); err != nil {
				err = fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	dur := func(key string, into *time.Duration) {
		if err == nil {
			if *into, err = time.ParseDuration(v[key]); err != nil {
				err = fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	num("weather.max_days", &o.MaxDays)
	num("weather.default_days", &o.DefaultDays)
	num("weather.hourly_max", &o.HourlyMax)
	num("weather.history_max_days", &o.HistoryMaxDays)
	num("weather.alert_chars", &o.AlertChars)
	num("weather.cache_max", &o.CacheMax)
	num("weather.openmeteo_per_minute", &o.OpenMeteo.PerMinute)
	num("weather.openmeteo_per_hour", &o.OpenMeteo.PerHour)
	num("weather.openmeteo_per_day", &o.OpenMeteo.PerDay)
	num("weather.reserve_percent", &o.ReservePercent)
	dur("weather.cache_for", &o.CacheFor)
	dur("weather.history_cache_for", &o.HistoryCacheFor)
	dur("weather.timeout", &o.Timeout)
	if err == nil {
		if o.MaxBytes, err = strconv.ParseInt(v["weather.max_bytes"], 10, 64); err != nil {
			err = fmt.Errorf("weather.max_bytes: %w", err)
		}
	}
	if err != nil {
		return Options{}, err
	}
	o.UserAgent = strings.TrimSpace(v["weather.user_agent"])
	o.Endpoints = Endpoints{
		Forecast: v["weather.openmeteo_forecast_endpoint"], History: v["weather.openmeteo_history_endpoint"],
		Air: v["weather.openmeteo_air_endpoint"], Geocoding: v["weather.openmeteo_geocoding_endpoint"], Alerts: v["weather.nws_endpoint"],
	}
	return o, o.Check()
}

// Check says what is wrong with the options.
func (o Options) Check() error {
	switch {
	case o.MaxDays < 1 || o.MaxDays > 16:
		return errors.New("weather.max_days must be from 1 to 16, the most Open-Meteo forecasts")
	case o.DefaultDays < 1 || o.DefaultDays > o.MaxDays:
		return errors.New("weather.default_days must be from 1 to weather.max_days")
	case o.HourlyMax < 1 || o.HourlyMax > 384:
		return errors.New("weather.hourly_max must be from 1 to 384")
	case o.HistoryMaxDays < 1 || o.HistoryMaxDays > 366:
		return errors.New("weather.history_max_days must be from 1 to 366")
	case o.AlertChars < 100:
		return errors.New("weather.alert_chars must be 100 or more")
	case o.CacheMax < 1:
		return errors.New("weather.cache_max must be 1 or more")
	case o.MaxBytes < 1024:
		return errors.New("weather.max_bytes must be 1024 or more")
	case o.CacheFor < 0 || o.HistoryCacheFor < 0:
		return errors.New("weather.cache_for and weather.history_cache_for cannot be negative")
	case o.Timeout <= 0:
		return errors.New("weather.timeout must be longer than nothing")
	case o.ReservePercent < 0 || o.ReservePercent > 90:
		return errors.New("weather.reserve_percent must be from 0 to 90")
	case !plainLine(o.UserAgent) || o.UserAgent == "" || len(o.UserAgent) > 200:
		return errors.New("weather.user_agent must be one line of at most 200 characters")
	}
	if err := o.OpenMeteo.Check(); err != nil {
		return fmt.Errorf("the weather.openmeteo_per_* settings: %w", err)
	}
	for key, address := range map[string]string{
		"weather.openmeteo_forecast_endpoint": o.Endpoints.Forecast, "weather.openmeteo_history_endpoint": o.Endpoints.History,
		"weather.openmeteo_air_endpoint": o.Endpoints.Air, "weather.openmeteo_geocoding_endpoint": o.Endpoints.Geocoding,
		"weather.nws_endpoint": o.Endpoints.Alerts,
	} {
		if u, err := url.Parse(address); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" {
			return fmt.Errorf("%s must be an https address with no query", key)
		}
	}
	return nil
}

func plainLine(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' || !unicode.IsPrint(r) && r != ' ' })
}
