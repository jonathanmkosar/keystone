// Package debugfile makes a chat's debug file: one JSON file with everything
// Keystone holds about one chat, for finding out why a reply or a task went
// the way it did (decision 1024, docs/architecture/debug-file.md).
//
// The file is the rows of the tenant's own tables that belong to the chat,
// as they are stored: its messages on every branch, its turns with what
// each was sent with and how it ended, what each model call was built from,
// the research tasks, sub-agents and background tasks started from it, and
// the audit log's entries for all of them, which hold what each model call
// and tool call was sent and what came back (fixed rule 4). The chats those
// tasks worked in are in the file too, since that is where their work is.
//
// It is made for the person whose chat it is, from their own session, and
// reads their store alone. Keys and tokens are taken out of every value
// with the audit log's scrubber, and a file's bytes are left out with their
// size given. Where a person was is left out, and an incognito chat has no
// debug file: it keeps no record.
//
// tables is the whole list of what goes in, and leftOut what does not and
// why. A test reads the schema and fails when a table that names a chat, a
// turn or a request is in neither, so a new table is decided on purpose.
package debugfile

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"keystone/internal/audit"
)

// SettingMaxMB is the setting Options are read from.
const SettingMaxMB = "chats.debug_file_max_mb"

// Options are what a debug file is made with.
type Options struct {
	// MaxMB is about the most megabytes a file holds
	// (chats.debug_file_max_mb). A chat's own rows are always whole; the
	// long records, such as what each model call was sent, are kept from
	// the newest back until the file is full, and the file says what was
	// left out.
	MaxMB int `json:"max_mb"`
}

// ReadOptions reads the options from wherever setting values are kept.
func ReadOptions(get func(key string) (string, bool)) (Options, error) {
	s, ok := get(SettingMaxMB)
	if !ok {
		return Options{}, fmt.Errorf("the %s setting is missing", SettingMaxMB)
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return Options{}, fmt.Errorf("%s: %w", SettingMaxMB, err)
	}
	o := Options{MaxMB: n}
	return o, o.Check()
}

// Check refuses options no file could be made under.
func (o Options) Check() error {
	if o.MaxMB < 1 || o.MaxMB > 2048 {
		return errors.New(SettingMaxMB + " must be from 1 to 2048")
	}
	return nil
}

var (
	// ErrNotFound says the chat is not in this tenant's record.
	ErrNotFound = errors.New("debugfile: there is no such chat")
	// ErrIncognito says the chat, or a chat one of its tasks worked in, is
	// incognito. It keeps no record, so nothing of it is handed out as a
	// file either.
	ErrIncognito = errors.New("debugfile: an incognito chat has no debug file")
)

// The rows a file holds are found from one value, ?1: the ids of the file's
// chats as a JSON list. These are the sets every table is matched against.
const (
	inChats = "(SELECT value FROM json_each(?1))"
	inTurns = "(SELECT id FROM turns WHERE chat_id IN " + inChats + ")"
	ofTasks = " WHERE chat_id IN " + inChats + " OR work_chat_id IN " + inChats
	// The request ids of everything the chats set off: each turn's, and
	// each task's own with the API call that started it. A model call and
	// a tool call carry the request id of what they were made for.
	inRequests = "(SELECT request_id FROM turns WHERE chat_id IN " + inChats +
		" UNION SELECT request_id FROM research" + ofTasks +
		" UNION SELECT started_request FROM research" + ofTasks +
		" UNION SELECT request_id FROM subagents" + ofTasks +
		" UNION SELECT request_id FROM jobs" + ofTasks +
		" UNION SELECT started_request FROM jobs" + ofTasks + ")"
	inJobs      = "(SELECT id FROM jobs" + ofTasks + ")"
	inArtifacts = "(SELECT id FROM artifacts WHERE chat_id IN " + inChats + ")"
	byChat      = "chat_id IN " + inChats
	byTurn      = "turn_id IN " + inTurns
	// A turn's rows read in the order the turns ran.
	turnOrder = "(SELECT seq FROM turns WHERE turns.id = turn_id)"
)

// table is one table of the file: which rows of it belong to the chats, the
// order they are written in, and what the table is, in a line a reader of
// the file is given.
type table struct {
	name, what   string
	where, order string
	// bulky names the columns that hold long records. They are kept from
	// the newest row back while the file has room.
	bulky []string
	// leaves says which rows the where clause leaves out, when it does.
	leaves string
}

// tables is everything a debug file holds, in the order it is written.
var tables = []table{
	{name: "chats", what: "The chats in this file: the one asked for first, then the chats its tasks worked in.", where: "id IN " + inChats, order: "seq"},
	{name: "messages", what: "Every message on every branch. content is the message as the model seam has it: text, tool calls and tool results. parent_id and current_child give the tree; an edit or a retry is another child of the same parent.", where: byChat, order: "id"},
	{name: "turns", what: "One row for each message sent and the reply to it. input is the body the turn was sent with, model the model that answered, error why it failed, route_* what Auto chose.", where: byChat, order: "seq"},
	{name: "turn_messages", what: "Which turn wrote each message, with the model, why it stopped, tokens and cost.", where: byTurn, order: "message_id"},
	{name: "turn_events", what: "What each turn streamed to the page, in order: steps, tool calls and results, usage, errors, the end.", where: byTurn + " AND name NOT IN ('text', 'thinking')", order: turnOrder + ", seq",
		leaves: "the text and thinking events, which stream a reply a few words at a time; the words are in messages"},
	{name: "turn_contexts", what: "What each model call of a turn was built from, part by part with tokens: instructions, tools, profile, recalled items, summary, earlier turns sent and left out.", where: byTurn, order: turnOrder + ", step", bulky: []string{"record"}},
	{name: "turn_recall", what: "What each turn recalled from the knowledge store.", where: byTurn, order: turnOrder, bulky: []string{"record"}},
	{name: "upload_calls", what: "Which uploaded files each model call was given, and how.", where: byTurn, order: turnOrder + ", step", bulky: []string{"record"}},
	{name: "router_verdicts", what: "What the model router decided for a turn on Auto, and why.", where: byTurn + " OR request_id IN " + inRequests, order: "created_at, id"},
	{name: "tool_approvals", what: "Each tool call that asked for approval: the tool, its input, why it asked, and the answer.", where: byChat, order: "asked_at, id"},
	{name: "skill_loads", what: "The skills the turns loaded, with their words as they were.", where: byChat, order: "seq"},
	{name: "skill_offers", what: "Each of the person's turns that was looked at for a job they ask for again, and the skill offered from it. none found nothing.", where: byChat, order: "seq"},
	{name: "hook_runs", what: "Each tool call one of the person's hooks stopped or noted.", where: byChat, order: "seq"},
	{name: "turn_steers", what: "Messages the person sent while a turn worked: how each was to be taken, and what became of it.", where: byChat, order: "seq"},
	{name: "done_things", what: "What the turns' tools said they changed, and whether it was undone. data is what the way back was given.", where: byChat, order: "seq"},
	{name: "fixes", what: "What went wrong in these chats and what was done about it: how it was noticed, the person's note, where the fault was and the fix.", where: byChat, order: "seq"},
	{name: "fix_cases", what: "The cases the fixes keep: a request, and what the reply to it must hold.", where: "fix_id IN (SELECT id FROM fixes WHERE " + byChat + ")", order: "seq"},
	{name: "tool_outside", what: "The turns in which a tool read content from outside Keystone.", where: byChat, order: "at"},
	{name: "research", what: "Research tasks started from these chats, or working in them. question is what was asked, chat_context the end of the starting chat that was sent with it, plan the parts, report the result, error why it failed.", where: "chat_id IN " + inChats + " OR work_chat_id IN " + inChats, order: "seq"},
	{name: "research_proposals", what: "Research the agent proposed in a turn.", where: byChat, order: "created_at"},
	{name: "subagents", what: "Sub-agents started from these chats, or working in them: the task each was given, its context, result and error.", where: "chat_id IN " + inChats + " OR work_chat_id IN " + inChats, order: "seq"},
	{name: "jobs", what: "Background tasks started from these chats, or working in them.", where: "chat_id IN " + inChats + " OR work_chat_id IN " + inChats, order: "seq"},
	{name: "job_events", what: "What each background task reported as it went.", where: "job_id IN " + inJobs, order: "job_id, seq"},
	{name: "schedule_runs", what: "Runs of a scheduled task that wrote in these chats.", where: byChat, order: "seq"},
	{name: "wiki_runs", what: "Wiki upkeep runs that wrote in these chats.", where: byChat, order: "at"},
	{name: "unattended_runs", what: "The budget of each task that ran with nobody watching.", where: "request_id IN " + inRequests, order: "created_at"},
	{name: "unattended_notices", what: "Each time a call of an unattended run was refused or a model stood in.", where: "request_id IN " + inRequests + " OR " + byTurn, order: "seq"},
	{name: "chat_summaries", what: "The summaries older turns were compacted into.", where: byChat, order: "id", bulky: []string{"text"}},
	{name: "chat_recaps", what: "The chat's recap: summary, topics and decisions.", where: byChat, order: "chat_id"},
	{name: "chat_pins", what: "Messages pinned so they are never dropped from context.", where: byChat, order: "chat_id"},
	{name: "chat_skips", what: "Items the person took out of the next turn.", where: byChat, order: "chat_id"},
	{name: "chat_attachments", what: "Chats attached to these, and handoffs.", where: byChat, order: "seq"},
	{name: "chat_connectors", what: "Connectors switched on or off for the chat.", where: byChat, order: "chat_id"},
	{name: "chat_shared_connectors", what: "Shared connectors switched on or off for the chat.", where: byChat, order: "chat_id"},
	{name: "chat_styles", what: "The chat's style.", where: byChat, order: "chat_id"},
	{name: "chat_thinking", what: "The chat's thinking level.", where: byChat, order: "chat_id"},
	{name: "memory_chats", what: "Whether the chat is incognito.", where: byChat, order: "chat_id"},
	{name: "memory_passes", what: "The memory pass after each turn: what it kept and why not.", where: byChat, order: "seq"},
	{name: "project_chats", what: "The project the chat is in.", where: byChat, order: "chat_id"},
	{name: "share_links", what: "The chat's share links. A link's token is never in this file.", where: byChat, order: "created_at"},
	{name: "chat_files", what: "The names of the files the chat holds.", where: byChat, order: "chat_id, name"},
	{name: "uploads", what: "Files uploaded to the chat. text is the words read from one; its bytes are not in this file.", where: byChat, order: "created_at", bulky: []string{"text"}},
	{name: "artifacts", what: "The chat's artifacts.", where: byChat, order: "created_at"},
	{name: "artifact_versions", what: "Each artifact's versions, without their content.", where: "artifact_id IN " + inArtifacts, order: "artifact_id, version"},
	{name: "usage_records", what: "One row for each model call: model, tokens, cost, time taken, outcome.", where: "request_id IN " + inRequests, order: "id"},
	{name: "audit_log", what: "Every model call, tool call and API call made for these chats. For a model call, sent is the whole request the model was given and received what it returned; for a tool call, its input and its result. Rows with one request_id belong to one turn or task: match it to turns.request_id, research.request_id or subagents.request_id.",
		where: "request_id IN " + inRequests + " OR (kind = 'api' AND (action NOT LIKE 'GET %' OR outcome IN ('refused', 'error')) AND EXISTS (SELECT 1 FROM json_each(?1) WHERE instr(audit_log.action, '/chats/' || value) > 0))", order: "id", bulky: []string{"sent", "received"},
		leaves: "the page's own reads of the chat, which are the GET calls that were answered; one that was refused or failed is kept"},
}

// fillOrder is the order the bulky tables are given room in: what the
// models were sent and returned first, since that settles most questions.
var fillOrder = []string{"audit_log", "turn_contexts", "chat_summaries", "upload_calls", "turn_recall", "uploads"}

// leftOut are the tables that name a chat, a turn or a request and are not
// in the file, with why. The file says so too.
var leftOut = map[string]string{
	"message_locations": "where the person was when they sent a message is not needed to debug a chat",
	"location_answers":  "where the person was when the agent asked is not needed to debug a chat",
	"imports":           "an import from another app is not a chat's",
	"notify_chats":      "when a chat last sent a notice to the phone is not needed to debug a chat (P22-04)",
	"notify_held":       "a notice quiet hours held for the phone is not needed to debug a chat (P22-04)",
	"import_sources":    "a chat imported from another app is not a Keystone chat",
	"imported_chats":    "a chat imported from another app is not a Keystone chat",
}

// Included is one chat of the file and why it is in it.
type Included struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}

// About is the head of a debug file: what it is and how to read it.
type About struct {
	What     string `json:"what"`
	MadeAt   string `json:"made_at"`
	Keystone string `json:"keystone"`
	Chat     string `json:"chat"`
	// From says what the chat asked for is the work of, when it is a
	// task's own chat. The chat the task was started from is not in the
	// file.
	From    []string   `json:"from,omitempty"`
	Chats   []Included `json:"chats"`
	Removed string     `json:"removed"`
	MaxMB   int        `json:"max_mb"`
	// LeftOut lists what the file does not hold, and why.
	LeftOut []string `json:"left_out"`
	// Reading says what each table is, in the order they are written.
	Reading []string `json:"reading"`
}

// Table is one table's rows, each a JSON object with the table's columns in
// their own order.
type Table struct {
	Name string
	Rows [][]byte
}

// File is a debug file before it is written out.
type File struct {
	About  About
	Tables []Table
}

// Build makes the debug file of one chat from the tenant's database. Every
// row is read at one moment. ErrNotFound means the tenant has no such chat,
// and ErrIncognito that the chat keeps no record.
func Build(ctx context.Context, db *sql.DB, chatID string, o Options, now time.Time) (File, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return File{}, fmt.Errorf("debugfile: %w", err)
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM chats WHERE id = ?", chatID).Scan(&n); err != nil {
		return File{}, fmt.Errorf("debugfile: %w", err)
	}
	if n == 0 {
		return File{}, ErrNotFound
	}
	chats, err := chatsOf(ctx, tx, chatID)
	if err != nil {
		return File{}, err
	}
	from, err := fromOf(ctx, tx, chatID)
	if err != nil {
		return File{}, err
	}
	ids := make([]string, len(chats))
	for i, c := range chats {
		ids[i] = c.ID
	}
	list, _ := json.Marshal(ids)
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM memory_chats WHERE incognito = 1 AND chat_id IN "+inChats, string(list)).Scan(&n); err != nil {
		return File{}, fmt.Errorf("debugfile: %w", err)
	}
	if n > 0 {
		return File{}, ErrIncognito
	}

	f := File{About: About{
		What:     "A Keystone chat's debug file: every row Keystone holds about one chat and the chats its tasks worked in, as stored. It is the person's own data. Read about.reading first.",
		MadeAt:   now.UTC().Format(time.RFC3339),
		Keystone: version(),
		Chat:     chatID,
		From:     from,
		Chats:    chats,
		Removed:  "Keys and tokens are taken out and read [removed]. A file's bytes, such as a picture's, are left out and their size is given.",
		MaxMB:    o.MaxMB,
	}}
	f.Tables = make([]Table, len(tables))
	room := int64(o.MaxMB) << 20
	// The tables with no long records first: they are always whole.
	for i, t := range tables {
		f.Tables[i].Name = t.name
		f.About.Reading = append(f.About.Reading, t.name+": "+t.what)
		if len(t.bulky) > 0 {
			continue
		}
		rows, err := rowsOf(ctx, tx, t, string(list), 0)
		if err != nil {
			return File{}, err
		}
		f.Tables[i].Rows = rows
		room -= size(rows)
		if t.leaves != "" {
			f.About.LeftOut = append(f.About.LeftOut, t.name+": "+t.leaves)
		}
	}
	// Then the long records, the newest of each kept while there is room.
	for _, name := range fillOrder {
		i := indexOf(name)
		t := tables[i]
		keepFrom, short, err := fits(ctx, tx, t, string(list), room)
		if err != nil {
			return File{}, err
		}
		rows, err := rowsOf(ctx, tx, t, string(list), keepFrom)
		if err != nil {
			return File{}, err
		}
		f.Tables[i].Rows = rows
		room -= size(rows)
		if t.leaves != "" {
			f.About.LeftOut = append(f.About.LeftOut, t.name+": "+t.leaves)
		}
		if keepFrom > 0 {
			f.About.LeftOut = append(f.About.LeftOut, fmt.Sprintf("%s: %s of the %d oldest rows (%d characters), to keep the file near %d MB; each says how long it was. A larger %s keeps more",
				t.name, strings.Join(t.bulky, " and "), keepFrom, short, o.MaxMB, SettingMaxMB))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(leftOut)) {
		f.About.LeftOut = append(f.About.LeftOut, name+": "+leftOut[name])
	}
	return f, nil
}

// chatsOf is the chat asked for and every chat a task started from it
// worked in, and so on down: a research task's own chat, and the chats of
// its parts.
func chatsOf(ctx context.Context, tx *sql.Tx, chatID string) ([]Included, error) {
	out := []Included{{ID: chatID, Why: "the chat this file was asked for"}}
	seen := map[string]bool{chatID: true}
	for i := 0; i < len(out); i++ {
		for _, q := range []struct{ kind, sql string }{
			{"research task", "SELECT work_chat_id, id, title FROM research WHERE chat_id = ? ORDER BY seq"},
			{"sub-agent", "SELECT work_chat_id, id, title FROM subagents WHERE chat_id = ? ORDER BY seq"},
			{"background task", "SELECT work_chat_id, id, title FROM jobs WHERE chat_id = ? ORDER BY seq"},
		} {
			rows, err := tx.QueryContext(ctx, q.sql, out[i].ID)
			if err != nil {
				return nil, fmt.Errorf("debugfile: %w", err)
			}
			for rows.Next() {
				var work, id, title string
				if err := rows.Scan(&work, &id, &title); err != nil {
					rows.Close()
					return nil, fmt.Errorf("debugfile: %w", err)
				}
				if work == "" || seen[work] {
					continue
				}
				seen[work] = true
				out = append(out, Included{ID: work, Why: fmt.Sprintf("the chat %s %s (%q) worked in, started from chat %s", q.kind, id, title, out[i].ID)})
			}
			if err := rows.Close(); err != nil {
				return nil, fmt.Errorf("debugfile: %w", err)
			}
		}
	}
	return out, nil
}

// fromOf says which tasks the chat asked for is the own chat of.
func fromOf(ctx context.Context, tx *sql.Tx, chatID string) ([]string, error) {
	var out []string
	for _, q := range []struct{ kind, sql string }{
		{"research task", "SELECT id, chat_id FROM research WHERE work_chat_id = ? AND chat_id <> work_chat_id"},
		{"sub-agent", "SELECT id, chat_id FROM subagents WHERE work_chat_id = ? AND chat_id <> work_chat_id"},
		{"background task", "SELECT id, chat_id FROM jobs WHERE work_chat_id = ? AND chat_id <> work_chat_id"},
	} {
		rows, err := tx.QueryContext(ctx, q.sql, chatID)
		if err != nil {
			return nil, fmt.Errorf("debugfile: %w", err)
		}
		for rows.Next() {
			var id, parent string
			if err := rows.Scan(&id, &parent); err != nil {
				rows.Close()
				return nil, fmt.Errorf("debugfile: %w", err)
			}
			out = append(out, fmt.Sprintf("This chat is the one %s %s worked in. It was started from chat %s, which is not in this file; that chat's debug file holds both.", q.kind, id, parent))
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("debugfile: %w", err)
		}
	}
	return out, nil
}

// fits says from which row on a bulky table's long records fit in room,
// counting from the newest back, and how many characters the rows before
// it would have added. Zero means every row fits.
func fits(ctx context.Context, tx *sql.Tx, t table, list string, room int64) (keepFrom int, short int64, err error) {
	lengths := make([]string, len(t.bulky))
	for i, c := range t.bulky {
		lengths[i] = "length(" + c + ")"
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+strings.Join(lengths, " + ")+" FROM "+t.name+" WHERE "+t.where+" ORDER BY "+t.order, list)
	if err != nil {
		return 0, 0, fmt.Errorf("debugfile: %s: %w", t.name, err)
	}
	defer rows.Close()
	var sizes []int64
	for rows.Next() {
		var n sql.NullInt64
		if err := rows.Scan(&n); err != nil {
			return 0, 0, fmt.Errorf("debugfile: %s: %w", t.name, err)
		}
		sizes = append(sizes, n.Int64)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("debugfile: %s: %w", t.name, err)
	}
	keepFrom = len(sizes)
	for keepFrom > 0 && sizes[keepFrom-1] <= room {
		keepFrom--
		room -= sizes[keepFrom]
	}
	for _, n := range sizes[:keepFrom] {
		short += n
	}
	return keepFrom, short, nil
}

// rowsOf reads a table's rows for the chats in list, each as one JSON
// object. The long records of the rows before keepFrom are left out, with
// their length given.
func rowsOf(ctx context.Context, tx *sql.Tx, t table, list string, keepFrom int) ([][]byte, error) {
	rows, err := tx.QueryContext(ctx, "SELECT * FROM "+t.name+" WHERE "+t.where+" ORDER BY "+t.order, list)
	if err != nil {
		return nil, fmt.Errorf("debugfile: %s: %w", t.name, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("debugfile: %s: %w", t.name, err)
	}
	bulky := map[string]bool{}
	for _, c := range t.bulky {
		bulky[c] = true
	}
	var out [][]byte
	vals := make([]any, len(cols))
	into := make([]any, len(cols))
	for i := range vals {
		into[i] = &vals[i]
	}
	for n := 0; rows.Next(); n++ {
		if err := rows.Scan(into...); err != nil {
			return nil, fmt.Errorf("debugfile: %s: %w", t.name, err)
		}
		var b bytes.Buffer
		b.WriteByte('{')
		for i, c := range cols {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(quoted(c))
			b.WriteByte(':')
			if bulky[c] && n < keepFrom && length(vals[i]) > 0 {
				b.Write(quoted(fmt.Sprintf("[left out to keep the file small: %d characters]", length(vals[i]))))
				continue
			}
			b.Write(value(vals[i]))
		}
		b.WriteByte('}')
		out = append(out, b.Bytes())
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("debugfile: %s: %w", t.name, err)
	}
	return out, nil
}

// fileData is a block's bytes inside JSON text: a picture or a document as
// the model seam carries it, in base64.
var fileData = regexp.MustCompile(`"data":\s*"[A-Za-z0-9+/=_-]{200,}"`)

// value is one stored value as JSON. Text that is itself a JSON object or
// list, as a message's content and a model call's request are, is written
// as that JSON, so it reads as what it is and not as one long string. Keys
// and tokens are taken out of all text, and a file's bytes are left out.
func value(v any) []byte {
	switch x := v.(type) {
	case nil:
		return []byte("null")
	case []byte:
		return quoted(fmt.Sprintf("[%d bytes]", len(x)))
	case string:
		x = audit.Scrub(x)
		if t := strings.TrimSpace(x); (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && json.Valid([]byte(t)) {
			t = fileData.ReplaceAllStringFunc(t, func(m string) string {
				return fmt.Sprintf(`"data":"[file data left out: %d characters]"`, len(m)-len(`"data":""`))
			})
			var b bytes.Buffer
			if json.Compact(&b, []byte(t)) == nil {
				return b.Bytes()
			}
		}
		return quoted(x)
	case time.Time:
		return quoted(x.UTC().Format(time.RFC3339Nano))
	}
	b, err := json.Marshal(v)
	if err != nil {
		return quoted(fmt.Sprint(v))
	}
	return b
}

// length is how long a stored value is, for the note that stands in for one
// left out.
func length(v any) int {
	switch x := v.(type) {
	case string:
		return len([]rune(x))
	case []byte:
		return len(x)
	}
	return 0
}

// quoted is s as a JSON string, with <, > and & left as they are.
func quoted(s string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}

func size(rows [][]byte) int64 {
	var n int64
	for _, r := range rows {
		n += int64(len(r)) + 2
	}
	return n
}

func indexOf(name string) int {
	for i, t := range tables {
		if t.name == name {
			return i
		}
	}
	panic("debugfile: " + name + " is in fillOrder and not in tables")
}

// Encode writes the file out as JSON a person can read and a tool can
// search: the head indented, then each table with one row to a line.
func Encode(f File) []byte {
	var b bytes.Buffer
	about, _ := json.MarshalIndent(f.About, " ", " ")
	b.WriteString("{\n \"about\": ")
	b.Write(about)
	b.WriteString(",\n \"tables\": {\n")
	for i, t := range f.Tables {
		b.WriteString("  ")
		b.Write(quoted(t.Name))
		b.WriteString(": [")
		for j, r := range t.Rows {
			if j > 0 {
				b.WriteByte(',')
			}
			b.WriteString("\n   ")
			b.Write(r)
		}
		if len(t.Rows) > 0 {
			b.WriteString("\n  ")
		}
		b.WriteByte(']')
		if i < len(f.Tables)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(" }\n}\n")
	return b.Bytes()
}

// version is the build of the binary, from what Go records in it.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	v := info.Main.Version
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 12 {
			v = strings.TrimSpace(v + " " + s.Value[:12])
		}
	}
	if v == "" {
		v = "unknown"
	}
	return v
}
