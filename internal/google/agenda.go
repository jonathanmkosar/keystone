package google

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// Entry is one event of the person's own calendar, as code reads it for the
// morning brief (P22-09).
type Entry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Where string `json:"where,omitempty"`
	// Start and End are times, or the first moment of a day in the zone
	// asked for when AllDay.
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	AllDay bool      `json:"all_day,omitempty"`
}

// Agenda returns the events of the person's main calendar from one time to
// another, soonest first, up to most of them. One the person declined, one
// that was cancelled and one whose time does not read are left out.
func Agenda(ctx context.Context, a API, from, to time.Time, most int) ([]Entry, error) {
	q := url.Values{}
	q.Set("singleEvents", "true")
	q.Set("orderBy", "startTime")
	q.Set("timeMin", from.Format(time.RFC3339))
	q.Set("timeMax", to.Format(time.RFC3339))
	q.Set("maxResults", fmt.Sprint(most))
	var list struct {
		Items []gEvent `json:"items"`
	}
	if err := a.call(ctx, "GET", a.events("", "?"+q.Encode()), nil, nil, &list); err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, e := range list.Items {
		if p, ok := planned(e, from.Location()); ok && !p.Declined && len(out) < most {
			out = append(out, p.Entry)
		}
	}
	return out, nil
}
