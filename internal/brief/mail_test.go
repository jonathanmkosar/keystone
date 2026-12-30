package brief

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"keystone/internal/notify"
	"keystone/internal/seam"
	"keystone/internal/signals"
	"keystone/internal/state"
	"keystone/internal/tenant"
	"keystone/settings"
)

// Every person, address and message in these tests is invented.

// came puts a sorted message or calendar change in the inbox.
func (g *rig) came(id int, source, who, subject, stands, line string) string {
	g.t.Helper()
	db, err := g.s.Watch()
	if err != nil {
		g.t.Fatal(err)
	}
	kind := signals.MailIn
	if source == signals.Calendar {
		kind = signals.EventChanged
	}
	g.now = g.now.Add(time.Second)
	when := g.now.UTC().Format(stamp)
	if _, err := db.Exec(`INSERT INTO signals(id, source, ref, kind, thread, who, subject, at, seen_at, state, line) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, source, fmt.Sprintf("m%d", id), kind, fmt.Sprintf("t%d", id), who, subject, when, when, stands, line); err != nil {
		g.t.Fatal(err)
	}
	return fmt.Sprint(id)
}

const dana, robin = "Dana Fields <dana@fields.example>", "Robin Vale <robin@vale.example>"

// asks gives the keeper a model that says one thing.
func (g *rig) asks(say *string, asked *[]string) {
	reg, _ := settings.Registry()
	c, err := ReadConfig(func(key string) (string, bool) { s, ok := settings.Lookup(reg, key); return s.Default, ok })
	if err != nil {
		g.t.Fatal(err)
	}
	g.k.o.Config = c
	g.k.Bind(func(_ context.Context, _ *tenant.Store, req seam.Request) (seam.Response, error) {
		*asked = append(*asked, seam.Text(req.Messages[0]))
		if *say == "" {
			return seam.Response{}, errors.New("no model")
		}
		return seam.Response{Message: seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: *say}}}}, nil
	}, nil)
}

func TestAModelPutsTheBriefInOrderAheadOfItsTime(t *testing.T) {
	g := newRig(t)
	g.events = nil
	g.now = g.now.Add(-55 * time.Minute) // six o'clock
	g.promise("send the lease", "2026-12-02", true)
	g.came(1, signals.Gmail, dana, "The form", signals.Brief, "Dana needs the form by Friday.")
	g.came(2, signals.Gmail, robin, "Boat", signals.Today, "Robin asks about the boat, 40 dollars.")
	g.came(3, signals.Gmail, robin, "Tides", signals.Brief, "Robin sent the tides.")
	say, asked := "", []string{}
	g.asks(&say, &asked)
	g.k.Sweep(ctx)
	if len(asked) != 0 {
		t.Fatal("a model was asked too early")
	}
	g.now = g.now.Add(20 * time.Minute)
	g.k.Sweep(ctx)
	g.k.Sweep(ctx)
	if len(asked) != 1 {
		t.Fatalf("a silent model was asked %d times at once", len(asked))
	}
	for _, want := range []string{"Today is Wednesday, December 2, 2026.", "1. (due, 2026-12-02) Send the lease", "2. (came in) Robin asks about the boat, 40 dollars.", "4. (came in) Dana needs"} {
		if !strings.Contains(asked[0], want) {
			t.Errorf("%q is not in what it was shown:\n%s", want, asked[0])
		}
	}
	// It puts the form first, leaves the tides and the lease out, and makes
	// up a price for the boat.
	say = `{"items": [{"n": 4, "line": "Dana needs the form."}, {"n": 2, "line": "Robin wants 400 dollars."}]}`
	g.now = g.now.Add(10 * time.Minute)
	g.k.Sweep(ctx)
	if has, _ := written(ctx, g.s, "2026-12-02"); has {
		t.Fatal("the brief was written before its time")
	}
	g.now = g.now.Add(time.Hour)
	g.k.Sweep(ctx)
	same(t, g.today(), "due 2026-12-02 Send the lease", "news  Dana needs the form.", "news  Robin asks about the boat, 40 dollars.", "(news  Robin sent the tides.)")
	b, _, _ := Read(ctx, g.s, "2026-12-02")
	if !b.ByModel || b.Items[1].Link != "https://mail.google.com/mail/#all/m1" || strings.Join(b.Items[1].Can, " ") != "thread sender" {
		t.Errorf("the brief is %+v", b)
	}
	// Told once: tomorrow's brief has none of it.
	g.now = g.now.AddDate(0, 0, 1)
	g.k.Sweep(ctx)
	same(t, g.today(), "overdue 2026-12-02 Send the lease")
}

// TestWhatIsDueKeepsItsRoom: a model that is talked into putting mail first
// does not push out what the person confirmed (P22-15).
func TestWhatIsDueKeepsItsRoom(t *testing.T) {
	g := newRig(t)
	g.events = nil
	g.set("brief.max_items", "2")
	g.now = g.now.Add(-20 * time.Minute)
	g.promise("send the lease", "2026-12-02", true)
	g.promise("read this first", "2026-12-02", false)
	g.came(1, signals.Gmail, dana, "One", signals.Brief, "Dana one.")
	g.came(2, signals.Gmail, robin, "Two", signals.Brief, "Robin two.")
	say, asked := `{"items": [{"n": 3, "line": ""}, {"n": 4, "line": ""}]}`, []string{}
	g.asks(&say, &asked)
	g.k.Sweep(ctx)
	g.now = g.now.Add(time.Hour)
	g.k.Sweep(ctx)
	got := "\n" + strings.Join(g.today(), "\n") // two that are due the same day stand in either order
	if len(asked) != 1 || !strings.Contains(got, "\ndue 2026-12-02 Send the lease") || !strings.Contains(got, "(due 2026-12-02 Read this first)") {
		t.Errorf("asked %d times, the brief is\n%s", len(asked), got)
	}
}

func TestABriefComesWithNoModelAndABadOrderIsNotUsed(t *testing.T) {
	ask := []line{{kind: KindDue, ref: "a", words: "One"}, {kind: KindNews, ref: "1", words: "Two"}}
	for _, bad := range []string{"no", `{"items": []}`, `{"items": [{"n": 3}]}`, `{"items": [{"n": 1}, {"n": 1}]}`, `{"items": "all"}`} {
		var p plan
		if p.read(bad, ask) == nil || p.ready {
			t.Errorf("%q was taken as an order", bad)
		}
	}
	g := newRig(t)
	g.events = nil
	g.came(1, signals.Gmail, dana, "The form", signals.Brief, "Dana needs the form.")
	g.came(2, signals.Gmail, robin, "Boat", signals.Brief, "Robin asks about the boat.")
	say, asked := "", []string{}
	g.asks(&say, &asked)
	g.now = g.now.Add(10 * time.Minute)
	g.k.Sweep(ctx)
	same(t, g.today(), "news  Robin asks about the boat.", "news  Dana needs the form.")
	if b, _, _ := Read(ctx, g.s, "2026-12-02"); b.ByModel {
		t.Error("code's own order is called a model's")
	}
}

func TestWhatIsTurnedDownStaysOut(t *testing.T) {
	g := newRig(t)
	g.events = nil
	tap := func(ref, tap, what string) {
		t.Helper()
		g.call("POST", "brief/tap", fmt.Sprintf(`{"day":%q,"kind":"news","ref":%q,"tap":%q,"what":%q}`, g.now.Format(day), ref, tap, what), 200, nil)
	}
	stopped := func() string {
		list, err := StoppedList(ctx, g.s)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, x := range list {
			out += fmt.Sprintf("%s/%s: %s %v;", x.Kind, x.Ref, x.Line, x.ByItself)
		}
		return out
	}
	one := g.came(1, signals.Gmail, dana, "The form", signals.Brief, "Dana needs the form.")
	g.call("POST", "brief", "", 200, nil)
	tap(one, TapStopped, "")
	if got := stopped(); got != "thread/t1: Mail about: The form false;" {
		t.Errorf("stopped: %s", got)
	}
	tap(one, TapStopped, "sender")
	if got := stopped(); got != "sender/dana@fields.example: What Dana Fields sends false;" {
		t.Errorf("stopped: %s", got)
	}
	tap(one, TapUndo, "")
	if got := stopped(); got != "" {
		t.Errorf("after undo: %s", got)
	}

	// Three of Robin's dismissed: the next brief says it left them out.
	for i := 2; i <= 4; i++ {
		g.now = g.now.AddDate(0, 0, 1)
		ref := g.came(i, signals.Gmail, robin, "Boat", signals.Brief, "Robin wrote.")
		g.call("POST", "brief", "", 200, nil)
		tap(ref, TapDismissed, "")
	}
	if got := stopped(); got != "sender/robin@vale.example: What Robin Vale sends true;" {
		t.Errorf("after three dismissals: %s", got)
	}
	g.now = g.now.AddDate(0, 0, 1)
	g.came(5, signals.Gmail, robin, "Boat", signals.Brief, "Robin wrote.")
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today(), "note  What Robin Vale sends is no longer in your brief")
	g.now = g.now.AddDate(0, 0, 1)
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today())

	// A whole kind.
	ask := g.promise("book the slip", "", false)
	g.call("POST", "brief", "", 200, nil)
	g.call("POST", "brief/tap", fmt.Sprintf(`{"day":%q,"kind":"ask","ref":%q,"tap":"stopped","what":"kind"}`, g.now.Format(day), ask.ID), 200, nil)
	g.promise("mend the net", "", false)
	g.now = g.now.AddDate(0, 0, 1)
	g.call("POST", "brief", "", 200, nil)
	same(t, g.today())
	if it, _ := state.Get(ctx, g.s, ask.ID); it.Status != state.Open {
		t.Error("stopping the questions dropped the promise")
	}
}

func TestWhatWasLeftOutCanBeCalledFor(t *testing.T) {
	g := newRig(t)
	g.events = nil
	g.came(1, signals.Gmail, dana, "The form", signals.Filed, "")
	g.came(2, signals.Gmail, robin, "Boat", signals.New, "")
	g.came(3, signals.Gmail, robin, "Tides", signals.Brief, "Robin sent the tides.")
	g.call("POST", "brief", "", 200, nil)
	var left LeftReply
	g.call("GET", "brief/left", "", 200, &left)
	if len(left.Left) != 2 || left.Left[0].Subject != "Boat" || !left.Left[0].Unsorted || left.Left[1].Who != "Dana Fields" || left.Left[1].Unsorted {
		t.Fatalf("left out: %+v", left)
	}
	var r Reply
	g.call("POST", "brief/left/1/want", "", 200, &r)
	same(t, g.today(), "news  Robin sent the tides.", "news  Dana Fields wrote: The form")
	if r.Unsorted != 1 {
		t.Errorf("%d wait to be sorted", r.Unsorted)
	}
	g.call("POST", "brief/left/99/want", "", 404, nil)
	db, _ := g.s.Watch()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM signal_wanted WHERE sender = 'dana@fields.example'").Scan(&n); err != nil || n != 1 {
		t.Errorf("the sender is kept %d times (%v)", n, err)
	}
}

func TestSomethingForTodayIsAddedAndRingsAtMostSoOften(t *testing.T) {
	g := newRig(t)
	g.events = nil
	g.promise("send the lease", "2026-12-02", true)
	g.now = g.now.Add(10 * time.Minute)
	g.k.Sweep(ctx)
	g.rang = nil
	g.came(1, signals.Gmail, dana, "Rain", signals.Brief, "Dana says it rains.")
	g.k.Sweep(ctx)
	if len(g.today()) != 1 || len(g.rang) != 0 {
		t.Error("something for tomorrow's brief was told today")
	}
	for i := 2; i <= 6; i++ {
		g.came(i, signals.Gmail, robin, "Boat", signals.Today, "Robin needs the boat.")
		g.now = g.now.Add(time.Minute)
		g.k.Sweep(ctx)
	}
	if len(g.rang) != 3 || g.rang[0].Kind != notify.KindToday || g.rang[0].Asked {
		t.Errorf("the notices are %+v", g.rang)
	}
	if n := len(g.today()); n != 7 {
		t.Errorf("the brief has %d lines", n)
	}
}

func TestALineOpensAChatOfItsOwn(t *testing.T) {
	g := newRig(t)
	g.events = nil
	it := g.promise("send the lease", "2026-12-02", true)
	ref := g.came(1, signals.Gmail, dana, "The form", signals.Brief, "Dana needs the form.")
	g.call("POST", "brief", "", 200, nil)
	var got []string
	g.k.Bind(nil, func(_ context.Context, _ *tenant.Store, title, words, outside string, sensitive bool) (string, error) {
		got = append(got, fmt.Sprintf("%s|%s|%v|%v", title, words, outside != "", sensitive))
		return "chat9", nil
	})
	g.k.o.Letter = func(_ context.Context, _ *tenant.Store, id string) (string, error) {
		return "Hello,\nplease send " + id, nil
	}
	var r AskReply
	g.call("POST", "brief/ask", `{"day":"2026-12-02","kind":"news","ref":"`+ref+`"}`, 201, &r)
	g.call("POST", "brief/ask", `{"day":"2026-12-02","kind":"due","ref":"`+it.ID+`"}`, 201, nil)
	g.call("POST", "brief/ask", `{"day":"2026-12-02","kind":"due","ref":"none"}`, 404, nil)
	want := []string{"Dana needs the form.|From your brief of Wednesday, December 2: Dana needs the form.\n\nThe message:\n\n> Hello,\n> please send m1|true|true",
		"Send the lease|From your brief of Wednesday, December 2: Send the lease|false|false"}
	if r.ChatID != "chat9" || strings.Join(got, "\n---\n") != strings.Join(want, "\n---\n") {
		t.Errorf("opened %q", got)
	}
}

func TestThePersonJudgesTheirOwnMail(t *testing.T) {
	g := newRig(t)
	db, err := g.s.Watch()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 60; i++ {
		stands, said := signals.Filed, "file"
		if i%5 == 0 {
			stands, said = signals.Brief, "brief"
		}
		g.came(i, signals.Gmail, dana, "Letter", stands, "")
		if _, err := db.Exec("UPDATE signals SET said = ? WHERE id = ?", said, i); err != nil {
			t.Fatal(err)
		}
	}
	g.came(61, signals.Gmail, dana, "Not sorted", signals.New, "")
	var r CheckReply
	r = CheckReply{} // a field left out of an answer would keep its old value
	g.call("GET", "brief/check", "", 200, &r)
	if len(r.Messages) != 50 || r.Messages[0].ID != 60 || r.Needed != 50 || r.Passes {
		t.Fatalf("%d messages, the first is %+v", len(r.Messages), r.Messages[0])
	}
	// The newest fifty hold ten in the brief and forty left out.
	for _, m := range append([]CheckItem{}, r.Messages...) {
		r = CheckReply{}
		g.call("POST", fmt.Sprintf("brief/check/%d", m.ID), fmt.Sprintf(`{"verdict":%q}`, m.Said), 200, &r)
	}
	if r.Marked != 50 || r.Right != 50 || r.Belongs != 10 || r.Noise != 40 || !r.Passes || len(r.Messages) != 50 {
		t.Errorf("all right adds up to %+v", r.Marks)
	}
	r = CheckReply{}
	g.call("POST", "brief/check/59", `{"verdict":"today"}`, 200, &r)
	if r.Right != 49 || r.Filed != 1 || r.Belongs != 11 || r.Passes {
		t.Errorf("one of eleven left out adds up to %+v, passes %v", r.Marks, r.Passes)
	}
	r = CheckReply{}
	g.call("POST", "brief/check/59", `{"verdict":""}`, 200, &r)
	if r.Marked != 49 || r.Passes || r.Messages[0].ID != 59 || r.Messages[0].Mark != "" {
		t.Errorf("a mark taken back leaves %+v", r.Marks)
	}
	g.call("POST", "brief/check/59", `{"verdict":"maybe"}`, 400, nil)
	g.call("POST", "brief/check/61", `{"verdict":"file"}`, 404, nil)
	// Should have been here is a mark too.
	g.call("POST", "brief/left/59/want", "", 200, nil)
	r = CheckReply{}
	g.call("GET", "brief/check", "", 200, &r)
	if r.Marked != 50 || r.Filed != 1 || r.Use.Wanted != 1 {
		t.Errorf("after one was called for: %+v, %+v", r.Marks, r.Use)
	}
	r = CheckReply{}
	g.call("DELETE", "brief/check", "", 200, &r)
	if r.Marked != 0 || r.Messages[0].Mark != "" {
		t.Errorf("after starting again: %+v", r.Marks)
	}
}
