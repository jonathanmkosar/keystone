package googletest

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"
)

// Mail is a message put into the stand-in's mailbox by a test.
type Mail struct {
	ID, Thread, From, To, Subject, Text string
	Labels                              []string
	Unsubscribe                         bool
	Sent                                time.Time
}

// AddMail puts a message in the mailbox, newest first, as one that just
// came. One whose labels hold SENT is one the person sent.
func (s *Server) AddMail(m Mail) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history++
	if m.To == "" {
		m.To = Email
	}
	if m.Labels == nil {
		m.Labels = []string{"INBOX", "UNREAD"}
	}
	s.messages = append([]message{{id: m.ID, thread: m.Thread, from: m.From, to: m.To, subject: m.Subject, plain: m.Text, labels: m.Labels,
		messageID: "<" + m.ID + "@example.com>", date: m.Sent.Format(time.RFC1123Z), arrived: m.Sent, unsubscribe: m.Unsubscribe, history: s.history}}, s.messages...)
}

// RemoveMail takes a message out of the mailbox, as a person who deleted it
// does. What the history says of it stays.
func (s *Server) RemoveMail(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.messages {
		if s.messages[i].id == id {
			s.messages[i].id = "gone-" + id
			s.messages[i].from = ""
		}
	}
}

// Down makes every call fail until it is called with false.
func (s *Server) Down(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// Forget makes every marker given so far too old.
func (s *Server) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.OldestMarker = 1000 + s.history + 1
	s.history++
}

// Event is an event put into the stand-in's calendar by a test.
type Event struct {
	ID, Title, Where, By string
	Start, End           time.Time
	Changed              time.Time
}

// PutEvent adds an event or changes the one with its id. By is the address
// of who arranged it; empty is the person.
func (s *Server) PutEvent(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	by := map[string]any{"email": Email, "self": true}
	if e.By != "" {
		by = map[string]any{"email": e.By}
	}
	s.n++
	s.events[e.ID] = &event{ID: e.ID, Status: "confirmed", ETag: fmt.Sprintf(`"%d"`, s.n), Summary: e.Title, Location: e.Where, Organizer: by,
		Start: map[string]string{"dateTime": e.Start.Format(time.RFC3339)}, End: map[string]string{"dateTime": e.End.Format(time.RFC3339)},
		Created: e.Changed.UTC().Format(time.RFC3339), Updated: e.Changed.UTC().Format(time.RFC3339)}
}

// CancelEvent cancels an event.
func (s *Server) CancelEvent(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.events[id]; e != nil {
		e.Status = "cancelled"
	}
}

// page says which part of a list one page holds, and puts the next page's
// token in out.
func (s *Server) page(q url.Values, n int, out map[string]any) (from, to int) {
	from, _ = strconv.Atoi(q.Get("pageToken"))
	from = min(max(from, 0), n)
	to = n
	if most, err := strconv.Atoi(q.Get("maxResults")); err == nil && most > 0 {
		to = min(to, from+most)
	}
	if s.Page > 0 {
		to = min(to, from+s.Page)
	}
	if to < n {
		out["nextPageToken"] = strconv.Itoa(to)
	}
	return from, to
}

// sinceMarker answers Gmail's history list. The caller holds the lock.
func (s *Server) sinceMarker(w http.ResponseWriter, q url.Values) {
	marker, _ := strconv.Atoi(q.Get("startHistoryId"))
	if marker < 1000 || marker < s.OldestMarker {
		s.apiError(w, http.StatusNotFound, "Requested entity was not found.")
		return
	}
	var after []message
	for _, m := range s.messages {
		if 1000+m.history > marker {
			after = append(after, m)
		}
	}
	sort.Slice(after, func(i, j int) bool { return after[i].history < after[j].history })
	out := map[string]any{"historyId": fmt.Sprint(1000 + s.history)}
	from, to := s.page(q, len(after), out)
	var list []map[string]any
	for _, m := range after[from:to] {
		one := map[string]any{"message": map[string]any{"id": m.id, "threadId": m.thread, "labelIds": m.labels}}
		// Google may say the same message twice.
		list = append(list, map[string]any{"id": fmt.Sprint(1000 + m.history), "messagesAdded": []any{one, one}})
	}
	if list != nil {
		out["history"] = list
	}
	writeJSON(w, http.StatusOK, out)
}
