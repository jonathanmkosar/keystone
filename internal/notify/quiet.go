package notify

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Quiet is a person's quiet hours: from Start to End, each minutes after
// midnight in their time zone. When End is before Start the hours run over
// midnight. The zero Quiet, and one whose ends are equal, has none.
type Quiet struct {
	Start, End int
	Zone       *time.Location
}

var quietShape = regexp.MustCompile(`^\s*(\d{1,2}):(\d{2})\s*(?:-|–|to)\s*(\d{1,2}):(\d{2})\s*$`)

// ParseQuiet reads notify.quiet_hours, such as 21:00-07:00. Empty, or a
// value that does not read as two times of day, is no quiet hours: ok is
// false for the second, so the caller can say so.
func ParseQuiet(value string, zone *time.Location) (q Quiet, ok bool) {
	if zone == nil {
		zone = time.Local
	}
	q.Zone = zone
	if strings.TrimSpace(value) == "" {
		return q, true
	}
	m := quietShape.FindStringSubmatch(value)
	if m == nil {
		return q, false
	}
	at := func(h, mm string) (int, bool) {
		hi, _ := strconv.Atoi(h)
		mi, _ := strconv.Atoi(mm)
		if hi > 23 || mi > 59 {
			return 0, false
		}
		return hi*60 + mi, true
	}
	s, ok1 := at(m[1], m[2])
	e, ok2 := at(m[3], m[4])
	if !ok1 || !ok2 {
		return Quiet{Zone: zone}, false
	}
	q.Start, q.End = s, e
	return q, true
}

// None reports that there are no quiet hours.
func (q Quiet) None() bool { return q.Start == q.End }

// In reports whether t falls in the quiet hours.
func (q Quiet) In(t time.Time) bool {
	if q.None() {
		return false
	}
	lt := t.In(q.Zone)
	m := lt.Hour()*60 + lt.Minute()
	if q.Start < q.End {
		return m >= q.Start && m < q.End
	}
	return m >= q.Start || m < q.End
}

// Ends returns when the quiet hours t falls in end: the next End after t.
func (q Quiet) Ends(t time.Time) time.Time {
	lt := t.In(q.Zone)
	end := time.Date(lt.Year(), lt.Month(), lt.Day(), q.End/60, q.End%60, 0, 0, q.Zone)
	if !end.After(lt) {
		end = time.Date(lt.Year(), lt.Month(), lt.Day()+1, q.End/60, q.End%60, 0, 0, q.Zone)
	}
	return end
}
