package google

import (
	"context"
	"fmt"
	"net/url"
	"strings"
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
	read := func(t gTime) (time.Time, bool) {
		if t.Date != "" {
			d, err := time.ParseInLocation("2006-01-02", t.Date, from.Location())
			return d, err == nil
		}
		d, err := time.Parse(time.RFC3339, t.DateTime)
		return d.In(from.Location()), err == nil
	}
	out := []Entry{}
	for _, e := range list.Items {
		declined := false
		for _, g := range e.Attendees {
			declined = declined || g.Self && g.ResponseStatus == "declined"
		}
		start, ok1 := read(e.Start)
		end, ok2 := read(e.End)
		if e.Status == "cancelled" || declined || !ok1 || !ok2 || len(out) >= most {
			continue
		}
		title := clip(oneLine(e.Summary), maxTitle)
		if strings.TrimSpace(title) == "" {
			title = "(no title)"
		}
		out = append(out, Entry{ID: e.ID, Title: title, Where: clip(oneLine(e.Location), maxLocation), Start: start, End: end, AllDay: e.Start.Date != ""})
	}
	return out, nil
}
