package signals

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"keystone/internal/google"
	"keystone/internal/tenant"
)

// askMail writes down the messages that came or went since the marker. The
// first time, and when Google no longer keeps the marker, the last days are
// read instead: what is written down already is not written twice.
//
// The new marker is taken before the reading and kept after it, so a stop
// halfway loses nothing: the same messages are asked for again.
func (k *Keeper) askMail(ctx context.Context, _ *tenant.Store, db *sql.DB, p Person, a google.API, r *source) (int, error) {
	var ids []string
	next, days := "", p.FirstDays
	if r.marker != "" {
		got, to, old, err := google.MailSince(ctx, a, r.marker)
		if err != nil {
			return 0, err
		}
		ids, next = got, to
		if old {
			next, days = "", p.CatchUpDays
		}
	}
	if next == "" {
		marker, err := google.MailMarker(ctx, a)
		if err != nil {
			return 0, err
		}
		next = marker
		if p.FirstMost > 0 {
			if ids, err = google.MailRecent(ctx, a, days, p.FirstMost); err != nil {
				return 0, err
			}
			slices.Reverse(ids) // the oldest first, as a history gives them
		}
	}
	n := 0
	for _, id := range ids {
		var has bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM signals WHERE source = ? AND ref = ?)", Gmail, id).Scan(&has); err != nil {
			return n, err
		}
		if has {
			continue
		}
		m, ok, err := google.MailHead(ctx, a, id)
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		g := Signal{Source: Gmail, Ref: m.ID, Kind: MailIn, Thread: m.Thread, Who: m.From, Towards: m.To, Subject: m.Subject, Snippet: m.Snippet, Labels: m.Labels, Bulk: m.Bulk, At: m.Sent}
		if m.Out {
			g.Kind = MailOut
		}
		one, err := put(ctx, db, g, k.o.Now())
		if err != nil {
			return n, err
		}
		n += one
	}
	r.marker = next
	return n, nil
}

// kept is an event as the calendar was last read.
type kept struct {
	title, place, who string
	start, end        time.Time
	allDay            bool
}

func (e kept) when(zone *time.Location) string {
	if e.allDay {
		return e.start.In(zone).Format("Monday, January 2")
	}
	return e.start.In(zone).Format("Monday, January 2 at 15:04")
}

// askCalendar compares each calendar with how it was last read: Google's own
// list of changes does not say what an event was before, and whether it
// works under the permission Keystone asks for is not certain
// (decision 1112).
func (k *Keeper) askCalendar(ctx context.Context, _ *tenant.Store, db *sql.DB, p Person, a google.API, r *source) (int, error) {
	n := 0
	for _, cal := range p.Calendars {
		got, err := k.compare(ctx, db, p, a, *r, cal)
		if err != nil {
			return n, err
		}
		n += got
	}
	r.marker = "read"
	return n, nil
}

func (k *Keeper) compare(ctx context.Context, db *sql.DB, p Person, a google.API, r source, cal string) (int, error) {
	now := k.o.Now().In(p.Zone)
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, p.Zone)
	list, through, err := google.Ahead(ctx, a, cal, from, from.AddDate(0, 0, p.CalendarAhead), mostEvents)
	if err != nil {
		return 0, err
	}
	was, err := keptEvents(ctx, db, cal)
	if err != nil {
		return 0, err
	}
	// What is on a calendar read for the first time is not news. The same
	// goes for an event that only came near enough to be read.
	first := r.marker == "" || !anyRead(was, r, cal)
	var out []Signal
	told := map[string]bool{}
	tell := func(kind string, id string, e kept, stamped time.Time, words string) {
		about := Series(id)
		if told[kind+about] {
			return // one line for a repeated event, not one for each time
		}
		told[kind+about] = true
		out = append(out, Signal{Source: Calendar, Ref: strings.Join([]string{kind, id, at(stamped)}, "@"), Kind: kind, Thread: about, Who: e.who,
			Subject: e.title, Snippet: words, At: now, Starts: e.start})
	}
	keep, drop := map[string]kept{}, []string{}
	look := func(e google.Planned) {
		if e.Declined {
			if _, ok := was[e.ID]; ok {
				drop = append(drop, e.ID)
			}
			return
		}
		is := kept{title: e.Title, place: e.Where, who: e.By, start: e.Start, end: e.End, allDay: e.AllDay}
		old, ok := was[e.ID]
		switch {
		case !ok:
			if !first && !e.Touched.Before(r.asked.Add(-10*time.Minute)) {
				tell(EventNew, e.ID, is, e.Touched, "New: "+is.when(p.Zone)+where(is.place))
			}
		case !old.start.Equal(is.start) || !old.end.Equal(is.end) || old.allDay != is.allDay:
			tell(EventChanged, e.ID, is, e.Touched, "Now "+is.when(p.Zone)+where(is.place)+". It was "+old.when(p.Zone)+".")
		case old.place != is.place && is.place != "":
			tell(EventChanged, e.ID, is, e.Touched, "Now at "+is.place+", "+is.when(p.Zone)+".")
		case old.title != is.title || old.place != is.place || old.who != is.who: // kept, and no news
		default:
			return
		}
		keep[e.ID] = is
	}
	seen := map[string]bool{}
	for _, e := range list {
		seen[e.ID] = true
		look(e)
	}
	for id, e := range was {
		switch {
		case seen[id]:
		case !e.end.After(now):
			drop = append(drop, id) // over
		case e.start.Before(through):
			// Not where it was: cancelled, or moved further ahead than is read.
			is, there, err := google.EventNow(ctx, a, cal, id, p.Zone)
			if err != nil {
				return 0, err
			}
			if there {
				look(is)
				continue
			}
			tell(EventCancelled, id, e, e.start, "Cancelled. It was "+e.when(p.Zone)+".")
			drop = append(drop, id)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for _, g := range out {
		one, err := put(ctx, tx, g, now)
		if err != nil {
			return 0, err
		}
		n += one
	}
	for id, e := range keep {
		if _, err := tx.ExecContext(ctx, `INSERT INTO signal_events(calendar, id, title, place, starts_at, ends_at, all_day, who) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(calendar, id) DO UPDATE SET title = excluded.title, place = excluded.place, starts_at = excluded.starts_at, ends_at = excluded.ends_at,
				all_day = excluded.all_day, who = excluded.who`, cal, id, e.title, e.place, at(e.start), at(e.end), e.allDay, e.who); err != nil {
			return 0, err
		}
	}
	for _, id := range drop {
		if _, err := tx.ExecContext(ctx, "DELETE FROM signal_events WHERE calendar = ? AND id = ?", cal, id); err != nil {
			return 0, err
		}
	}
	return n, tx.Commit()
}

// anyRead says whether a calendar was read before. The main one was if the
// source was; one the person added since has no event kept yet, and its
// first reading is not news either.
func anyRead(was map[string]kept, r source, cal string) bool {
	return cal == "" && r.marker != "" || len(was) > 0
}

func where(place string) string {
	if place == "" {
		return ""
	}
	return ", " + place
}

func keptEvents(ctx context.Context, db *sql.DB, cal string) (map[string]kept, error) {
	rows, err := db.QueryContext(ctx, "SELECT id, title, place, starts_at, ends_at, all_day, who FROM signal_events WHERE calendar = ?", cal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]kept{}
	for rows.Next() {
		var id, start, end string
		var e kept
		if err := rows.Scan(&id, &e.title, &e.place, &start, &end, &e.allDay, &e.who); err != nil {
			return nil, err
		}
		e.start, _ = time.Parse(stamp, start)
		e.end, _ = time.Parse(stamp, end)
		out[id] = e
	}
	return out, rows.Err()
}

// Series is the event a repeated one is an instance of: Google writes an
// instance's id as the event's own, an underscore and its time.
func Series(id string) string {
	if base, at, ok := strings.Cut(id, "_"); ok && len(at) >= 8 && strings.Trim(at[:8], "0123456789") == "" {
		return base
	}
	return id
}
