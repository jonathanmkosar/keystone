package suggestions

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Every name and title here is invented.

var (
	// A Wednesday morning in Winnipeg.
	winnipeg = mustZone("America/Winnipeg")
	now      = time.Date(2026, 12, 2, 9, 30, 0, 0, winnipeg)
	shipped  = Limits{Max: 4, ContinueWithin: 24 * time.Hour, LabelChars: 28}
)

func mustZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return zone
}

func labels(list []Suggestion) string {
	var out []string
	for _, s := range list {
		out = append(out, s.Label)
	}
	return strings.Join(out, " | ")
}

// With nothing kept and nothing set up there is nothing to offer, and the
// list is empty, never nil, so it is written as [].
func TestNothingToOfferIsAnEmptyList(t *testing.T) {
	got := Pick(Facts{Now: now, Zone: winnipeg}, shipped)
	if got == nil || len(got) != 0 {
		t.Errorf("no facts gave %#v", got)
	}
	// What is there and needs nothing offers nothing either.
	quiet := Facts{
		Now: now, Zone: winnipeg,
		Connectors: []Connector{{Label: "Notes"}, {Label: "Gmail", Google: true}},
		Schedules:  []Schedule{{ID: "s1", Name: "Morning brief", LastStatus: "done", LastStarted: now.Add(-2 * time.Hour)}},
		Chats:      []Chat{{ID: "c1", Title: "Lighthouse rota", Active: now.Add(-72 * time.Hour)}},
	}
	if got := Pick(quiet, shipped); len(got) != 0 {
		t.Errorf("a quiet day offered %s", labels(got))
	}
}

// Rule 1: a connector whose sign-in is gone is offered as Reconnect, and
// goes to Settings, Connectors. Gmail and Calendar share one sign-in, so
// they are one button, named Google.
func TestAConnectorWhoseSignInIsGoneNeedsThePerson(t *testing.T) {
	f := Facts{Now: now, Zone: winnipeg, Connectors: []Connector{
		{Label: "Gmail", Google: true, SignInGone: true},
		{Label: "Google Calendar", Google: true, SignInGone: true},
		{Label: "Harbour notes", SignInGone: true},
		{Label: "Tide tables"},
	}}
	got := Pick(f, shipped)
	if labels(got) != "Reconnect Google | Reconnect Harbour notes" {
		t.Fatalf("offered %s", labels(got))
	}
	for _, s := range got {
		if s.Kind != KindNeedsYou || s.Source != SourceConnector || s.Action != (Action{Type: ActionOpen, To: PathConnectors}) {
			t.Errorf("%s is %+v", s.Label, s)
		}
	}
}

// Rule 1: a scheduled run that failed today needs the person, and goes to
// Scheduled, not to a chat. One that failed yesterday does not.
func TestARunThatFailedTodayNeedsThePerson(t *testing.T) {
	f := Facts{Now: now, Zone: winnipeg, Schedules: []Schedule{
		{ID: "s1", Name: "Morning brief", LastStatus: "failed", LastStarted: now.Add(-2 * time.Hour), LastChatID: "run-chat"},
		// 23:50 the evening before, in Winnipeg: less than a day ago, and not today.
		{ID: "s2", Name: "Evening tidy", LastStatus: "failed", LastStarted: time.Date(2026, 12, 1, 23, 50, 0, 0, winnipeg)},
	}}
	got := Pick(f, shipped)
	if len(got) < 1 || got[0].Label != "Morning brief failed" || got[0].Kind != KindNeedsYou || got[0].Source != SourceSchedule ||
		got[0].Action != (Action{Type: ActionOpen, To: PathScheduled}) {
		t.Fatalf("offered %+v", got)
	}
	for _, s := range got {
		if strings.Contains(s.Label, "Evening tidy failed") {
			t.Error("a run that failed yesterday is offered as needing the person")
		}
	}
	// What today is follows the person's zone: at 23:50 in Winnipeg it is
	// already the next day in UTC.
	if sameDay(time.Date(2026, 12, 1, 23, 50, 0, 0, winnipeg), time.Date(2026, 12, 2, 0, 10, 0, 0, winnipeg), winnipeg) {
		t.Error("ten to midnight and ten past are one day")
	}
	if sameDay(time.Time{}, now, winnipeg) {
		t.Error("a run that never started is today's")
	}
}

// Rule 1: a run that waits for the person's answer goes to its chat, where
// the card is.
func TestARunThatWaitsForAnAnswerNeedsThePerson(t *testing.T) {
	f := Facts{Now: now, Zone: winnipeg, Schedules: []Schedule{
		{ID: "s1", Name: "Morning brief", LastStatus: "running", LastStarted: now.Add(-time.Minute), LastChatID: "run-chat", LastWaiting: true},
		{ID: "s2", Name: "Weekly review", LastStatus: "done", LastStarted: now.Add(-time.Hour), LastChatID: "old-chat", LastWaiting: true},
	}}
	got := Pick(f, shipped)
	if len(got) != 1 || got[0].Label != "Answer morning brief" || got[0].Kind != KindNeedsYou ||
		got[0].Action != (Action{Type: ActionOpenChat, ChatID: "run-chat"}) {
		t.Fatalf("offered %+v", got)
	}
}

// Rule 2: the first schedule, oldest first, that has not run today or
// whose run today failed is offered to run now. One that ran today, one
// with a run under way and a one-time schedule are passed over.
func TestTheFirstScheduleThatHasNotRunTodayIsOfferedToRun(t *testing.T) {
	ran := Schedule{ID: "ran", Name: "Morning brief", LastStatus: "done", LastStarted: now.Add(-2 * time.Hour)}
	stopped := Schedule{ID: "stopped", Name: "Inbox sweep", LastStatus: "stopped", LastStarted: now.Add(-time.Hour)}
	open := Schedule{ID: "open", Name: "Roster check", LastStatus: "running", LastStarted: now.Add(-time.Minute)}
	once := Schedule{ID: "once", Name: "Renew the passport", Once: true}
	yesterday := Schedule{ID: "yesterday", Name: "Weekly review", LastStatus: "done", LastStarted: now.Add(-26 * time.Hour)}
	never := Schedule{ID: "never", Name: "NOAA tides"}
	failed := Schedule{ID: "failed", Name: "My reading list", LastStatus: "failed", LastStarted: now.Add(-30 * time.Minute)}

	for name, c := range map[string]struct {
		schedules []Schedule
		want      string // the run button's label, or "" for none
		id        string
	}{
		"ran today":                   {[]Schedule{ran}, "", ""},
		"stopped today":               {[]Schedule{stopped}, "", ""},
		"under way":                   {[]Schedule{open}, "", ""},
		"one time":                    {[]Schedule{once}, "", ""},
		"ran yesterday":               {[]Schedule{ran, open, once, yesterday, never}, "Run my weekly review", "yesterday"},
		"never ran":                   {[]Schedule{ran, never, yesterday}, "Run my NOAA tides", "never"},
		"failed today, and has a my":  {[]Schedule{ran, failed, never}, "Run my reading list", "failed"},
		"the oldest of those that do": {[]Schedule{never, yesterday}, "Run my NOAA tides", "never"},
	} {
		var run []Suggestion
		for _, s := range Pick(Facts{Now: now, Zone: winnipeg, Schedules: c.schedules}, shipped) {
			if s.Kind == KindRun {
				run = append(run, s)
			}
		}
		switch {
		case c.want == "" && len(run) != 0:
			t.Errorf("%s: offered %s", name, labels(run))
		case c.want != "" && (len(run) != 1 || run[0].Label != c.want || run[0].Source != SourceSchedule ||
			run[0].Action != (Action{Type: ActionRunSchedule, ScheduleID: c.id})):
			t.Errorf("%s: offered %+v, want %q for %s", name, run, c.want, c.id)
		}
	}
}

// Rule 3: the most recent chat the person started that has work under way
// or was active within the day is offered as Continue. An older, finished
// chat is not.
func TestTheChatToCarryOn(t *testing.T) {
	recent := Chat{ID: "recent", Title: "Lighthouse rota", Active: now.Add(-3 * time.Hour)}
	old := Chat{ID: "old", Title: "Ferry timetable", Active: now.Add(-25 * time.Hour)}
	working := Chat{ID: "working", Title: "Boat shed plans", Active: now.Add(-40 * time.Hour), UnderWay: true}
	researching := Chat{ID: "researching", Title: "", Active: now.Add(-30 * time.Hour), UnderWay: true, Research: "Heat pumps for a stone cottage"}
	untitled := Chat{ID: "untitled", Active: now.Add(-time.Minute)}

	for name, c := range map[string]struct {
		chats  []Chat
		within time.Duration
		want   string
		id     string
		source string
	}{
		"none":                         {nil, 24 * time.Hour, "", "", ""},
		"old and finished":             {[]Chat{old}, 24 * time.Hour, "", "", ""},
		"active within the day":        {[]Chat{recent, old}, 24 * time.Hour, "Continue Lighthouse rota", "recent", SourceChat},
		"the newest that fits":         {[]Chat{old, working, recent}, time.Hour, "Continue Boat shed plans", "working", SourceChat},
		"under way, however old":       {[]Chat{old, working}, 24 * time.Hour, "Continue Boat shed plans", "working", SourceChat},
		"research under way":           {[]Chat{researching, old}, 24 * time.Hour, "Continue Heat pumps for a stone…", "researching", SourceResearch},
		"no title":                     {[]Chat{untitled}, 24 * time.Hour, "Continue your last chat", "untitled", SourceChat},
		"a window of nothing":          {[]Chat{recent}, 0, "", "", ""},
		"a window of nothing, working": {[]Chat{recent, working}, 0, "Continue Boat shed plans", "working", SourceChat},
	} {
		lim := shipped
		lim.ContinueWithin = c.within
		got := Pick(Facts{Now: now, Zone: winnipeg, Chats: c.chats}, lim)
		switch {
		case c.want == "" && len(got) != 0:
			t.Errorf("%s: offered %s", name, labels(got))
		case c.want != "" && (len(got) != 1 || got[0].Label != c.want || got[0].Kind != KindContinue || got[0].Source != c.source ||
			got[0].Action != (Action{Type: ActionOpenChat, ChatID: c.id})):
			t.Errorf("%s: offered %+v, want %q", name, got, c.want)
		}
	}
}

// Rule 4: the standing ones follow what is set up. Ask my wiki fills the
// composer and Start a research report switches the mode; neither sends.
func TestTheStandingOnesFollowWhatIsSetUp(t *testing.T) {
	starter := "Look in my wiki and tell me what it says about "
	for name, c := range map[string]struct {
		f    Facts
		want string
	}{
		"nothing set up":        {Facts{WikiStarter: starter}, ""},
		"a knowledge store":     {Facts{Wiki: true, WikiStarter: starter}, "Ask my wiki"},
		"a store, no starter":   {Facts{Wiki: true, WikiStarter: "  "}, ""},
		"research":              {Facts{Research: true}, "Start a research report"},
		"a store and research":  {Facts{Wiki: true, WikiStarter: starter, Research: true}, "Ask my wiki | Start a research report"},
		"a starter and no wiki": {Facts{WikiStarter: starter, Research: true}, "Start a research report"},
	} {
		c.f.Now, c.f.Zone = now, winnipeg
		got := Pick(c.f, shipped)
		if labels(got) != c.want {
			t.Errorf("%s: offered %s, want %s", name, labels(got), c.want)
		}
		for _, s := range got {
			wiki := s.Action == Action{Type: ActionCompose, Text: starter} && s.Source == SourceWiki
			research := s.Action == Action{Type: ActionResearch} && s.Source == SourceResearch
			if s.Kind != KindStanding || !(wiki || research) {
				t.Errorf("%s: %s is %+v", name, s.Label, s)
			}
		}
	}
}

// The order is the rules' order, and the most shown cuts from the end: what
// needs the person is never the one left out.
func TestTheOrderAndTheMost(t *testing.T) {
	f := Facts{
		Now: now, Zone: winnipeg,
		Connectors: []Connector{{Label: "Gmail", Google: true, SignInGone: true}},
		Schedules: []Schedule{
			{ID: "brief", Name: "Morning brief", LastStatus: "failed", LastStarted: now.Add(-2 * time.Hour)},
			{ID: "roster", Name: "Roster check", LastStatus: "running", LastStarted: now.Add(-time.Minute), LastChatID: "roster-chat", LastWaiting: true},
		},
		Chats:       []Chat{{ID: "c1", Title: "Lighthouse rota", Active: now.Add(-time.Hour)}},
		Wiki:        true,
		WikiStarter: "Look in my wiki for ",
		Research:    true,
	}
	all := "Reconnect Google | Morning brief failed | Answer roster check | Run my morning brief | Continue Lighthouse rota | Ask my wiki | Start a research report"
	lim := shipped
	lim.Max = 8
	got := Pick(f, lim)
	if labels(got) != all {
		t.Fatalf("offered %s", labels(got))
	}
	kinds := []string{KindNeedsYou, KindNeedsYou, KindNeedsYou, KindRun, KindContinue, KindStanding, KindStanding}
	for i, s := range got {
		if s.Kind != kinds[i] || s.Says == "" {
			t.Errorf("%d: %s is %s, saying %q", i, s.Label, s.Kind, s.Says)
		}
	}
	for most, want := range map[int]string{
		4:  "Reconnect Google | Morning brief failed | Answer roster check | Run my morning brief",
		1:  "Reconnect Google",
		0:  "",
		-3: "",
	} {
		lim.Max = most
		if got := Pick(f, lim); labels(got) != want {
			t.Errorf("at most %d: offered %s", most, labels(got))
		}
	}
	// With nothing that needs the person, the four are one of each rule
	// and both standing ones.
	f.Connectors, f.Schedules = nil, []Schedule{{ID: "brief", Name: "Morning brief"}}
	if got := Pick(f, shipped); labels(got) != "Run my morning brief | Continue Lighthouse rota | Ask my wiki | Start a research report" {
		t.Errorf("a day with nothing wrong offered %s", labels(got))
	}
}

// A name or a title in a label is cut to fit one pill: at a word where one
// ends in its second half, with an ellipsis, on one line. The tooltip keeps
// the whole of it.
func TestLabelsAreCutToFitOnePill(t *testing.T) {
	for in, want := range map[string]string{
		"Lighthouse rota":                                   "Lighthouse rota",
		"  Lighthouse \n rota ":                             "Lighthouse rota",
		"Heat pumps for a stone cottage in Wales":           "Heat pumps for a stone…",
		"Supercalifragilisticexpialidocious notes":          "Supercalifragilisticexpiali…",
		"Tide tables, moorings and the winter lay-up":       "Tide tables, moorings and…",
		"Ünïcödé títles are counted by character, not byte": "Ünïcödé títles are counted…",
	} {
		got := Cut(in, 28)
		if got != want || utf8.RuneCountInString(got) > 28 {
			t.Errorf("Cut(%q) = %q (%d characters), want %q", in, got, utf8.RuneCountInString(got), want)
		}
	}
	long := "Notes on the harbour master's revised winter mooring allocations for visiting boats"
	f := Facts{Now: now, Zone: winnipeg,
		Schedules: []Schedule{{ID: "s", Name: long}},
		Chats:     []Chat{{ID: "c", Title: long, Active: now.Add(-time.Hour)}}}
	for _, s := range Pick(f, shipped) {
		if n := utf8.RuneCountInString(s.Label); n > 28+len("Continue ") || !strings.HasSuffix(s.Label, "…") {
			t.Errorf("the label %q is %d characters", s.Label, n)
		}
		if !strings.Contains(s.Says, long) {
			t.Errorf("the tooltip %q lost the whole name", s.Says)
		}
	}
}

// A schedule's name reads inside a label as a person would say it.
func TestAScheduleNameInsideALabel(t *testing.T) {
	for in, want := range map[string]string{
		"Morning brief":   "my morning brief",
		"morning brief":   "my morning brief",
		"NOAA tides":      "my NOAA tides",
		"iPad notes":      "my iPad notes",
		"My reading list": "my reading list",
		"A":               "my A",
		"":                "my ",
		"Évening tidy":    "my évening tidy",
	} {
		if got := mine(in); got != want {
			t.Errorf("mine(%q) = %q, want %q", in, got, want)
		}
	}
}
