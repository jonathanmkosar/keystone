package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/weather/weathertest"
	"github.com/jonathanmkosar/keystone/settings"
)

// The weather connector (P7-11): its sources in internal/weather, and a
// stand-in for them, served on this machine for tests and verify only.
func init() {
	componentDocs["internal/weather"] = "docs/architecture/weather.md"
	componentDocs["internal/weather/weathertest"] = "docs/architecture/weather.md"
	networkAllowed["internal/weather"] = "asks Open-Meteo and the National Weather Service at the weather.* addresses, through the client internal/connectors dials public addresses with; its tests call a stand-in on this machine only"
	networkAllowed["internal/weather/weathertest"] = "a stand-in for the weather sources served on this machine, for tests and verify; never in the server Keystone ships"
}

// The "weather" check (P7-11). On the shipped settings, on a throwaway
// folder, with one invented person and a stand-in for the weather sources
// on this machine:
//
//  1. The shipped weather.user_agent names the software only: no address
//     and no contact.
//  2. A new install has weather for everyone.
//  3. At each of location.decimals' values, a call with coordinates more
//     exact than the setting, a place found by name, and alerts for a point
//     in the United States each reach the stand-in with no coordinate more
//     exact than the setting; the Weather Service is sent the user agent.
//  4. In a chat held for sensitive content, a place or coordinates given in
//     the call are refused and nothing is sent.
func checkWeather(string) error {
	reg, err := settings.Registry()
	if err != nil {
		return err
	}
	ua, ok := settings.Lookup(reg, "weather.user_agent")
	if !ok {
		return fmt.Errorf("the weather.user_agent setting is missing")
	}
	shipped := settings.Shipped(ua)
	if shipped == "" || strings.Contains(shipped, "@") || strings.Contains(strings.ToLower(shipped), "http") || strings.Contains(strings.ToLower(shipped), "mailto") {
		return fmt.Errorf("the shipped weather.user_agent must name the software only, with no address and no contact: %q", shipped)
	}

	dir, err := os.MkdirTemp("", "keystone-verify-weather-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	in, err := tenant.OpenWithKeeper(dir, secrets.NewMemoryKeeper())
	if err != nil {
		return err
	}
	made, err := in.Create("Test Person One")
	if err != nil {
		return err
	}
	s, err := in.Store(made.ID)
	if err != nil {
		return err
	}
	defer s.Close()
	sv := weathertest.NewStandin()
	defer sv.Close()
	c, err := app.Defaults()
	if err != nil {
		return err
	}
	o := c.Connectors
	o.Install = in
	o.Weather.Endpoints, o.Weather.OnThisMachine = sv.Endpoints(), true
	o.Weather.CacheFor, o.Weather.HistoryCacheFor = 0, 0 // every call reaches the stand-in
	ctx := context.Background()
	if err := o.EnsureBuiltins(ctx); err != nil {
		return err
	}
	k, err := o.AdminSet().Get(ctx, connectors.WeatherName)
	if err != nil || k.For != "everyone" || !k.Enabled {
		return fmt.Errorf("a new install has no weather connector for everyone: %+v, %v", k, err)
	}
	p := connectors.NewPool(o, nil)
	defer p.Close()
	ch, err := chat.Create(s)
	if err != nil {
		return err
	}
	call := func(chatID, tool, args string) (string, error) {
		_, run := p.ForCall(ctx, s, chatID, nil, nil)
		t, ok := run[tool]
		if !ok {
			return "", fmt.Errorf("%s was not offered", tool)
		}
		return t.Run(ctx, tools.Input{Store: s, ChatID: chatID, Args: json.RawMessage(args)})
	}
	for _, d := range []string{"1", "2", "3", "4"} {
		if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, "location.decimals", d); err != nil {
			return err
		}
		before := len(sv.Requests())
		for _, x := range [][2]string{
			{"weather_forecast", `{"latitude":12.3456789,"longitude":-45.6789123,"hourly":true}`},
			{"weather_current", `{"place":"Riverton"}`},
			{"weather_history", `{"latitude":12.3456789,"longitude":-45.6789123,"start_date":"2026-11-01","end_date":"2026-11-02"}`},
			{"weather_air_quality", `{"latitude":12.3456789,"longitude":-45.6789123}`},
			{"weather_alerts", `{"latitude":41.2345678,"longitude":-87.6543219}`},
		} {
			if _, err := call(ch.ID, x[0], x[1]); err != nil {
				return fmt.Errorf("%s at %s decimals: %v", x[0], d, err)
			}
		}
		reqs := sv.Requests()[before:]
		if len(reqs) < 5 {
			return fmt.Errorf("at %s decimals the stand-in was sent %d requests, want 5 or more", d, len(reqs))
		}
		for _, r := range reqs {
			values := []string{r.Query.Get("latitude"), r.Query.Get("longitude")}
			if pt := r.Query.Get("point"); pt != "" {
				values = strings.Split(pt, ",")
				if r.UserAgent != o.Weather.UserAgent {
					return fmt.Errorf("the Weather Service was sent the user agent %q", r.UserAgent)
				}
			}
			for _, v := range values {
				if most, _ := strconv.Atoi(d); strings.Contains(v, ".") && len(v)-strings.Index(v, ".")-1 > most {
					return fmt.Errorf("at %s decimals %s was sent the coordinate %s", d, r.Path, v)
				}
			}
		}
	}
	// A held chat sends nothing of its own.
	held, err := chat.Create(s)
	if err != nil {
		return err
	}
	if _, err := s.DB().Exec("INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('verify-held', ?, 'done', 'req', 'person', '{}', '2026-11-29T10:00:00.000Z')", held.ID); err != nil {
		return err
	}
	if _, err := s.DB().Exec("INSERT INTO turn_recall(turn_id, chat_id, sensitive) VALUES('verify-held', ?, 1)", held.ID); err != nil {
		return err
	}
	before := len(sv.Requests())
	for _, args := range []string{`{"place":"Riverton"}`, `{"latitude":12.3,"longitude":-45.6}`} {
		if _, err := call(held.ID, "weather_current", args); err == nil {
			return fmt.Errorf("in a held chat weather_current answered %s", args)
		}
	}
	if n := len(sv.Requests()) - before; n != 0 {
		return fmt.Errorf("in a held chat a place or coordinates given in the call were sent: %d requests", n)
	}
	return nil
}
