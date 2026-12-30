package google

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

// What is new in a mailbox and a calendar since the last time Keystone
// asked (P22-10). These are read by code for the signal inbox, never by a
// model, and they change nothing at Google.

const (
	historyPage = 500
	eventsPage  = 250
	// mostPages ends a walk over pages that never ends.
	mostPages = 40
)

// Mail is one message's head: who, when and what about, with Gmail's own
// short snippet. The body is not in it.
type Mail struct {
	ID, Thread, From, To, Subject, Snippet string
	Sent                                   time.Time
	Labels                                 []string
	// Bulk says the message has a List-Unsubscribe header.
	Bulk bool
	// Out says the person sent it.
	Out bool
}

// MailMarker is where the mailbox stands now: MailSince from it returns
// what came after.
func MailMarker(ctx context.Context, a API) (string, error) {
	var p struct {
		HistoryID string `json:"historyId"`
	}
	if err := a.call(ctx, "GET", a.gmail("profile"), nil, nil, &p); err != nil {
		return "", err
	}
	if p.HistoryID == "" {
		return "", errors.New("Gmail did not say where the mailbox stands")
	}
	return p.HistoryID, nil
}

// MailSince returns the ids of the messages added since a marker, oldest
// first, and the marker to ask from next. old is true when Google no longer
// keeps the marker, which it does for about a week and sometimes only hours.
func MailSince(ctx context.Context, a API, marker string) (ids []string, next string, old bool, err error) {
	next = marker
	seen, page := map[string]bool{}, ""
	for range mostPages {
		q := url.Values{}
		q.Set("startHistoryId", marker)
		q.Set("historyTypes", "messageAdded")
		q.Set("maxResults", fmt.Sprint(historyPage))
		if page != "" {
			q.Set("pageToken", page)
		}
		var got struct {
			History []struct {
				ID    string `json:"id"`
				Added []struct {
					Message struct {
						ID string `json:"id"`
					} `json:"message"`
				} `json:"messagesAdded"`
			} `json:"history"`
			HistoryID string `json:"historyId"`
			Next      string `json:"nextPageToken"`
		}
		if err := a.call(ctx, "GET", a.gmail("history?"+q.Encode()), nil, nil, &got); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Status == http.StatusNotFound {
				return nil, "", true, nil
			}
			return nil, "", false, err
		}
		for _, h := range got.History {
			for _, m := range h.Added {
				if id := m.Message.ID; idShape.MatchString(id) && !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
			if h.ID != "" {
				next = h.ID // if the walk ends early, the rest is asked for next time
			}
		}
		if page = got.Next; page == "" {
			if got.HistoryID != "" {
				next = got.HistoryID
			}
			break
		}
	}
	return ids, next, false, nil
}

// MailRecent returns the ids of the messages of the last days, newest
// first, up to most of them.
func MailRecent(ctx context.Context, a API, days, most int) ([]string, error) {
	ids, page := []string{}, ""
	for range mostPages {
		if len(ids) >= most {
			break
		}
		q := url.Values{}
		q.Set("q", fmt.Sprintf("newer_than:%dd -in:drafts -in:chats", max(days, 1)))
		q.Set("maxResults", fmt.Sprint(min(most-len(ids), 500)))
		if page != "" {
			q.Set("pageToken", page)
		}
		var got struct {
			Messages []struct {
				ID string `json:"id"`
			} `json:"messages"`
			Next string `json:"nextPageToken"`
		}
		if err := a.call(ctx, "GET", a.gmail("messages?"+q.Encode()), nil, nil, &got); err != nil {
			return nil, err
		}
		for _, m := range got.Messages {
			if idShape.MatchString(m.ID) && len(ids) < most {
				ids = append(ids, m.ID)
			}
		}
		if page = got.Next; page == "" {
			break
		}
	}
	return ids, nil
}

// MailHead reads one message's head. ok is false for one that is gone, and
// for a draft, a chat, spam and the bin, which are not mail that came or
// went.
func MailHead(ctx context.Context, a API, id string) (m Mail, ok bool, err error) {
	if !idShape.MatchString(id) {
		return Mail{}, false, nil
	}
	got, err := a.message(ctx, id, "?format=metadata&metadataHeaders=From&metadataHeaders=To&metadataHeaders=Subject&metadataHeaders=Date&metadataHeaders=List-Unsubscribe")
	if err != nil || got == nil {
		return Mail{}, false, err
	}
	for _, l := range []string{"DRAFT", "CHAT", "SPAM", "TRASH"} {
		if hasLabel(got.LabelIDs, l) {
			return Mail{}, false, nil
		}
	}
	head := func(name string, most int) string { return clip(oneLine(got.Payload.header(name)), most) }
	m = Mail{ID: got.ID, Thread: got.ThreadID, From: head("From", 300), To: head("To", 600), Subject: head("Subject", 300),
		Snippet: clip(oneLine(html.UnescapeString(got.Snippet)), 300), Labels: got.LabelIDs,
		Bulk: got.Payload.header("List-Unsubscribe") != "", Out: hasLabel(got.LabelIDs, "SENT")}
	// Gmail's own time of arrival, since anyone may write any Date header.
	if got.Arrived > 0 {
		m.Sent = time.UnixMilli(got.Arrived).UTC()
	} else if t, derr := mail.ParseDate(got.Payload.header("Date")); derr == nil {
		m.Sent = t.UTC()
	} else {
		m.Sent = a.now().UTC()
	}
	return m, true, nil
}

// MailText reads the words of one message, up to most characters. ok is
// false when it is gone. Attachments are not read.
func MailText(ctx context.Context, a API, id string, most int) (text string, ok bool, err error) {
	if !idShape.MatchString(id) {
		return "", false, nil
	}
	got, err := a.message(ctx, id, "?format=full")
	if err != nil || got == nil {
		return "", false, err
	}
	return clip(strings.TrimSpace(bodyText(got.Payload)), most), true, nil
}

// message reads one message; nil when there is none.
func (a API) message(ctx context.Context, id, how string) (*gmailMessage, error) {
	var m gmailMessage
	err := a.call(ctx, "GET", a.gmail("messages/"+id+how), nil, nil, &m)
	var e *Error
	if errors.As(err, &e) && e.Status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// Planned is one event as the signal inbox compares it with the last time.
type Planned struct {
	Entry
	// Touched is when the event was last made or changed at Google.
	Touched time.Time
	// By is who arranged it, empty when the person did.
	By string
	// Declined says the person said no to it.
	Declined bool
}

// Ahead returns a calendar's events from one time to another, soonest
// first. through is how far the answer reaches: to, or the start of the
// last event when there were more than most.
func Ahead(ctx context.Context, a API, calendarID string, from, to time.Time, most int) (list []Planned, through time.Time, err error) {
	if err := checkCalendar(calendarID); err != nil {
		return nil, to, err
	}
	page := ""
	for range mostPages {
		q := url.Values{}
		q.Set("singleEvents", "true")
		q.Set("orderBy", "startTime")
		q.Set("timeMin", from.Format(time.RFC3339))
		q.Set("timeMax", to.Format(time.RFC3339))
		q.Set("maxResults", fmt.Sprint(eventsPage))
		if page != "" {
			q.Set("pageToken", page)
		}
		var got struct {
			Items []gEvent `json:"items"`
			Next  string   `json:"nextPageToken"`
		}
		if err := a.call(ctx, "GET", a.events(calendarID, "?"+q.Encode()), nil, nil, &got); err != nil {
			return nil, to, err
		}
		for _, e := range got.Items {
			if p, ok := planned(e, from.Location()); ok {
				list = append(list, p)
			}
		}
		page = got.Next
		if page == "" {
			return list, to, nil
		}
		if len(list) >= most {
			break
		}
	}
	if len(list) > 0 {
		to = list[len(list)-1].Start
	}
	return list, to, nil
}

// EventNow reads one event as it stands. ok is false when it was cancelled
// or is gone.
func EventNow(ctx context.Context, a API, calendarID, id string, zone *time.Location) (Planned, bool, error) {
	if err := checkCalendar(calendarID); err != nil {
		return Planned{}, false, err
	}
	if err := checkEventID(id); err != nil {
		return Planned{}, false, err
	}
	e, err := a.getEvent(ctx, calendarID, id)
	var g *Error
	if errors.As(err, &g) && (g.Status == http.StatusNotFound || g.Status == http.StatusGone) {
		return Planned{}, false, nil
	}
	if err != nil {
		return Planned{}, false, err
	}
	p, ok := planned(e, zone)
	return p, ok, nil
}

// planned reads Google's event. ok is false for one that was cancelled or
// whose time does not read.
func planned(e gEvent, zone *time.Location) (Planned, bool) {
	start, ok1 := e.Start.in(zone)
	end, ok2 := e.End.in(zone)
	if e.Status == "cancelled" || !ok1 || !ok2 {
		return Planned{}, false
	}
	p := Planned{Entry: Entry{ID: e.ID, Title: clip(oneLine(e.Summary), maxTitle), Where: clip(oneLine(e.Location), maxLocation), Start: start, End: end, AllDay: e.Start.Date != ""}}
	if p.Title == "" {
		p.Title = "(no title)"
	}
	for _, s := range []string{e.Created, e.Updated} {
		if t, err := time.Parse(time.RFC3339, s); err == nil && t.After(p.Touched) {
			p.Touched = t
		}
	}
	if !e.Organizer.Self {
		if p.By = clip(oneLine(e.Organizer.Name), 200); p.By == "" {
			p.By = e.Organizer.Email
		}
	}
	for _, g := range e.Attendees {
		p.Declined = p.Declined || g.Self && g.ResponseStatus == "declined"
	}
	return p, true
}

// in is an event's time in a zone: the first moment of the day for a whole
// day.
func (t gTime) in(zone *time.Location) (time.Time, bool) {
	if t.Date != "" {
		d, err := time.ParseInLocation("2006-01-02", t.Date, zone)
		return d, err == nil
	}
	d, err := time.Parse(time.RFC3339, t.DateTime)
	return d.In(zone), err == nil
}
