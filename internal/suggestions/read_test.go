package suggestions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/google"
	"github.com/jonathanmkosar/keystone/internal/knowledge"
	"github.com/jonathanmkosar/keystone/internal/knowledge/memory"
	"github.com/jonathanmkosar/keystone/internal/schedules"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/settings"
)

// Every name, title and phrase here is invented, for throwaway folders.

func newInstall(t *testing.T) *tenant.Install {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func newStore(t *testing.T, in *tenant.Install, name string) *tenant.Store {
	t.Helper()
	made, err := in.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	s, err := in.Store(made.ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func registry(t *testing.T) []settings.Setting {
	t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// withDefault is the registry with one setting's default changed, as an
// install that set it would read it.
func withDefault(t *testing.T, reg []settings.Setting, key, value string) []settings.Setting {
	t.Helper()
	out := slices.Clone(reg)
	for i := range out {
		if out[i].Key == key {
			out[i].Default = value
			return out
		}
	}
	t.Fatalf("no setting %s", key)
	return nil
}

func set(t *testing.T, s *tenant.Store, reg []settings.Setting, key, value string) {
	t.Helper()
	if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, key, value); err != nil {
		t.Fatal(err)
	}
}

func exec(t *testing.T, s *tenant.Store, q string, args ...any) {
	t.Helper()
	if _, err := s.DB().Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// newChat makes a chat with a title and, when said is not empty, a message
// of the person's, and sets when it was last active.
func newChat(t *testing.T, s *tenant.Store, title, said string, active time.Time) string {
	t.Helper()
	c, err := chat.Create(s)
	if err != nil {
		t.Fatal(err)
	}
	if title != "" {
		lim, err := chat.DefaultLimits()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := chat.Rename(s, lim, c.ID, title); err != nil {
			t.Fatal(err)
		}
	}
	if said != "" {
		if _, err := chat.Append(s, c.ID, chat.NewMessage{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: said}}}); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, s, "UPDATE chats SET active_at = ? WHERE id = ?", active.UTC().Format(timeLayout), c.ID)
	return c.ID
}

func stamp(at time.Time) string { return at.UTC().Format(timeLayout) }

func read(t *testing.T, s *tenant.Store, reg []settings.Setting, src Sources) Reply {
	t.Helper()
	reply, problems, err := Read(context.Background(), s, reg, src, now)
	if err != nil || len(problems) != 0 {
		t.Fatalf("Read: %v, problems %v", err, problems)
	}
	return reply
}

// A new person, with nothing kept and nothing set up, is offered nothing:
// on, and an empty list.
func TestANewPersonIsOfferedNothing(t *testing.T) {
	s := newStore(t, newInstall(t), "Suggestions Empty")
	got := read(t, s, registry(t), Sources{})
	if !got.On || got.Suggestions == nil || len(got.Suggestions) != 0 {
		t.Errorf("a new person is offered %+v", got)
	}
	raw, _ := json.Marshal(got)
	if string(raw) != `{"on":true,"suggestions":[]}` {
		t.Errorf("written as %s", raw)
	}
}

// The chats offered as Continue are the ones the person started. A
// sub-agent's chat never is, nor a task's, a scheduled run's, a wiki job's
// or a research task's own chat, nor an incognito, an archived or an empty
// one, however new.
func TestOnlyAChatThePersonStartedIsCarriedOn(t *testing.T) {
	s := newStore(t, newInstall(t), "Suggestions Chats")
	reg := registry(t)
	ctx := context.Background()
	hour := func(n int) time.Time { return now.Add(-time.Duration(n) * time.Hour) }

	mine := newChat(t, s, "Lighthouse rota", "Who has the lamp on Friday?", hour(6))
	parent := newChat(t, s, "Boat shed plans", "Plan the shed.", hour(30))

	// Newer than the person's own chat, and none of them theirs to carry on.
	sub := newChat(t, s, "Sub-agent: tide tables", "Read the tide tables.", hour(1))
	exec(t, s, `INSERT INTO subagents(id, chat_id, turn_id, call_id, position, work_chat_id, title, task, request_id, actor, budget_micros, max_steps, status, created_at)
		VALUES('a1', ?, 't1', 'call1', 1, ?, 'Tide tables', 'Read them', 'req-a1', 'person', 0, 4, 'running', ?)`, parent, sub, stamp(hour(1)))
	task := newChat(t, s, "Task: sort the receipts", "Sort the receipts.", hour(1))
	exec(t, s, `INSERT INTO jobs(id, chat_id, work_chat_id, title, task, started_by, status, request_id, started_request, actor, budget_micros, max_rounds, created_at)
		VALUES('j1', ?, ?, 'Sort the receipts', 'Sort them', 'person', 'running', 'req-j1', 'req-j0', 'person', 0, 4, ?)`, parent, task, stamp(hour(1)))
	run := newChat(t, s, "Morning brief, December 2", "Write my morning brief.", hour(1))
	exec(t, s, `INSERT INTO schedules(id, name, prompt, kind, created_at, updated_at) VALUES('s1', 'Morning brief', 'Write it', 'daily', ?, ?)`, stamp(hour(90)), stamp(hour(90)))
	exec(t, s, `INSERT INTO schedule_runs(id, schedule_id, cause, due_at, state, request_id, actor, chat_id, created_at)
		VALUES('r1', 's1', 'schedule', ?, 'started', 'req-r1', 'schedule', ?, ?)`, stamp(hour(1)), run, stamp(hour(1)))
	wiki := newChat(t, s, "Wiki upkeep: lint", "Lint the wiki.", hour(1))
	exec(t, s, `INSERT INTO wiki_runs(run_id, job, chat_id, state, at) VALUES('w1', 'lint', ?, 'applied', ?)`, wiki, stamp(hour(1)))
	work := newChat(t, s, "Research: heat pumps", "Research heat pumps.", hour(1))
	exec(t, s, `INSERT INTO research(id, chat_id, work_chat_id, title, question, status, request_id, actor, budget_micros, max_parts, sources_per_part, report_words, call_id, created_at)
		VALUES('q1', ?, ?, 'Heat pumps', 'Which one?', 'done', 'req-q1', 'person', 0, 3, 3, 500, 'call-q1', ?)`, mine, work, stamp(hour(1)))
	secret := newChat(t, s, "A surprise party", "Plan it quietly.", hour(1))
	if err := memory.SetIncognito(ctx, s, secret, true); err != nil {
		t.Fatal(err)
	}
	away := newChat(t, s, "Set aside", "Old news.", hour(1))
	if _, err := chat.Archive(s, away, true); err != nil {
		t.Fatal(err)
	}
	exec(t, s, "UPDATE chats SET active_at = ? WHERE id = ?", stamp(hour(1)), away)
	newChat(t, s, "Opened and left", "", hour(1))

	got := read(t, s, reg, Sources{})
	if len(got.Suggestions) != 1 {
		t.Fatalf("offered %s", labels(got.Suggestions))
	}
	// The parent has a task and a sub-agent under way from it, but its own
	// chat is 30 hours old and the person's newer chat comes first.
	if c := got.Suggestions[0]; c.Label != "Continue Lighthouse rota" || c.Action.ChatID != mine || c.Source != SourceChat {
		t.Errorf("offered %+v", c)
	}
	for _, id := range []string{sub, task, run, wiki, work, secret, away} {
		if strings.Contains(mustJSON(t, got), id) {
			t.Errorf("the list names the chat %s, which is not the person's to carry on", id)
		}
	}

	// With the person's own chat gone quiet, the one with a task still
	// under way from it is offered, however old.
	exec(t, s, "UPDATE chats SET active_at = ? WHERE id = ?", stamp(hour(50)), mine)
	got = read(t, s, reg, Sources{})
	if len(got.Suggestions) != 1 || got.Suggestions[0].Action.ChatID != parent || got.Suggestions[0].Label != "Continue Boat shed plans" {
		t.Errorf("with a task under way: offered %+v", got.Suggestions)
	}
	// Research under way from a chat names the research and wears its icon.
	exec(t, s, "UPDATE jobs SET status = 'done' WHERE id = 'j1'")
	exec(t, s, "UPDATE research SET status = 'running' WHERE id = 'q1'")
	got = read(t, s, reg, Sources{})
	if len(got.Suggestions) != 1 || got.Suggestions[0].Action.ChatID != mine || got.Suggestions[0].Source != SourceResearch {
		t.Errorf("with research under way: offered %+v", got.Suggestions)
	}
	// A reply still being written counts too.
	exec(t, s, "UPDATE research SET status = 'done' WHERE id = 'q1'")
	exec(t, s, `INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES('t9', ?, 'running', 'req-t9', 'person', '{}', ?)`, parent, stamp(hour(0)))
	got = read(t, s, reg, Sources{})
	if len(got.Suggestions) != 1 || got.Suggestions[0].Action.ChatID != parent {
		t.Errorf("with a reply under way: offered %+v", got.Suggestions)
	}
	// And with nothing under way and nothing recent, nothing.
	exec(t, s, "UPDATE turns SET status = 'done' WHERE id = 't9'")
	if got = read(t, s, reg, Sources{}); len(got.Suggestions) != 0 {
		t.Errorf("with nothing recent: offered %s", labels(got.Suggestions))
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The facts are read from what the person keeps: their connectors, their
// schedules in their own time zone and not the wiki upkeep jobs', their
// knowledge store setting, and whether research could start.
func TestTheFactsAreReadFromWhatIsKept(t *testing.T) {
	s := newStore(t, newInstall(t), "Suggestions Facts")
	reg := registry(t)
	ctx := context.Background()

	// Gmail's sign-in is gone; the notes connector is well; one that is off
	// and broken needs nothing.
	for _, row := range []struct {
		name, label, transport, problem string
		on                              bool
	}{
		{"gmail", "Gmail", connectors.TransportGoogle, google.ErrSignInGone.Error(), true},
		{"calendar", "Google Calendar", connectors.TransportGoogle, "", true},
		{"notes", "Harbour notes", connectors.TransportHTTP, "", true},
		{"ledger", "Ledger", connectors.TransportHTTP, "the server refused the token it was sent (HTTP status 401)", false},
	} {
		exec(t, s, `INSERT INTO connectors(name, label, transport, url, enabled, problem, created_at, updated_at) VALUES(?, ?, ?, 'https://connector.example', ?, ?, ?, ?)`,
			row.name, row.label, row.transport, row.on, row.problem, stamp(now), stamp(now))
	}
	exec(t, s, `INSERT INTO wiki_jobs(job, schedule_id, changed_at) VALUES('lint', 'upkeep', ?)`, stamp(now))

	listed := func(_ context.Context, _ *tenant.Store) (schedules.SchedulesReply, error) {
		// 23:50 the evening before in Chicago is today in UTC: the zone decides.
		late := time.Date(2026, 12, 1, 23, 50, 0, 0, chicago)
		return schedules.SchedulesReply{Zone: schedules.Zone{Name: "America/Chicago", Label: "Chicago"}, Schedules: []schedules.Schedule{
			{ID: "upkeep", Name: "Wiki lint", Recurrence: schedules.Recurrence{Kind: "daily"}},
			{ID: "remind", Name: "Renew the passport", Recurrence: schedules.Recurrence{Kind: "once"}},
			{ID: "tidy", Name: "Evening tidy", Recurrence: schedules.Recurrence{Kind: "daily"},
				LastRun: &schedules.Run{Status: schedules.RunFailed, Started: late}},
			{ID: "brief", Name: "Morning brief", Recurrence: schedules.Recurrence{Kind: "weekdays"}},
		}}, nil
	}
	set(t, s, reg, knowledge.SettingAdapter, "built-in")
	src := Sources{Schedules: listed, Research: func(context.Context, *tenant.Store) (bool, error) { return true, nil }}

	got := read(t, s, reg, src)
	if want := "Reconnect Google | Run my evening tidy | Ask my wiki | Start a research report"; labels(got.Suggestions) != want {
		t.Fatalf("offered %s\n   want %s", labels(got.Suggestions), want)
	}
	if a := got.Suggestions[1].Action; a.Type != ActionRunSchedule || a.ScheduleID != "tidy" {
		t.Errorf("the run is %+v", a)
	}
	if a := got.Suggestions[2].Action; a.Type != ActionCompose || a.Text != "Look in my wiki and tell me what it says about " {
		t.Errorf("Ask my wiki is %+v", a)
	}

	// The person's own starter is used, and an empty one takes the button away.
	set(t, s, reg, KeyWikiStarter, "From my notes: ")
	if got = read(t, s, reg, src); got.Suggestions[2].Action.Text != "From my notes: " {
		t.Errorf("the person's starter is not used: %+v", got.Suggestions[2])
	}
	set(t, s, reg, KeyWikiStarter, "")
	if got = read(t, s, reg, src); strings.Contains(labels(got.Suggestions), "wiki") {
		t.Errorf("an empty starter still offers %s", labels(got.Suggestions))
	}
	// No knowledge store, and research that cannot start: neither standing one.
	set(t, s, reg, KeyWikiStarter, "From my notes: ")
	set(t, s, reg, knowledge.SettingAdapter, "none")
	src.Research = func(context.Context, *tenant.Store) (bool, error) { return false, nil }
	if got = read(t, s, reg, src); labels(got.Suggestions) != "Reconnect Google | Run my evening tidy" {
		t.Errorf("with nothing set up: offered %s", labels(got.Suggestions))
	}

	// A part that cannot be read offers nothing and is named; the rest stands.
	src.Schedules = func(context.Context, *tenant.Store) (schedules.SchedulesReply, error) {
		return schedules.SchedulesReply{}, errors.New("the scheduler is not there")
	}
	reply, problems, err := Read(ctx, s, reg, src, now)
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0].Error(), "schedules") || labels(reply.Suggestions) != "Reconnect Google" {
		t.Errorf("with the schedules unread: %s, problems %v, %v", labels(reply.Suggestions), problems, err)
	}
}

// The install's switch, the person's own and the most shown: off or none,
// the answer is off and empty; the most cuts the list; a value outside the
// range is read as the nearer end.
func TestTheSwitchesAndTheMost(t *testing.T) {
	s := newStore(t, newInstall(t), "Suggestions Switches")
	reg := registry(t)
	newChat(t, s, "Lighthouse rota", "Who has the lamp on Friday?", now.Add(-time.Hour))
	set(t, s, reg, knowledge.SettingAdapter, "built-in")
	src := Sources{Research: func(context.Context, *tenant.Store) (bool, error) { return true, nil }}
	all := "Continue Lighthouse rota | Ask my wiki | Start a research report"

	if got := read(t, s, reg, src); !got.On || labels(got.Suggestions) != all {
		t.Fatalf("offered %+v", got)
	}
	off := func(what string, got Reply) {
		t.Helper()
		if got.On || got.Suggestions == nil || len(got.Suggestions) != 0 {
			t.Errorf("%s: answered %+v", what, got)
		}
	}
	off("the install's switch off", read(t, s, withDefault(t, reg, KeyOn, "false"), src))
	off("the most at 0", read(t, s, withDefault(t, reg, KeyMax, "0"), src))
	off("the most below 0", read(t, s, withDefault(t, reg, KeyMax, "-2"), src))
	set(t, s, reg, KeyShow, "false")
	off("the person's switch off", read(t, s, reg, src))
	set(t, s, reg, KeyShow, "true")

	if got := read(t, s, withDefault(t, reg, KeyMax, "2"), src); labels(got.Suggestions) != "Continue Lighthouse rota | Ask my wiki" {
		t.Errorf("at most 2: offered %s", labels(got.Suggestions))
	}
	if got := read(t, s, withDefault(t, reg, KeyMax, "40"), src); labels(got.Suggestions) != all {
		t.Errorf("at most 40: offered %s", labels(got.Suggestions))
	}
	// The label length, and its least.
	if got := read(t, s, withDefault(t, reg, KeyLabelChars, "10"), src); got.Suggestions[0].Label != "Continue Lighthous…" {
		t.Errorf("at 10 characters: %q", got.Suggestions[0].Label)
	}
	if got := read(t, s, withDefault(t, reg, KeyLabelChars, "1"), src); got.Suggestions[0].Label != "Continue Lightho…" {
		t.Errorf("at 1 character, read as 8: %q", got.Suggestions[0].Label)
	}
	// The window: a chat an hour old is outside half an hour.
	if got := read(t, s, withDefault(t, reg, KeyContinueWithin, "30m"), src); labels(got.Suggestions) != "Ask my wiki | Start a research report" {
		t.Errorf("within 30m: offered %s", labels(got.Suggestions))
	}
	// The person may not change the install's settings for themselves.
	for _, key := range []string{KeyOn, KeyMax, KeyContinueWithin, KeyLabelChars} {
		if err := tenantsettings.Set(context.Background(), s, reg, tenantsettings.Person, key, "1"); err == nil {
			t.Errorf("a person changed %s", key)
		}
	}
}

// The route answers for the signed-in person's own store only, and not at
// all without a session.
func TestTheRouteAnswersForThePersonAlone(t *testing.T) {
	in := newInstall(t)
	one := newStore(t, in, "Suggestions Route One")
	two := newStore(t, in, "Suggestions Route Two")
	reg := registry(t)
	newChat(t, one, "Lighthouse rota", "Who has the lamp on Friday?", now.Add(-time.Hour))
	theirs := newChat(t, two, "Ferry timetable", "When is the last ferry?", now.Add(-time.Hour))
	set(t, two, reg, KeyShow, "false")

	o, err := signin.Defaults()
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for who, pair := range map[string]struct {
		s      *tenant.Store
		phrase string
	}{"one": {one, "suggestions person one's phrase"}, "two": {two, "suggestions person two's phrase"}} {
		if err := signin.SetPassword(pair.s, pair.phrase, o); err != nil {
			t.Fatal(err)
		}
		token, _, err := signin.SignIn(pair.s, pair.phrase, o)
		if err != nil {
			t.Fatal(err)
		}
		tokens[who] = token
	}
	listed := func(_ context.Context, s *tenant.Store) (schedules.SchedulesReply, error) {
		reply := schedules.SchedulesReply{Zone: schedules.Zone{Label: "UTC"}}
		if s.TenantID() == one.TenantID() {
			reply.Schedules = []schedules.Schedule{{ID: "brief", Name: "Morning brief", Recurrence: schedules.Recurrence{Kind: "daily"}}}
		}
		return reply, nil
	}
	h, err := api.Handler(api.Options{Install: in, MaxBodyBytes: 1 << 20, Heartbeat: time.Minute},
		Routes(Options{Sources: Sources{Schedules: listed}, Now: func() time.Time { return now }}))
	if err != nil {
		t.Fatal(err)
	}
	get := func(who string) (int, Reply, string) {
		t.Helper()
		r := httptest.NewRequest("GET", api.Prefix+"suggestions", nil)
		if who != "" {
			r.AddCookie(&http.Cookie{Name: api.CookieName, Value: tokens[who]})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var reply Reply
		_ = json.Unmarshal(rec.Body.Bytes(), &reply)
		return rec.Code, reply, rec.Body.String()
	}

	code, mine, body := get("one")
	if code != http.StatusOK || !mine.On || labels(mine.Suggestions) != "Run my morning brief | Continue Lighthouse rota" {
		t.Fatalf("GET suggestions: %d %s", code, body)
	}
	if strings.Contains(body, "Ferry timetable") || strings.Contains(body, theirs) {
		t.Error("the first person's suggestions hold the second person's chat")
	}
	// The second person switched theirs off.
	if code, other, body := get("two"); code != http.StatusOK || other.On || len(other.Suggestions) != 0 || strings.Contains(body, "Lighthouse") {
		t.Errorf("the second person: %d %s", code, body)
	}
	if code, _, body := get(""); code != http.StatusUnauthorized {
		t.Errorf("without a session: %d %s", code, body)
	}
}
