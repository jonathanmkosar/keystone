package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jonathanmkosar/keystone/internal/adapters"
	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/knowledge/memory"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/project"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/signin"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools/approval"
	"github.com/jonathanmkosar/keystone/internal/turn"
	"github.com/jonathanmkosar/keystone/settings"
)

// Location when the agent needs it (P10-08), added to the "location" check
// as lines of its own. On the real server, with the shipped settings and
// the server's own tools, on a throwaway folder, with two invented people
// and one local model that asks for get_location:
//
//  1. A new person's first get_location asks, with the reason policy;
//     "Allow for my account" stores always, and the page's position,
//     rounded by the server, is the result; the next call asks nothing.
//  2. "Don't allow" refuses the call, and no page is asked.
//  3. A turn no page follows never waits: it answers from the last known
//     position at once, with location.timeout far longer.
//  4. Once older than location.keep_for, the last known position is not
//     used, and is gone.
//  5. Every read is in the audit log, rounded; the exact position nowhere.
//  6. Fixed rule 1: the other person, with the right ids, cannot answer.
//
// And from the source and the registry: the browser is asked in two places
// only, the composer's tap and the answer to a pending request; the
// composer's control is behind location.composer_control; the memory pass
// reads the reply with the positions taken out; get_location asks by
// default; the settings are in the registry; the Node tests pass.

// Location when the agent needs it has a doc of its own.
func init() {
	componentDocs["internal/turn/getlocation.go"] = "docs/architecture/location.md"
	componentDocs["web/app/src/locationAsk.ts"] = "docs/architecture/location.md"
}

// Invented, for a throwaway folder only; the point is in the open Atlantic.
const (
	demandPassword      = "an invented phrase for the location on demand check"
	demandOtherPassword = "another invented phrase for the location on demand check"
	demandAsk           = "Is it windy where I am?"
	demandRounded       = "12.35, -45.68 (rounded to about 1 km)"
	demandWaitUp        = 10 * time.Second
)

var demandModel = models.Model{
	Name: "demand-local", Label: "Demand Local", Adapter: models.AdapterChatCompletions, Endpoint: "http://localhost:8086/v1",
	ProviderModel: "small-1", ContextWindow: 16384, OutputLimit: 1024, Class: models.ClassLocal,
}

// demandAsker calls get_location for each message, then answers. While hold
// is set, a call waits for it to close before it answers.
type demandAsker struct {
	mu   sync.Mutex
	n    int
	hold chan struct{}
}

func (p *demandAsker) build(models.Model, string) (seam.Provider, error) { return p, nil }

func (p *demandAsker) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	p.mu.Lock()
	p.n++
	n, hold := p.n, p.hold
	p.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	resp := seam.Response{Model: req.Model, StopReason: seam.StopEnd, Usage: seam.Usage{InputTokens: 100, OutputTokens: 5},
		Message: seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: "A light breeze."}}}}
	if last := req.Messages[len(req.Messages)-1]; len(seam.ToolCalls(seam.Message{Blocks: last.Blocks})) == 0 && !hasResult(last) {
		resp.StopReason = seam.StopToolCall
		resp.Message.Blocks = []seam.Block{{Type: seam.BlockToolCall, ID: fmt.Sprintf("call_where_%d", n), Name: turn.ToolGetLocation, Input: json.RawMessage(`{}`)}}
	}
	events, err := seam.Events(resp)
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

func hasResult(m seam.Message) bool {
	for _, b := range m.Blocks {
		if b.Type == seam.BlockToolResult {
			return true
		}
	}
	return false
}

// demand is one run of the check.
type demand struct {
	w            *walker
	in           *tenant.Install
	person       string
	token, other string
	reg          []settings.Setting
	asker        *demandAsker
}

func (d *demand) with(f func(s *tenant.Store) error) error {
	s, err := d.in.Store(d.person)
	if err != nil {
		return err
	}
	defer s.Close()
	return f(s)
}

func (d *demand) set(key, value string) error {
	return d.with(func(s *tenant.Store) error {
		return tenantsettings.Set(context.Background(), s, d.reg, tenantsettings.Person, key, value)
	})
}

// send sends a message under ctx and reads its stream to the end.
func (d *demand) send(ctx context.Context, chatID string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(turn.SendBody{Text: demandAsk})
	r := httptest.NewRequest("POST", api.Prefix+"chats/"+chatID+"/turns", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: api.CookieName, Value: d.token})
	rec := httptest.NewRecorder()
	d.w.h.ServeHTTP(rec, r.WithContext(ctx))
	return rec
}

func (d *demand) newChat() (string, error) {
	var made turn.ChatReply
	rec := d.w.request("POST", api.Prefix+"chats", d.token, "", nil)
	if rec.Code != http.StatusCreated {
		return "", fmt.Errorf("making a chat answered %d: %s", rec.Code, rec.Body.String())
	}
	err := json.Unmarshal(rec.Body.Bytes(), &made)
	return made.Chat.ID, err
}

// played is what the stand-in page did while a turn ran.
type played struct {
	asked    []string // the tools whose calls asked
	requests int      // the location requests it answered
}

// playPage stands for the person's open page while a turn of the chat
// runs: each call that asks is answered with how ("account", "approve" or
// "decline"), and each pending location request with an exact position,
// which the server must round. It stops when stop is closed.
func (d *demand) playPage(chatID, how string, stop <-chan struct{}) <-chan played {
	out := make(chan played, 1)
	go func() {
		var got played
		answered := map[string]bool{}
		defer func() { out <- got }()
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
			d.with(func(s *tenant.Store) error {
				var id, turnID, tool string
				if s.DB().QueryRow("SELECT id, turn_id, tool FROM tool_approvals WHERE chat_id = ? AND status = 'pending' LIMIT 1", chatID).Scan(&id, &turnID, &tool) == nil {
					got.asked = append(got.asked, tool)
					answer := how
					if how == "account" {
						d.w.request("PUT", api.Prefix+"tools/"+tool+"/policy", d.token, `{"policy":"always"}`, nil)
						answer = "approve"
					}
					d.w.request("POST", api.Prefix+"chats/"+chatID+"/turns/"+turnID+"/approvals/"+id+"/"+answer, d.token, "", nil)
				}
				rows, err := s.DB().Query("SELECT e.data FROM turn_events e JOIN turns t ON t.id = e.turn_id WHERE t.chat_id = ? AND e.name = ?", chatID, turn.EventLocationRequest)
				if err != nil {
					return nil
				}
				var pending []turn.LocationRequest
				for rows.Next() {
					var raw string
					var lr turn.LocationRequest
					if rows.Scan(&raw) == nil && json.Unmarshal([]byte(raw), &lr) == nil {
						if lr.Status != turn.LocationPending {
							answered[lr.ID] = true
						} else if !answered[lr.ID] {
							pending = append(pending, lr)
						}
					}
				}
				rows.Close()
				for _, lr := range pending {
					answered[lr.ID] = true
					got.requests++
					d.w.request("POST", api.Prefix+"chats/"+chatID+"/turns/"+lr.TurnID+"/location", d.token, `{"request":"`+lr.ID+`","latitude":12.345678,"longitude":-45.678912}`, nil)
				}
				return nil
			})
		}
	}()
	return out
}

// turnWith sends one message on a page that answers with how, and returns
// the get_location result the model read, what the page did, and the turn.
func (d *demand) turnWith(how string) (string, played, string, error) {
	chatID, err := d.newChat()
	if err != nil {
		return "", played{}, "", err
	}
	stop := make(chan struct{})
	page := d.playPage(chatID, how, stop)
	ctx, cancel := context.WithTimeout(context.Background(), demandWaitUp)
	rec := d.send(ctx, chatID)
	cancel()
	close(stop)
	got := <-page
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "event: end") {
		return "", got, "", fmt.Errorf("sending a message answered %d: %s", rec.Code, rec.Body.String())
	}
	return resultOf(rec.Body.String()), got, rec.Header().Get("X-Turn-Id"), nil
}

// resultOf is the text of the last tool_result event of a stream.
func resultOf(stream string) string {
	var text string
	for _, line := range strings.Split(stream, "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var r turn.ToolResultEvent
		if json.Unmarshal([]byte(line[6:]), &r) == nil && r.ID != "" && len(r.Content) > 0 {
			text = seam.Text(seam.Message{Blocks: r.Content})
		}
	}
	return text
}

// noPage runs one turn that no page follows: the stream is left as soon as
// the turn runs, and the model answers only then. It returns the result and
// how long the turn took from then.
func (d *demand) noPage() (string, time.Duration, []string, error) {
	chatID, err := d.newChat()
	if err != nil {
		return "", 0, nil, err
	}
	hold := make(chan struct{})
	d.asker.mu.Lock()
	d.asker.hold = hold
	d.asker.mu.Unlock()
	defer func() {
		d.asker.mu.Lock()
		d.asker.hold = nil
		d.asker.mu.Unlock()
	}()
	ctx, cancel := context.WithCancel(context.Background())
	left := make(chan struct{})
	go func() {
		d.send(ctx, chatID)
		close(left)
	}()
	var turnID string
	deadline := time.Now().Add(demandWaitUp)
	for turnID == "" && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		d.with(func(s *tenant.Store) error {
			return s.DB().QueryRow("SELECT id FROM turns WHERE chat_id = ? AND status = 'running'", chatID).Scan(&turnID)
		})
	}
	cancel()
	<-left
	if turnID == "" {
		close(hold)
		return "", 0, nil, errors.New("the turn no page follows never started")
	}
	began := time.Now()
	close(hold)
	var status string
	var names []string
	var result string
	for time.Now().Before(began.Add(demandWaitUp)) {
		time.Sleep(20 * time.Millisecond)
		d.with(func(s *tenant.Store) error {
			return s.DB().QueryRow("SELECT status FROM turns WHERE id = ?", turnID).Scan(&status)
		})
		if status != turn.StatusRunning && status != turn.StatusQueued {
			break
		}
	}
	took := time.Since(began)
	err = d.with(func(s *tenant.Store) error {
		rows, err := s.DB().Query("SELECT name, data FROM turn_events WHERE turn_id = ? ORDER BY seq", turnID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name, data string
			if err := rows.Scan(&name, &data); err != nil {
				return err
			}
			names = append(names, name)
			if name == turn.EventToolResult {
				result = resultOf("data: " + data)
			}
		}
		return rows.Err()
	})
	return result, took, names, err
}

func locationOnDemandProblems(root string) []string {
	problems, err := locationDemandServer()
	if err != nil {
		problems = append(problems, "location on demand: "+err.Error())
	}
	problems = append(problems, locationDemandSourceProblems(root)...)
	problems = append(problems, locationDemandSettingsProblems()...)
	return append(problems, locationDemandTestProblems(root)...)
}

func locationDemandServer() ([]string, error) {
	var problems []string
	say := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	ctx := context.Background()

	reg, err := settings.Registry()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "keystone-location-demand-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, err := tenant.OpenWithKeeper(dir, secrets.NewMemoryKeeper())
	if err != nil {
		return nil, err
	}
	o, err := signin.Defaults()
	if err != nil {
		return nil, err
	}
	person, err := in.Create("Location Demand Check Person")
	if err != nil {
		return nil, err
	}
	other, err := in.Create("Location Demand Check Other Person")
	if err != nil {
		return nil, err
	}
	d := &demand{in: in, person: person.ID, reg: reg, asker: &demandAsker{}}
	err = d.with(func(s *tenant.Store) error {
		if err := signin.SetPassword(s, demandPassword, o); err != nil {
			return err
		}
		for key, value := range map[string]string{turn.KeyTitleAuto: "false", turn.KeyRecap: "false", memory.SettingOn: "false"} {
			if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, key, value); err != nil {
				return err
			}
		}
		lim, err := adapters.Limits(reg)
		if err != nil {
			return err
		}
		return models.Add(ctx, s, lim, demandModel)
	})
	if err != nil {
		return nil, err
	}
	so, err := in.Store(other.ID)
	if err != nil {
		return nil, err
	}
	err = signin.SetPassword(so, demandOtherPassword, o)
	so.Close()
	if err != nil {
		return nil, err
	}

	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	d.w = &walker{log: &bytes.Buffer{}}
	c.Install, c.Log = in, d.w.log
	c.Adapters = adapters.Set{models.AdapterChatCompletions: d.asker.build}
	var stop func()
	if d.w.h, stop, err = app.Open(c); err != nil {
		return nil, err
	}
	defer stop()
	var rec *httptest.ResponseRecorder
	if d.token, rec = d.w.signIn(person.ID, demandPassword); d.token == "" {
		return nil, fmt.Errorf("the invented person cannot sign in through the API: status %d", rec.Code)
	}
	if d.other, rec = d.w.signIn(other.ID, demandOtherPassword); d.other == "" {
		return nil, fmt.Errorf("the other invented person cannot sign in through the API: status %d", rec.Code)
	}

	// get_location is the server's own tool, and asks by default.
	var listed turn.ToolsReply
	if rec := d.w.request("GET", api.Prefix+"tools", d.token, "", nil); json.Unmarshal(rec.Body.Bytes(), &listed) != nil {
		return nil, fmt.Errorf("listing the tools answered %d", rec.Code)
	}
	found := false
	for _, t := range listed.Tools {
		if t.Name == turn.ToolGetLocation {
			found = true
			if t.Default != string(approval.Ask) || t.Policy != string(approval.Ask) || !t.ReadOnly || !t.Inside {
				say("a new person's get_location is %+v, want it to ask by default", t)
			}
		}
	}
	if !found {
		say("the server's tools have no %s", turn.ToolGetLocation)
	}

	// 1. Asked once, for the account.
	result, page, turnID, err := d.turnWith("account")
	if err != nil {
		return nil, err
	}
	if !slices.Equal(page.asked, []string{turn.ToolGetLocation}) || page.requests != 1 {
		say("a new person's first get_location asked %v and sent the page %d requests, want one card and one request", page.asked, page.requests)
	}
	if !strings.Contains(result, demandRounded) || !strings.Contains(result, "just now") {
		say("with the page's answer get_location gave %q", result)
	}
	result, page, _, err = d.turnWith("")
	if err != nil {
		return nil, err
	}
	if len(page.asked) != 0 || page.requests != 1 || !strings.Contains(result, demandRounded) {
		say("after Allow for my account the next call asked %v, sent %d requests and gave %q", page.asked, page.requests, result)
	}

	// 6. The other person, with the right ids.
	chatOf := ""
	d.with(func(s *tenant.Store) error {
		return s.DB().QueryRow("SELECT chat_id FROM turns WHERE id = ?", turnID).Scan(&chatOf)
	})
	if rec := d.w.request("POST", api.Prefix+"chats/"+chatOf+"/turns/"+turnID+"/location", d.other, `{"request":"0000000000000000","latitude":1,"longitude":1}`, nil); rec.Code != http.StatusNotFound {
		say("the other person's answer to the person's turn answered %d, want 404", rec.Code)
	}

	// 5. Every read is in the audit log, rounded, and the exact position is
	// nowhere in it.
	err = d.with(func(s *tenant.Store) error {
		entries, err := audit.List(ctx, s, audit.Filter{Kind: audit.KindTool})
		if err != nil {
			return err
		}
		var started, ended int
		for _, e := range entries {
			if e.Action != turn.ToolGetLocation {
				continue
			}
			if e.Outcome == audit.OutcomeStarted {
				started++
			} else if strings.Contains(e.Received, demandRounded) {
				ended++
			}
			if strings.Contains(e.Sent+e.Received, "12.3456") || strings.Contains(e.Sent+e.Received, "45.6789") {
				say("the audit log holds the exact position")
			}
		}
		if started != 2 || ended != 2 {
			say("the two reads are in the audit log as %d starts and %d rounded ends", started, ended)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// 2. Don't allow: refused, and no page is asked.
	if rec := d.w.request("DELETE", api.Prefix+"tools/"+turn.ToolGetLocation+"/policy", d.token, "", nil); rec.Code != http.StatusOK {
		return nil, fmt.Errorf("putting get_location back to its default answered %d", rec.Code)
	}
	result, page, _, err = d.turnWith("decline")
	if err != nil {
		return nil, err
	}
	if !slices.Equal(page.asked, []string{turn.ToolGetLocation}) || page.requests != 0 || strings.Contains(result, demandRounded) {
		say("Don't allow asked %v, sent the page %d requests and gave %q", page.asked, page.requests, result)
	}

	// 3. No page: the last known position, at once.
	if rec := d.w.request("PUT", api.Prefix+"tools/"+turn.ToolGetLocation+"/policy", d.token, `{"policy":"always"}`, nil); rec.Code != http.StatusOK {
		return nil, fmt.Errorf("allowing get_location answered %d", rec.Code)
	}
	if err := d.set(turn.KeyLocationTimeout, "60s"); err != nil {
		return nil, err
	}
	result, took, names, err := d.noPage()
	if err != nil {
		return nil, err
	}
	switch {
	case slices.Contains(names, turn.EventLocationRequest):
		say("a turn no page follows sent a location request")
	case took > 5*time.Second:
		say("a turn no page follows took %s, with location.timeout at 60s: it waited", took)
	case !strings.Contains(result, demandRounded) || !strings.Contains(result, "the last position Keystone knew") || !strings.Contains(result, "no page of theirs has this chat open"):
		say("a turn no page follows gave %q, want the last known position", result)
	}

	// 4. Older than location.keep_for, it is not used, and is gone.
	if err := d.set(turn.KeyLocationKeepFor, "1s"); err != nil {
		return nil, err
	}
	time.Sleep(1100 * time.Millisecond)
	if result, _, _, err = d.noPage(); err != nil {
		return nil, err
	}
	if strings.Contains(result, demandRounded) {
		say("a last known position older than location.keep_for was used: %q", result)
	}
	err = d.with(func(s *tenant.Store) error {
		var n int
		if err := s.DB().QueryRow("SELECT count(*) FROM location_last").Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			say("a last known position older than location.keep_for is still kept")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	so, err = in.Store(other.ID)
	if err != nil {
		return nil, err
	}
	defer so.Close()
	var n int
	if err := so.DB().QueryRow("SELECT (SELECT count(*) FROM location_last) + (SELECT count(*) FROM location_answers)").Scan(&n); err != nil {
		return nil, err
	}
	if n != 0 {
		say("the other person's database holds %d positions", n)
	}
	return problems, nil
}

// locationDemandSourceProblems: the browser is asked in two places only,
// the composer's tap and the page's answer to a pending request; the
// composer's control is behind location.composer_control; the memory pass
// reads the reply with the positions taken out; get_location asks by
// default.
func locationDemandSourceProblems(root string) []string {
	var problems []string
	src := filepath.Join(root, "web", "app", "src")
	callers := map[string]int{}
	filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !slices.Contains([]string{".ts", ".tsx"}, filepath.Ext(path)) {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if n := strings.Count(string(locationComment.ReplaceAll(raw, nil)), "askPosition("); n > 0 && filepath.Base(path) != "location.ts" {
			callers[filepath.Base(path)] = n
		}
		return nil
	})
	if len(callers) != 2 || callers["LocationControl.tsx"] != 1 || callers["LocationRequests.ts"] != 1 {
		problems = append(problems, fmt.Sprintf("askPosition is called from %v; only the composer's tap (LocationControl.tsx) and the answer to a pending request (LocationRequests.ts) may ask the browser, once each", callers))
	}
	if raw, err := os.ReadFile(filepath.Join(src, "LocationRequests.ts")); err != nil {
		problems = append(problems, "web/app/src/LocationRequests.ts cannot be read: "+err.Error())
	} else {
		c := string(locationComment.ReplaceAll(raw, nil))
		fn, check, call := strings.Index(c, "function answer("), strings.Index(c, "if (!shouldAnswer("), strings.Index(c, "askPosition(")
		if fn < 0 || check < fn || call < check {
			problems = append(problems, "web/app/src/LocationRequests.ts asks the browser somewhere other than in answer, after shouldAnswer: only a pending request this page has not taken may be answered")
		}
	}
	if raw, err := os.ReadFile(filepath.Join(src, "LocationControl.tsx")); err != nil || !bytes.Contains(raw, []byte("shown: !!settings?.on && composer,")) || !bytes.Contains(raw, []byte("composerControlOn(r.settings)")) {
		problems = append(problems, "web/app/src/LocationControl.tsx no longer hides the composer's control behind location.composer_control")
	}
	if raw, err := os.ReadFile(filepath.Join(root, "internal", "turn", "memory.go")); err != nil || !bytes.Contains(raw, []byte("x.Reply = withoutPositions(s, t.ID, x.Reply)")) {
		problems = append(problems, "internal/turn/memory.go no longer takes get_location's positions out of the reply the memory pass reads")
	}
	if approval.DefaultFor(turn.ToolGetLocation, true) != approval.Ask || approval.Default(true) != approval.Always {
		problems = append(problems, "get_location no longer asks until the person allows it, or the default of a tool that only reads changed")
	}
	return problems
}

// locationDemandSettingsProblems: the three settings are in the registry,
// as the spec has them.
func locationDemandSettingsProblems() []string {
	reg, err := settings.Registry()
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	want := []settings.Setting{
		{Key: turn.KeyLocationKeepFor, Type: "duration", Default: "6h", Scope: settings.ScopeTenant},
		{Key: turn.KeyLocationComposerControl, Type: "bool", Default: "false", Scope: settings.ScopeTenant},
		{Key: turn.KeyLocationSweepEvery, Type: "duration", Default: "10m", Scope: settings.ScopeInstall, Restart: true},
	}
	for _, w := range want {
		s, ok := settings.Lookup(reg, w.Key)
		switch {
		case !ok:
			problems = append(problems, w.Key+" is not in the settings registry")
		case s.Type != w.Type || settings.Shipped(s) != w.Default || s.Scope != w.Scope || s.Restart != w.Restart:
			problems = append(problems, fmt.Sprintf("%s is a %s, %s, %s (restart %v); want a %s, %s, %s (restart %v)", w.Key, s.Type, settings.Shipped(s), s.Scope, s.Restart, w.Type, w.Default, w.Scope, w.Restart))
		}
	}
	return problems
}

// locationDemandTestProblems runs web/app/test/locationAsk.test.ts with
// Node's own test runner when Node is on this computer, as the location
// check does for its tests.
func locationDemandTestProblems(root string) []string {
	node, err := exec.LookPath("node")
	if err != nil {
		return nil
	}
	app := filepath.Join(root, "web", "app")
	ver, err := project.Run(app, node, "--version")
	if err != nil || !nodeReadsTypeScript(ver) {
		return nil // the location check says so
	}
	out, err := project.Run(app, node, "--experimental-strip-types", "--test", filepath.Join("test", "locationAsk.test.ts"))
	if err != nil {
		return []string{"the location on demand tests failed (npm test in web/app):\n" + out}
	}
	if !strings.Contains(out, "fail 0") {
		return []string{"the location on demand tests did not report their result:\n" + out}
	}
	return nil
}
