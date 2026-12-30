package state

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	isoDay    = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	inCount   = regexp.MustCompile(`\b(?:in|within) (?:the next )?(\d{1,3}|a|an|one|two|three|four|five|six|seven|ten) (day|week|month)s?\b`)
	monthDay  = regexp.MustCompile(`\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.? (\d{1,2})(?:st|nd|rd|th)?\b(?:,? (\d{4}))?`)
	dayMonth  = regexp.MustCompile(`\b(\d{1,2})(?:st|nd|rd|th)? (?:of )?(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?(?:,? (\d{4}))?`)
	weekdayIs = regexp.MustCompile(`\b(next |this |a week (?:from |on )?)?(sunday|monday|tuesday|wednesday|thursday|friday|saturday|sun|mon|tues|tue|wed|thurs|thu|fri|sat)\b`)
	theNth    = regexp.MustCompile(`\bthe (\d{1,2})(?:st|nd|rd|th)\b`)

	months  = map[string]time.Month{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}
	numbers = map[string]int{"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "ten": 10}
)

// DayOf works out the day a message's own words for when mean, such as
// "Friday" or "by the end of next week", from the day they were said on the
// person's calendar. A model is never asked for a date: it gives the words
// (P22-07). ok is false for words it does not know, which stay as they are.
//
// A weekday is the next one after the day it was said, "next Friday" the one
// of the week after, with weeks from Monday. The end of a week is its
// Friday. A date with no year is the next one there is.
func DayOf(words string, said time.Time) (string, bool) {
	w := strings.ToLower(plain(words))
	if w == "" {
		return "", false
	}
	today := time.Date(said.Year(), said.Month(), said.Day(), 0, 0, 0, 0, time.UTC)
	give := func(t time.Time) (string, bool) { return t.Format(day), true }
	// back is how many days ago this week's Monday was.
	back := (int(today.Weekday()) + 6) % 7
	monday := today.AddDate(0, 0, -back)
	has := func(list ...string) bool {
		for _, s := range list {
			if strings.Contains(w, s) {
				return true
			}
		}
		return false
	}

	if m := isoDay.FindString(w); m != "" {
		t, err := time.Parse(day, m)
		return m, err == nil && !t.IsZero()
	}
	date := func(name, d, year string) (string, bool) {
		n, _ := strconv.Atoi(d)
		y := today.Year()
		if year != "" {
			y, _ = strconv.Atoi(year)
		}
		t := time.Date(y, months[name], n, 0, 0, 0, 0, time.UTC)
		if year == "" && t.Before(today) {
			t = time.Date(y+1, months[name], n, 0, 0, 0, 0, time.UTC)
		}
		if t.Day() != n { // February 30
			return "", false
		}
		return give(t)
	}
	if m := monthDay.FindStringSubmatch(w); m != nil {
		return date(m[1], m[2], m[3])
	}
	if m := dayMonth.FindStringSubmatch(w); m != nil {
		return date(m[2], m[1], m[3])
	}
	switch {
	case has("day after tomorrow"):
		return give(today.AddDate(0, 0, 2))
	case has("tomorrow"):
		return give(today.AddDate(0, 0, 1))
	case has("today", "tonight", "this morning", "this afternoon", "this evening", "end of day", "end of the day", "eod"):
		return give(today)
	}
	if m := inCount.FindStringSubmatch(w); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			n = numbers[m[1]]
		}
		switch m[2] {
		case "day":
			return give(today.AddDate(0, 0, n))
		case "week":
			return give(today.AddDate(0, 0, 7*n))
		}
		return give(addMonths(today, n))
	}
	if m := weekdayIs.FindStringSubmatch(w); m != nil {
		var want time.Weekday
		for d := time.Sunday; d <= time.Saturday; d++ {
			if strings.HasPrefix(strings.ToLower(d.String()), m[2][:3]) {
				want = d
			}
		}
		if strings.HasPrefix(m[1], "next") {
			return give(monday.AddDate(0, 0, 7+(int(want)+6)%7))
		}
		ahead := (int(want) - int(today.Weekday()) + 7) % 7
		if ahead == 0 && m[1] != "this " {
			ahead = 7
		}
		if strings.HasPrefix(m[1], "a week") {
			ahead += 7
		}
		return give(today.AddDate(0, 0, ahead))
	}
	switch {
	case has("next week"):
		return give(monday.AddDate(0, 0, 11))
	case has("weekend"):
		return give(monday.AddDate(0, 0, 6))
	case has("this week", "end of week", "end of the week", "eow"):
		if back > 4 { // said on a weekend: the week that is coming
			return give(monday.AddDate(0, 0, 11))
		}
		return give(monday.AddDate(0, 0, 4))
	case has("next month"):
		return give(time.Date(today.Year(), today.Month()+2, 0, 0, 0, 0, 0, time.UTC))
	case has("this month", "end of month", "end of the month", "month end", "month's end", "eom"):
		return give(time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC))
	case has("end of the year", "end of year", "this year", "year end"):
		return give(time.Date(today.Year(), 12, 31, 0, 0, 0, 0, time.UTC))
	}
	if m := theNth.FindStringSubmatch(w); m != nil {
		n, _ := strconv.Atoi(m[1])
		for i := range 3 {
			t := time.Date(today.Year(), today.Month()+time.Month(i), n, 0, 0, 0, 0, time.UTC)
			if t.Day() == n && !t.Before(today) {
				return give(t)
			}
		}
	}
	return "", false
}

// addMonths is the same day n months on, or that month's last day.
func addMonths(t time.Time, n int) time.Time {
	to := t.AddDate(0, n, 0)
	if to.Day() != t.Day() {
		to = to.AddDate(0, 0, -to.Day())
	}
	return to
}
