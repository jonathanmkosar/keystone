package turn

import (
	"math"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jonathanmkosar/keystone/internal/api"
)

// The route of location when the agent needs it (P10-08): the page's
// answer to a location_request. internal/app adds it to the one list
// beside Routes.

// LocationRoutes returns the route a page answers get_location's request
// with, served by r.
func LocationRoutes(r *Runner) []api.Route {
	return []api.Route{
		{
			Method: "POST", Path: api.Prefix + "chats/{id}/turns/{turn}/location", Handle: r.answerLocation,
			Summary: "The page's answer to a location_request event of the turn: the position, already rounded by the page, or the problem the browser gave instead. The server rounds the position again to the person's location.decimals before anything holds it. A position out of range is refused with 400; a request that no longer waits (answered, or its wait ended) with 409 not_waiting (P10-08).",
			Body:    LocationAnswer{}, Reply: LocationRequest{},
		},
	}
}

func (r *Runner) answerLocation(w http.ResponseWriter, req *http.Request, c api.Call) {
	t, err := getTurn(req.Context(), c.Store, req.PathValue("id"), req.PathValue("turn"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	var body LocationAnswer
	if !api.ReadJSON(w, req, &body) {
		return
	}
	if err := r.setup(); err != nil {
		r.answer(w, req, c, err)
		return
	}
	body.Request = strings.TrimSpace(body.Request)
	lat, lon := body.Latitude, body.Longitude
	switch {
	case body.Request == "":
		refused(w, req, "request names the location_request event being answered")
		return
	case (lat == nil) != (lon == nil):
		refused(w, req, "a position is a latitude and a longitude, both")
		return
	case lat == nil && strings.TrimSpace(body.Problem) == "":
		refused(w, req, "an answer is a position, or a problem saying why there is none")
		return
	case lat != nil && (math.IsNaN(*lat) || math.IsNaN(*lon) || math.Abs(*lat) > 90 || math.Abs(*lon) > 180):
		refused(w, req, "a position is a latitude from -90 to 90 and a longitude from -180 to 180")
		return
	}
	d := r.locationDecimals(req.Context(), c.Store)
	status := LocationRefused
	if lat != nil {
		// Rounded again here, to the person's setting, whatever the page sent.
		la, lo := roundTo(*lat, d), roundTo(*lon, d)
		body.Latitude, body.Longitude, body.Problem, status = &la, &lo, "", LocationAnswered
	} else if body.Problem = strings.TrimSpace(body.Problem); utf8.RuneCountInString(body.Problem) > problemMostChars {
		body.Problem = string([]rune(body.Problem)[:problemMostChars])
	}
	if !r.deliverLocation(c.Store.TenantID()+"/"+t.ID, body.Request, body) {
		api.Error(w, req, http.StatusConflict, "not_waiting", "no location request of this turn waits for that answer: it was answered, or its wait ended")
		return
	}
	api.WriteJSON(w, http.StatusOK, LocationRequest{ID: body.Request, TurnID: t.ID, ChatID: t.ChatID, Decimals: d, Status: status})
}
