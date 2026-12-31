package google

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"keystone/internal/undo"
)

// How a change to the calendar, or a draft, is taken back (P23-02). Each
// tool keeps what its way back needs from Google's own answer, never from
// the call. An event that anyone has changed since is left as it is.
const (
	undoAdded   = "calendar_added"
	undoChanged = "calendar_changed"
	undoDeleted = "calendar_deleted"
	undoDraft   = "gmail_draft"
)

// UndoKinds are the ways back of a service's tools.
func UndoKinds(s Service) []string {
	if s == Calendar {
		return []string{undoAdded, undoChanged, undoDeleted}
	}
	return []string{undoDraft}
}

type undoEvent struct {
	Calendar string `json:"calendar,omitempty"`
	Event    string `json:"event"`
	// ETag is the event as the tool left it.
	ETag string `json:"etag,omitempty"`
	// Tells is whether Google tells anyone when it is taken back.
	Tells bool `json:"tells,omitempty"`
	// Was is what a change changed, as it was.
	Was map[string]any `json:"was,omitempty"`
}

// explicit is a time with its other fields empty, so putting back a day over
// a time, or a time over a day, leaves neither.
func (t gTime) explicit() map[string]any {
	or := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return map[string]any{"date": or(t.Date), "dateTime": or(t.DateTime), "timeZone": or(t.TimeZone)}
}

// was is the fields of the event that a change is about to change.
func (e gEvent) was(patch map[string]any) map[string]any {
	guests := e.Attendees
	if guests == nil {
		guests = []gAttendee{}
	}
	all := map[string]any{"summary": e.Summary, "location": e.Location, "description": e.Description,
		"start": e.Start.explicit(), "end": e.End.explicit(), "attendees": guests}
	out := map[string]any{}
	for k := range patch {
		out[k] = all[k]
	}
	return out
}

func toldToo(says string, tells bool) string {
	if tells {
		return says + " Google tells its guests."
	}
	return says
}

// Undo takes one change back and says what it did.
func Undo(ctx context.Context, a API, kind string, data json.RawMessage) (string, error) {
	if kind == undoDraft {
		var d struct {
			Draft string `json:"draft"`
		}
		if json.Unmarshal(data, &d) != nil || !idShape.MatchString(d.Draft) {
			return "", errors.New("what was kept of the draft does not read")
		}
		return "The draft is gone.", a.call(ctx, "DELETE", a.gmail("drafts/"+d.Draft), nil, nil, nil)
	}
	var u undoEvent
	if json.Unmarshal(data, &u) != nil || checkCalendar(u.Calendar) != nil || checkEventID(u.Event) != nil {
		return "", errors.New("what was kept of the event does not read")
	}
	tells := 0
	if u.Tells {
		tells = 1
	}
	address := a.events(u.Calendar, "/"+url.PathEscape(u.Event)+"?sendUpdates="+sendUpdates(tells))
	var did string
	var err error
	switch kind {
	case undoAdded:
		did, err = "The event is off your calendar.", a.call(ctx, "DELETE", address, nil, ifMatch(u.ETag), nil)
	case undoChanged:
		did, err = "The event is as it was.", a.call(ctx, "PATCH", address, u.Was, ifMatch(u.ETag), nil)
	case undoDeleted:
		// Google keeps a deleted event for a while, as cancelled.
		did, err = "The event is back on your calendar.", a.call(ctx, "PATCH", address, map[string]any{"status": "confirmed"}, nil, nil)
	default:
		return "", undo.ErrCannot
	}
	var g *Error
	if errors.As(err, &g) {
		switch g.Status {
		case http.StatusPreconditionFailed:
			return "", undo.Refused{Why: "The event was changed since, so it was left as it is."}
		case http.StatusNotFound, http.StatusGone:
			return "", undo.Refused{Why: "The event is no longer on your calendar."}
		}
	}
	if err != nil {
		return "", err
	}
	return did, nil
}
