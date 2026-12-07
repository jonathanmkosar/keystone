package debugfile

import (
	"bytes"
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
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Everything here is invented test data.

const at = "2026-12-07T10:00:00.000Z"

var when = time.Date(2026, 12, 7, 10, 30, 0, 0, time.UTC)

func stores(t *testing.T) (*tenant.Store, *tenant.Store) {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	var out []*tenant.Store
	for _, name := range []string{"Test Person One", "Test Person Two"} {
		made, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(made.ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		out = append(out, s)
	}
	return out[0], out[1]
}

func newChat(t *testing.T, s *tenant.Store) string {
	t.Helper()
	c, err := chat.Create(s)
	if err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// say adds a message to a chat under the one before it and returns its id.
func say(t *testing.T, s *tenant.Store, chatID string, parent int64, role seam.Role, text string) int64 {
	t.Helper()
	m, err := chat.Append(s, chatID, chat.NewMessage{ParentID: parent, Role: role, Blocks: []seam.Block{{Type: seam.BlockText, Text: text}}})
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func exec(t *testing.T, s *tenant.Store, q string, args ...any) {
	t.Helper()
	if _, err := s.DB().Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func record(t *testing.T, s *tenant.Store, kind audit.Kind, request, action, sent, received string) {
	t.Helper()
	if _, err := audit.Append(context.Background(), s, audit.Entry{Kind: kind, RequestID: request, Actor: "person", Action: action, Outcome: audit.OutcomeOK, Sent: sent, Received: received}); err != nil {
		t.Fatal(err)
	}
}

func turn(t *testing.T, s *tenant.Store, id, chatID, request string) {
	t.Helper()
	exec(t, s, `INSERT INTO turns(id, chat_id, status, request_id, actor, input, created_at) VALUES(?, ?, 'done', ?, 'person', '{"text":"hello"}', ?)`, id, chatID, request, at)
}

// read is a file as a reader of it gets it.
type read struct {
	About  About                       `json:"about"`
	Tables map[string][]map[string]any `json:"tables"`
}

func build(t *testing.T, s *tenant.Store, chatID string, mb int) ([]byte, read) {
	t.Helper()
	f, err := Build(context.Background(), s.DB(), chatID, Options{MaxMB: mb}, when)
	if err != nil {
		t.Fatal(err)
	}
	out := Encode(f)
	var r read
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("the file is not JSON: %v\n%s", err, out)
	}
	return out, r
}

// aChatWithATask is a chat a research task was started from, the task's own
// chat, the chat of one of its parts, and a chat that has nothing to do
// with them.
func aChatWithATask(t *testing.T, s *tenant.Store) (asked, work, part, other string) {
	t.Helper()
	asked, work, part, other = newChat(t, s), newChat(t, s), newChat(t, s), newChat(t, s)
	key := "sk-" + strings.Repeat("a1", 14) // shaped like a key, made here
	first := say(t, s, asked, 0, seam.RoleUser, "We are planning a day at the Harbour Aquarium.")
	reply := say(t, s, asked, first, seam.RoleAssistant, "Buy timed tickets ahead.")
	say(t, s, asked, reply, seam.RoleUser, "The key I pasted by mistake is "+key)
	say(t, s, work, 0, seam.RoleUser, "Plan the research.")
	say(t, s, part, 0, seam.RoleUser, "Read the aquarium's site.")
	say(t, s, other, 0, seam.RoleUser, "The ferry timetable for the islands.")

	turn(t, s, "turn-asked", asked, "req-turn-asked")
	turn(t, s, "turn-work", work, "req-research")
	turn(t, s, "turn-other", other, "req-other")
	for i, e := range [][2]string{{"start", `{"step":1}`}, {"text", `{"text":"Buy"}`}, {"thinking", `{"text":"hm"}`}, {"tool_call", `{"name":"web_search"}`}, {"end", `{}`}} {
		exec(t, s, "INSERT INTO turn_events(turn_id, seq, name, data) VALUES('turn-asked', ?, ?, ?)", i+1, e[0], e[1])
	}
	exec(t, s, `INSERT INTO turn_contexts(turn_id, step, record) VALUES('turn-asked', 1, '{"parts":[{"name":"instructions","tokens":12}]}')`)
	exec(t, s, `INSERT INTO usage_records(at, month, request_id, kind, model, class, outcome) VALUES(?, '2026-12', 'req-turn-asked', 'chat', 'test-model', 'local', 'ok')`, at)
	exec(t, s, "INSERT INTO message_locations(message_id, latitude, longitude, decimals, line) VALUES(?, 1.5, 2.5, 2, 'Near the harbour')", first)

	picture := strings.Repeat("QUJD", 100)
	record(t, s, audit.KindModel, "req-turn-asked", "test-model", `{"messages":[{"role":"user","blocks":[{"type":"image","data":"`+picture+`"},{"type":"text","text":"We are planning a day at the Harbour Aquarium."}]}]}`, `{"text":"Buy timed tickets ahead."}`)
	record(t, s, audit.KindAPI, "req-start", "POST /api/v1/chats/"+asked+"/research", "", "")
	record(t, s, audit.KindAPI, "req-rename", "PATCH /api/v1/chats/"+asked, "", "")
	// The page's own reads: one that was answered, and one that failed.
	record(t, s, audit.KindAPI, "req-read", "GET /api/v1/chats/"+asked+"/pins", "", "")
	if _, err := audit.Append(context.Background(), s, audit.Entry{Kind: audit.KindAPI, RequestID: "req-read-failed", Actor: "person", Action: "GET /api/v1/chats/" + asked + "/research", Outcome: audit.OutcomeError, Status: 500}); err != nil {
		t.Fatal(err)
	}
	record(t, s, audit.KindModel, "req-research", "test-model", `{"messages":[{"role":"user","blocks":[{"type":"text","text":"research this"}]}]}`, `{"text":"A plan."}`)
	record(t, s, audit.KindTool, "req-part", "web_fetch", `{"url":"https://aquarium.example/tickets"}`, "Tickets are timed.")
	record(t, s, audit.KindModel, "req-other", "test-model", `{"text":"ferries"}`, `{"text":"ok"}`)

	exec(t, s, `INSERT INTO research(id, chat_id, work_chat_id, title, question, status, request_id, started_request, actor, budget_micros, max_parts, sources_per_part, report_words, call_id, chat_context, created_at)
		VALUES('research-1', ?, ?, 'Research: the aquarium', 'research this', 'done', 'req-research', 'req-start', 'person', 0, 1, 1, 100, 'call-1', 'The person: We are planning a day at the Harbour Aquarium.', ?)`, asked, work, at)
	exec(t, s, `INSERT INTO subagents(id, chat_id, turn_id, call_id, position, work_chat_id, title, task, request_id, actor, budget_micros, max_steps, status, created_at)
		VALUES('part-1', ?, 'turn-work', 'call-1', 1, ?, 'Tickets', 'Read the site.', 'req-part', 'person', 0, 5, 'done', ?)`, work, part, at)
	return asked, work, part, other
}

func column(rows []map[string]any, name string) []string {
	var out []string
	for _, r := range rows {
		s, _ := r[name].(string)
		out = append(out, s)
	}
	return out
}

func TestTheFileHoldsTheChatAndTheChatsItsTasksWorkedIn(t *testing.T) {
	s, _ := stores(t)
	asked, work, part, other := aChatWithATask(t, s)
	out, f := build(t, s, asked, 8)

	// The chats: the one asked for, the task's own, and its part's.
	var ids []string
	for _, c := range f.About.Chats {
		ids = append(ids, c.ID)
	}
	if !slices.Equal(ids, []string{asked, work, part}) || f.About.Chat != asked || len(f.About.From) != 0 {
		t.Fatalf("the file's chats are %v from %v, want %v", ids, f.About.From, []string{asked, work, part})
	}
	if got := column(f.Tables["chats"], "id"); !slices.Equal(got, []string{asked, work, part}) {
		t.Errorf("the chats table holds %v", got)
	}
	if len(f.Tables["messages"]) != 5 || slices.Contains(column(f.Tables["messages"], "chat_id"), other) {
		t.Errorf("the messages are %v", f.Tables["messages"])
	}
	// Nothing of a chat that has no part in it, by its words or its calls.
	for _, not := range []string{other, "ferry", "ferries", "req-other", "turn-other"} {
		if bytes.Contains(out, []byte(not)) {
			t.Errorf("the file holds %q, which is another chat's", not)
		}
	}

	// A message's content reads as what it is, in the columns' own order.
	content, _ := f.Tables["messages"][0]["content"].(map[string]any)
	if content["role"] != "user" {
		t.Errorf("a message's content is not written as JSON: %v", f.Tables["messages"][0]["content"])
	}
	line := out[bytes.Index(out, []byte(`{"id":`)):]
	if c, m := bytes.Index(line, []byte(`"chat_id"`)), bytes.Index(line, []byte(`"content"`)); c < 0 || m < c {
		t.Errorf("a row's columns are not in the table's order: %s", line[:200])
	}

	// The task, what it was asked and what of the chat it was sent.
	research := f.Tables["research"]
	if len(research) != 1 || research[0]["question"] != "research this" || !strings.Contains(research[0]["chat_context"].(string), "Harbour Aquarium") {
		t.Errorf("the research task reads %v", research)
	}
	if got := column(f.Tables["subagents"], "id"); !slices.Equal(got, []string{"part-1"}) {
		t.Errorf("the sub-agents are %v", got)
	}

	// Every call made for them, and the API calls that name the chat.
	log := f.Tables["audit_log"]
	requests := column(log, "request_id")
	slices.Sort(requests)
	if !slices.Equal(requests, []string{"req-part", "req-read-failed", "req-rename", "req-research", "req-start", "req-turn-asked"}) {
		t.Errorf("the audit log's entries are for %v", requests)
	}
	sent, _ := log[0]["sent"].(map[string]any)
	if log[0]["request_id"] != "req-turn-asked" || sent["messages"] == nil {
		t.Errorf("a model call's request is not written as JSON: %v", log[0])
	}
	if got := column(f.Tables["usage_records"], "request_id"); !slices.Equal(got, []string{"req-turn-asked"}) {
		t.Errorf("the usage records are for %v", got)
	}
	if len(f.Tables["turn_contexts"]) != 1 {
		t.Errorf("the turn's context record is missing: %v", f.Tables["turn_contexts"])
	}

	// What is taken out or left out, and that the file says so.
	if bytes.Contains(out, []byte("sk-a1a1")) || !bytes.Contains(out, []byte("is [removed]")) {
		t.Error("a key in a message was not taken out")
	}
	if bytes.Contains(out, []byte("QUJDQUJD")) || !bytes.Contains(out, []byte("[file data left out: 400 characters]")) {
		t.Error("a picture's bytes were not left out with their size")
	}
	if got := column(f.Tables["turn_events"], "name"); !slices.Equal(got, []string{"start", "tool_call", "end"}) {
		t.Errorf("the turn's events are %v", got)
	}
	if bytes.Contains(out, []byte("latitude")) || bytes.Contains(out, []byte("Near the harbour")) {
		t.Error("the file holds where the person was")
	}
	said := strings.Join(f.About.LeftOut, "\n")
	for _, want := range []string{"turn_events: ", "audit_log: the page's own reads", "message_locations: ", "location_answers: "} {
		if !strings.Contains(said, want) {
			t.Errorf("the file does not say %q was left out:\n%s", want, said)
		}
	}
	if len(f.About.Reading) != len(tables) || f.About.MadeAt != "2026-12-07T10:30:00Z" {
		t.Errorf("the head reads %+v", f.About)
	}
}

func TestATasksOwnChatSaysWhereItWasStartedFrom(t *testing.T) {
	s, _ := stores(t)
	asked, work, part, _ := aChatWithATask(t, s)
	_, f := build(t, s, work, 8)
	if len(f.About.From) != 1 || !strings.Contains(f.About.From[0], "research task research-1") || !strings.Contains(f.About.From[0], asked) {
		t.Fatalf("the file says it is from %v", f.About.From)
	}
	if got := column(f.Tables["chats"], "id"); !slices.Equal(got, []string{work, part}) {
		t.Errorf("the chats are %v, want the task's own and its part's", got)
	}
	// The task's row is there, with what it was asked.
	if len(f.Tables["research"]) != 1 || f.Tables["research"][0]["question"] != "research this" {
		t.Errorf("the research task reads %v", f.Tables["research"])
	}
	if slices.Contains(column(f.Tables["messages"], "chat_id"), asked) {
		t.Error("the file holds the messages of the chat the task was started from")
	}
}

func TestTheLongRecordsAreKeptFromTheNewestWhileThereIsRoom(t *testing.T) {
	s, _ := stores(t)
	id := newChat(t, s)
	say(t, s, id, 0, seam.RoleUser, "A long chat.")
	turn(t, s, "turn-1", id, "req-turn-1")
	for i := range 5 {
		record(t, s, audit.KindModel, "req-turn-1", "test-model", `{"n":`+string(rune('0'+i))+`,"text":"`+strings.Repeat("x", 300_000)+`"}`, `{"text":"ok"}`)
	}
	out, f := build(t, s, id, 1)
	log := f.Tables["audit_log"]
	if len(log) != 5 {
		t.Fatalf("the file has %d entries, want all 5 rows", len(log))
	}
	for i, row := range log {
		note, left := row["sent"].(string)
		if want := i < 2; left != want || (left && !strings.HasPrefix(note, "[left out to keep the file small: 300")) {
			t.Errorf("entry %d: sent left out is %v (%q), want %v", i, left, note, want)
		}
	}
	if len(out) > 1<<20 {
		t.Errorf("the file is %d bytes, more than the megabyte allowed", len(out))
	}
	said := strings.Join(f.About.LeftOut, "\n")
	if !strings.Contains(said, "audit_log: sent and received of the 2 oldest rows") || !strings.Contains(said, SettingMaxMB) {
		t.Errorf("the file does not say what it left out:\n%s", said)
	}
	// With room for all of it, nothing is left out.
	_, f = build(t, s, id, 8)
	if strings.Contains(strings.Join(f.About.LeftOut, "\n"), "audit_log: sent") {
		t.Errorf("with room, the file left out %v", f.About.LeftOut)
	}
}

// Every table that names a chat, a turn, a task's chat or a request is in
// the file or is left out for a stated reason, so a new one is decided on
// purpose, and the lists name only what the schema has.
func TestEveryTableOfAChatIsInTheFileOrLeftOutOnPurpose(t *testing.T) {
	s, _ := stores(t)
	names, err := s.DB().Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	schema := map[string][]string{}
	var all []string
	for names.Next() {
		var n string
		if err := names.Scan(&n); err != nil {
			t.Fatal(err)
		}
		all = append(all, n)
	}
	names.Close()
	for _, n := range all {
		cols, err := s.DB().Query("SELECT name FROM pragma_table_info(?)", n)
		if err != nil {
			t.Fatal(err)
		}
		for cols.Next() {
			var c string
			cols.Scan(&c)
			schema[n] = append(schema[n], c)
		}
		cols.Close()
	}
	in := map[string]table{}
	for _, tb := range tables {
		if _, twice := in[tb.name]; twice {
			t.Errorf("%s is in the file twice", tb.name)
		}
		in[tb.name] = tb
		if schema[tb.name] == nil {
			t.Errorf("%s is in the file and not in the schema", tb.name)
		}
		for _, c := range tb.bulky {
			if !slices.Contains(schema[tb.name], c) {
				t.Errorf("%s has no column %s", tb.name, c)
			}
		}
		if (len(tb.bulky) > 0) != slices.Contains(fillOrder, tb.name) {
			t.Errorf("%s: a table is in fillOrder when, and only when, it has long records", tb.name)
		}
		if tb.what == "" {
			t.Errorf("%s has no line saying what it is", tb.name)
		}
	}
	for n := range leftOut {
		if schema[n] == nil || in[n].name != "" {
			t.Errorf("%s is left out, and is not in the schema or is in the file too", n)
		}
	}
	for n, cols := range schema {
		for _, c := range []string{"chat_id", "turn_id", "work_chat_id", "request_id"} {
			if slices.Contains(cols, c) && in[n].name == "" && leftOut[n] == "" {
				t.Errorf("table %s has a %s column and is neither in the debug file nor left out with a reason: add it to tables or leftOut in debugfile.go", n, c)
			}
		}
	}
}

func TestTheRouteServesAFileToTheChatsOwnPersonOnly(t *testing.T) {
	one, two := stores(t)
	asked, _, _, _ := aChatWithATask(t, one)
	h := Routes(Options{MaxMB: 8})[0].Handle
	get := func(s *tenant.Store, id string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/v1/chats/"+id+"/debug", nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h(w, r, api.Call{Store: s})
		return w
	}
	w := get(one, asked)
	if w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("the route answered %d: %s", w.Code, w.Body)
	}
	if d := w.Header().Get("Content-Disposition"); !strings.HasPrefix(d, "attachment; filename=keystone-chat-"+asked[:8]+"-debug-") || !strings.HasSuffix(d, ".json") {
		t.Errorf("the file is served as %q", d)
	}
	if w.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" || w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("the file's headers are %v", w.Header())
	}
	// Another person has no such chat, and neither has anyone a chat that
	// was never made.
	for _, w := range []*httptest.ResponseRecorder{get(two, asked), get(one, "0123456789abcdef")} {
		if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "Aquarium") {
			t.Errorf("a chat that is not the person's answered %d: %s", w.Code, w.Body)
		}
	}
}

func TestAnIncognitoChatHasNoDebugFile(t *testing.T) {
	s, _ := stores(t)
	asked, work, _, _ := aChatWithATask(t, s)
	// The task's own chat is incognito: the chat it was started from has no
	// file either, since the file would hold it.
	exec(t, s, "INSERT INTO memory_chats(chat_id, incognito, changed_at) VALUES(?, 1, ?)", work, at)
	for _, id := range []string{work, asked} {
		if _, err := Build(context.Background(), s.DB(), id, Options{MaxMB: 8}, when); !errors.Is(err, ErrIncognito) {
			t.Errorf("building the file of %s gave %v, want ErrIncognito", id, err)
		}
	}
	r := httptest.NewRequest("GET", "/api/v1/chats/"+asked+"/debug", nil)
	r.SetPathValue("id", asked)
	w := httptest.NewRecorder()
	Routes(Options{MaxMB: 8})[0].Handle(w, r, api.Call{Store: s})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"incognito"`) || strings.Contains(w.Body.String(), "Aquarium") {
		t.Errorf("the route answered %d: %s", w.Code, w.Body)
	}
}

func TestTheOptionsAreReadAndChecked(t *testing.T) {
	get := func(v string, ok bool) func(string) (string, bool) {
		return func(key string) (string, bool) { return v, ok && key == SettingMaxMB }
	}
	if o, err := ReadOptions(get(" 64 ", true)); err != nil || o.MaxMB != 64 {
		t.Errorf("64 read as %+v, %v", o, err)
	}
	for _, bad := range []string{"", "0", "-1", "many", "4096"} {
		if _, err := ReadOptions(get(bad, true)); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	if _, err := ReadOptions(get("64", false)); err == nil {
		t.Error("a missing setting was taken")
	}
}
