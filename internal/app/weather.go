package app

import (
	"context"
	"fmt"

	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/turn"
	"github.com/jonathanmkosar/keystone/internal/weather"
)

// The weather connector (P7-11) is one of the admin's general connectors,
// built into Keystone. internal/connectors runs it; this file hands it the
// person's position as get_location finds it, and makes it for an install
// that has none when the server starts.

// locateForWeather is the person's position for a weather call with no
// place: get_location's, under its policy for the account, then the home
// place (turn.PersonPosition).
func locateForWeather(ctx context.Context, in tools.Input) (weather.Position, error) {
	p, err := turn.PersonPosition(ctx, in)
	if err != nil {
		return weather.Position{}, err
	}
	return weather.Position{Known: p.Known, Coordinates: p.Coordinates, Latitude: p.Latitude, Longitude: p.Longitude,
		Place: p.Place, Source: p.Source, Why: p.Why}, nil
}

// SeedBuiltins makes the connectors built into Keystone, weather now, the
// admin's general connectors, switched on, when the install has none of
// their names. The server calls it once, when it starts. A failure is
// logged and stops nothing: weather is then missing until the next start.
func SeedBuiltins(c Config) {
	if c.Install == nil {
		return
	}
	o := c.Connectors
	o.Install = c.Install
	if err := o.EnsureBuiltins(context.Background()); err != nil && c.Log != nil {
		fmt.Fprintf(c.Log, "connectors: the built-in connectors could not be made: %v\n", err)
	}
}
