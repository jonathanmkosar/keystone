package connectors

import (
	"strings"
	"testing"
	"time"

	"keystone/internal/google/googletest"
	"keystone/internal/tenant"
)

// TestTheAgendaIsThePersonsOwnCalendar reads the stand-in Google's events
// as the morning brief does (P22-09), and nothing for who has no calendar.
func TestTheAgendaIsThePersonsOwnCalendar(t *testing.T) {
	stand := googletest.New()
	o := googleOptions(t, stand)
	g := signedIn(t, stand, o)
	zone := time.FixedZone("", -6*3600)
	from := time.Date(2026, 11, 27, 0, 0, 0, 0, zone)
	g.with(g.one, func(s *tenant.Store) {
		list, connected, err := o.Agenda(bg(), s, from, from.AddDate(0, 0, 2))
		if err != nil || !connected || len(list) != 2 {
			t.Fatalf("the agenda is %+v, connected %v (%v)", list, connected, err)
		}
		if d := list[0]; d.ID != "e1dentist" || d.Title != "Dentist" || d.Where != "Harbour Street clinic" || d.AllDay || d.Start.Format("15:04") != "10:00" {
			t.Errorf("the first is %+v", d)
		}
		if d := list[1]; !d.AllDay || !d.Start.Equal(from.AddDate(0, 0, 1)) {
			t.Errorf("the second is %+v", d)
		}
		// Switched off, it is asked nothing.
		before := len(stand.Calls())
		if _, err := s.DB().Exec("UPDATE connectors SET enabled = 0 WHERE name = 'calendar'"); err != nil {
			t.Fatal(err)
		}
		if _, connected, err := o.Agenda(bg(), s, from, from.AddDate(0, 0, 2)); connected || err != nil || len(stand.Calls()) != before {
			t.Errorf("switched off it was read: %v, %v", connected, err)
		}
		if _, err := s.DB().Exec("UPDATE connectors SET enabled = 1 WHERE name = 'calendar'"); err != nil {
			t.Fatal(err)
		}
		// A sign-in that is gone is an error with no token in it.
		if err := s.Secrets().Delete(GoogleSecret); err != nil {
			t.Fatal(err)
		}
		if _, connected, err := o.Agenda(bg(), s, from, from.AddDate(0, 0, 2)); !connected || err == nil || strings.Contains(err.Error(), "invented-") {
			t.Errorf("with no sign-in it gave %v, %v", connected, err)
		}
	})
	g.with(g.two, func(s *tenant.Store) {
		if list, connected, err := o.Agenda(bg(), s, from, from.AddDate(0, 0, 2)); connected || err != nil || len(list) != 0 {
			t.Errorf("a person with no calendar got %+v, %v, %v", list, connected, err)
		}
	})
}
