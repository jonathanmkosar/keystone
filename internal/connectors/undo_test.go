package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"keystone/internal/google/googletest"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/undo"
)

// Each change to the calendar, and a draft, is taken back through the
// person's own connector. One that Google says changed since is left.
func TestWhatAnAgentDidAtGoogleIsTakenBack(t *testing.T) {
	stand := googletest.New()
	o := googleOptions(t, stand)
	g := signedIn(t, stand, o)
	pool := NewPool(o, t.Logf)
	defer pool.Close()
	g.with(g.one, func(s *tenant.Store) {
		_, run := pool.ForCall(bg(), s, "", nil, nil)
		do := func(name, args string) (undo.Note, string) {
			t.Helper()
			ctx, noted := undo.Listen(bg())
			text, err := run[name].Run(ctx, tools.Input{Store: s, Args: json.RawMessage(args)})
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			n, ok := noted()
			if !ok || n.Did == "" || n.Says == "" {
				t.Fatalf("%s says it did %+v", name, n)
			}
			return n, text
		}
		back := func(n undo.Note) error {
			raw, _ := json.Marshal(n.Data)
			_, err := pool.Undo()[n.Kind](context.Background(), s, raw)
			return err
		}
		get := func(id string) (string, error) {
			return run["calendar_get_event"].Run(bg(), tools.Input{Store: s, Args: json.RawMessage(`{"event_id":"` + id + `"}`)})
		}
		idOf := func(text string) string {
			_, id, _ := strings.Cut(text, "Its id is ")
			return strings.TrimSuffix(strings.TrimSpace(strings.SplitN(id, " ", 2)[0]), ".")
		}
		var no undo.Refused

		added, text := do("calendar_create_event", `{"title":"Haul out","start":"2027-01-04","end":"2027-01-04","location":"Slip 4"}`)
		id := idOf(text)
		if err := back(added); err != nil {
			t.Fatal(err)
		}
		if _, err := get(id); err == nil {
			t.Error("an event taken back is still there")
		}
		if err := back(added); !errors.As(err, &no) {
			t.Errorf("an event that is gone gives %v", err)
		}

		first, text := do("calendar_create_event", `{"title":"Haul out","start":"2027-01-04","end":"2027-01-04","location":"Slip 4"}`)
		id = idOf(text)
		was, _ := get(id)
		moved, _ := do("calendar_update_event", `{"event_id":"`+id+`","title":"Haul out","new_title":"Launch","start":"2027-01-05T09:00:00-06:00","end":"2027-01-05T10:00:00-06:00","location":""}`)
		if err := back(first); !errors.As(err, &no) || !strings.Contains(no.Why, "changed since") {
			t.Errorf("an event that was changed since it was added gives %v", err)
		}
		if err := back(moved); err != nil {
			t.Fatal(err)
		}
		if now, err := get(id); err != nil || now != was {
			t.Errorf("a change taken back leaves\n%s\nwant\n%s (%v)", now, was, err)
		}
		if err := back(moved); !errors.As(err, &no) {
			t.Errorf("a change taken back twice gives %v", err)
		}
		deleted, _ := do("calendar_delete_event", `{"event_id":"`+id+`","title":"Haul out"}`)
		if err := back(deleted); err != nil {
			t.Fatal(err)
		}
		if now, err := get(id); err != nil || now != was {
			t.Errorf("a deleted event taken back is\n%s (%v)", now, err)
		}

		guests, _ := do("calendar_create_event", `{"title":"Tea","start":"2027-01-04","end":"2027-01-04","guests":["guest.one@example.com"]}`)
		if !strings.Contains(guests.Says, "Google tells its guests") || !guests.Tells || added.Tells {
			t.Errorf("an event with guests says %q", guests.Says)
		}
		if err := back(guests); err != nil {
			t.Fatal(err)
		}
		if ch := stand.Changes(); ch[len(ch)-1].Method != "DELETE" || ch[len(ch)-1].SendUpdates != "all" {
			t.Errorf("its guests were not told: %+v", ch[len(ch)-1])
		}

		draft, _ := do("gmail_draft", `{"to":["guest.one@example.com"],"subject":"Tides","body":"High at nine."}`)
		if err := back(draft); err != nil || len(stand.Drafts()) != 0 {
			t.Errorf("a draft taken back gives %v and leaves %d", err, len(stand.Drafts()))
		}
		if sent, _ := do("gmail_send", `{"to":["guest.one@example.com"],"subject":"Tides","body":"High at nine."}`); sent.Kind != "" {
			t.Errorf("a sent email says it can be taken back: %+v", sent)
		}
	})
}
