package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/adapters"
	"keystone/internal/api"
	"keystone/internal/app"
	"keystone/internal/audit"
	"keystone/internal/knowledge/memory"
	"keystone/internal/models"
	"keystone/internal/notify"
	"keystone/internal/notify/apnstest"
	"keystone/internal/seam"
	"keystone/internal/secrets"
	"keystone/internal/signin"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/turn"
	"keystone/settings"
)

// Notices on the phone (P22-04). The sender talks to Apple's push service
// over the network; its stand-in is for tests and this check.
func init() {
	componentDocs["internal/notify"] = "docs/architecture/notify.md"
	componentDocs["internal/notify/apnstest"] = "docs/architecture/notify.md"
	networkAllowed["internal/notify"] = "sends notices to Apple's push service at api.push.apple.com and api.sandbox.push.apple.com and nowhere else, and serves the device routes' handlers; its tests reach a stand-in on this machine only"
	networkAllowed["internal/notify/apnstest"] = "a stand-in for Apple's push service served on this machine, for tests and verify; never in the server Keystone ships"
	networkAllowed["tools/verify"] += "; the notices check serves a stand-in for Apple's push service on this machine"
}

// Invented, for a throwaway folder only.
const (
	noticePassword      = "an invented phrase for the notices check"
	noticeOtherPassword = "another invented phrase for the notices check"
	noticeTitle         = "Gannet survey on the outer skerry"
	noticeHeldTitle     = "Quarterly tally of the tide gauges"
	noticeKeyID         = "CHECKKEY01"
	noticeTeamID        = "CHECKTEAM1"
	noticeTopic         = "invalid.keystone.check"
	noticeToken         = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	noticeOtherToken    = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
)

var noticeModel = models.Model{
	Name: "notices-local", Label: "Notices Local", Adapter: models.AdapterChatCompletions, Endpoint: "http://localhost:8085/v1",
	ProviderModel: "small-1", ContextWindow: 16384, OutputLimit: 1024, Class: models.ClassLocal,
}

// noticeModelGate answers each request once the check lets it, so a turn
// can be left running while its sender goes away.
type noticeModelGate struct {
	asked   chan struct{}
	release chan struct{}
}

func (p *noticeModelGate) build(models.Model, string) (seam.Provider, error) { return p, nil }

func (p *noticeModelGate) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	p.asked <- struct{}{}
	select {
	case <-p.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	events, err := seam.Events(seam.Response{
		Model:      req.Model,
		Message:    seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: "Counted, and the tally is in."}}},
		StopReason: seam.StopEnd,
		Usage:      seam.Usage{InputTokens: 50, OutputTokens: 7},
	})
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

// The "notices" check (P22-04), the item's proof as a standing check. On
// the real server, with the shipped settings, on a throwaway folder, with
// two invented people, an invented key and a stand-in for Apple's push
// service on this machine:
//
//  1. A phone registers through the API; a turn that ends while nobody
//     reads it sends one notice of kind reply, to that phone alone, at
//     Apple's host for its environment, over HTTP/2, carrying the chat's id
//     and title; the other person's phone gets nothing.
//  2. A turn a screen reads as it streams sends nothing, and the app's word
//     that it has the chat open holds one back too.
//  3. A chat held for sensitive content sends no title.
//  4. A phone the service says is gone is removed.
//  5. The audit log has each send with its kind and outcome, and neither it
//     nor the server's log holds a notice's words, a device token or the key.
//  6. The other person cannot see, test or remove the phone.
//
// And from the source: the sender names Apple's two hosts and no other
// address; only the stand-in and this check point it elsewhere, and only
// by the connection; no log line in the package is given the key, a token
// or a notice's words. The settings ship as the item says.
func checkNotices(root string) error {
	problems, err := noticeProblems()
	if err != nil {
		return err
	}
	problems = append(problems, noticeSourceProblems(root)...)
	problems = append(problems, noticeSettingsProblems()...)
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

func noticeProblems() ([]string, error) {
	var problems []string
	say := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	ctx := context.Background()

	reg, err := settings.Registry()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "keystone-notices-")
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
	person, err := in.Create("Notices Check Person")
	if err != nil {
		return nil, err
	}
	other, err := in.Create("Notices Check Other Person")
	if err != nil {
		return nil, err
	}
	with := func(id string, f func(s *tenant.Store) error) error {
		s, err := in.Store(id)
		if err != nil {
			return err
		}
		defer s.Close()
		return f(s)
	}
	err = with(person.ID, func(s *tenant.Store) error {
		if err := signin.SetPassword(s, noticePassword, o); err != nil {
			return err
		}
		for key, value := range map[string]string{turn.KeyTitleAuto: "false", turn.KeyRecap: "false", memory.SettingOn: "false",
			notify.KeyAfter: "0s", notify.KeyGap: "0s"} {
			if err := tenantsettings.Set(ctx, s, reg, tenantsettings.Person, key, value); err != nil {
				return err
			}
		}
		lim, err := adapters.Limits(reg)
		if err != nil {
			return err
		}
		return models.Add(ctx, s, lim, noticeModel)
	})
	if err != nil {
		return nil, err
	}
	if err := with(other.ID, func(s *tenant.Store) error { return signin.SetPassword(s, noticeOtherPassword, o) }); err != nil {
		return nil, err
	}

	// The invented key, kept as the command keeps it.
	p8, pub, err := apnstest.NewKey()
	if err != nil {
		return nil, err
	}
	key, err := notify.ParseKey(p8, noticeKeyID, noticeTeamID)
	if err != nil {
		return nil, err
	}
	if err := notify.StoreKey(in, key); err != nil {
		return nil, err
	}
	stand := apnstest.Start(pub)
	defer stand.Close()

	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	gate := &noticeModelGate{asked: make(chan struct{}, 4), release: make(chan struct{})}
	var logMu sync.Mutex
	logBuf := &bytes.Buffer{}
	w := &walker{log: logBuf}
	c.Install, c.Log = in, lockedWriter{&logMu, logBuf}
	c.Adapters = adapters.Set{models.AdapterChatCompletions: gate.build}
	c.NotifyReach = stand.Reach()
	var stop func()
	if w.h, stop, err = app.Open(c); err != nil {
		return nil, err
	}
	defer stop()
	token, rec := w.signIn(person.ID, noticePassword)
	if token == "" {
		return nil, fmt.Errorf("the invented person cannot sign in through the API: status %d", rec.Code)
	}
	otherToken, rec := w.signIn(other.ID, noticeOtherPassword)
	if otherToken == "" {
		return nil, fmt.Errorf("the other invented person cannot sign in through the API: status %d", rec.Code)
	}
	newChat := func(title string) (string, error) {
		var made turn.ChatReply
		rec := w.request("POST", api.Prefix+"chats", token, "", nil)
		if rec.Code != http.StatusCreated {
			return "", fmt.Errorf("making a chat answered %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
			return "", err
		}
		raw, _ := json.Marshal(map[string]string{"title": title})
		if rec := w.request("PATCH", api.Prefix+"chats/"+made.Chat.ID, token, string(raw), nil); rec.Code != http.StatusOK {
			return "", fmt.Errorf("naming a chat answered %d: %s", rec.Code, rec.Body.String())
		}
		return made.Chat.ID, nil
	}
	register := func(tok, session, env string) (notify.Device, error) {
		raw, _ := json.Marshal(notify.Registration{Token: tok, Platform: "ios", Environment: env, Topic: noticeTopic, Name: "Check phone"})
		rec := w.request("POST", api.Prefix+"me/devices", session, string(raw), nil)
		var got notify.DeviceReply
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			return notify.Device{}, fmt.Errorf("registering a phone answered %d: %s", rec.Code, rec.Body.String())
		}
		if !got.Ready {
			say("a phone registered while the install has its key is told the install is not ready")
		}
		return got.Device, nil
	}
	// away sends a message and goes before the reply ends, as a phone does
	// when it is locked; read sends one and reads the reply to its end.
	away := func(chatID string) error {
		rctx, cancel := context.WithCancel(ctx)
		raw, _ := json.Marshal(turn.SendBody{Text: "Count the nests, please."})
		r := httptest.NewRequest("POST", api.Prefix+"chats/"+chatID+"/turns", strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: api.CookieName, Value: token})
		done := make(chan struct{})
		go func() {
			defer close(done)
			w.h.ServeHTTP(httptest.NewRecorder(), r.WithContext(rctx))
		}()
		select {
		case <-gate.asked:
		case <-time.After(10 * time.Second):
			cancel()
			return errors.New("the model was not asked within 10s")
		}
		cancel()
		<-done
		gate.release <- struct{}{}
		return nil
	}
	read := func(chatID string) error {
		raw, _ := json.Marshal(turn.SendBody{Text: "And the gulls?"})
		errc := make(chan error, 1)
		go func() {
			rec := w.request("POST", api.Prefix+"chats/"+chatID+"/turns", token, string(raw), nil)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "event: end") {
				errc <- fmt.Errorf("sending a message answered %d: %s", rec.Code, rec.Body.String())
				return
			}
			errc <- nil
		}()
		select {
		case <-gate.asked:
		case <-time.After(10 * time.Second):
			return errors.New("the model was not asked within 10s")
		}
		gate.release <- struct{}{}
		return <-errc
	}
	// notices waits for the stand-in to have taken want notices in all,
	// and returns those after the first before. When none should come, it
	// gives one half a second to come anyway: the decision is made as the
	// turn ends, and the send follows at once.
	notices := func(before, want int) []apnstest.Notice {
		if want <= before {
			time.Sleep(500 * time.Millisecond)
			return stand.Notices()[before:]
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) && len(stand.Notices()) < want {
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(100 * time.Millisecond) // a notice that should not come has had its chance
		return stand.Notices()[before:]
	}

	phone, err := register(noticeToken, token, notify.EnvDevelopment)
	if err != nil {
		return nil, err
	}
	if _, err := register(noticeOtherToken, otherToken, notify.EnvProduction); err != nil {
		return nil, err
	}
	chatID, err := newChat(noticeTitle)
	if err != nil {
		return nil, err
	}

	// 1. A reply that ends while nobody reads it.
	if err := away(chatID); err != nil {
		return nil, err
	}
	got := notices(0, 1)
	switch {
	case len(got) != 1:
		say("1: a turn that ended while its sender was away sent %d notices, want 1", len(got))
	default:
		n := got[0]
		aps, _ := n.Payload["aps"].(map[string]any)
		alert, _ := aps["alert"].(map[string]any)
		if n.Token != noticeToken {
			say("1: the notice went to another device than the person's")
		}
		if n.Host != notify.HostDevelopment || n.Proto != "HTTP/2.0" {
			say("1: the notice named host %q over %s, want %s over HTTP/2.0", n.Host, n.Proto, notify.HostDevelopment)
		}
		if n.KeyID != noticeKeyID || n.TeamID != noticeTeamID || n.Topic != noticeTopic {
			say("1: the notice was signed for key %q, team %q, topic %q", n.KeyID, n.TeamID, n.Topic)
		}
		if n.Payload["keystone_kind"] != "reply" || n.Payload["chat_id"] != chatID {
			say("1: the notice's kind and chat are %v and %v", n.Payload["keystone_kind"], n.Payload["chat_id"])
		}
		if alert["title"] != notify.Words[notify.KindReply] || alert["body"] != noticeTitle {
			say("1: the notice says %v, want its kind and the chat's title", alert)
		}
	}

	// 2. A turn a screen reads sends nothing; nor one in a chat the app
	// says it has open.
	if err := read(chatID); err != nil {
		return nil, err
	}
	if got := notices(1, 1); len(got) != 0 {
		say("2: a turn read to its end as it streamed sent %d notices", len(got))
	}
	raw, _ := json.Marshal(notify.State{Open: true, ChatID: chatID})
	if rec := w.request("PUT", api.Prefix+"me/devices/"+phone.ID+"/state", token, string(raw), nil); rec.Code != http.StatusNoContent {
		say("2: the app's word that it is open answered %d: %s", rec.Code, rec.Body.String())
	}
	if err := away(chatID); err != nil {
		return nil, err
	}
	if got := notices(1, 1); len(got) != 0 {
		say("2: a turn in the chat the app has open sent %d notices", len(got))
	}
	raw, _ = json.Marshal(notify.State{Open: false})
	if rec := w.request("PUT", api.Prefix+"me/devices/"+phone.ID+"/state", token, string(raw), nil); rec.Code != http.StatusNoContent {
		say("2: the app's word that it went to the background answered %d: %s", rec.Code, rec.Body.String())
	}

	// 3. A chat held for sensitive content sends no title.
	heldID, err := newChat(noticeHeldTitle)
	if err != nil {
		return nil, err
	}
	if err := away(heldID); err != nil {
		return nil, err
	}
	notices(1, 2)
	err = with(person.ID, func(s *tenant.Store) error {
		_, err := s.DB().Exec(`INSERT INTO turn_recall(turn_id, chat_id, sensitive) SELECT id, chat_id, 1 FROM turns WHERE chat_id = ? LIMIT 1`, heldID)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := away(heldID); err != nil {
		return nil, err
	}
	got = notices(2, 3)
	if len(got) != 1 {
		say("3: a turn in a held chat sent %d notices, want 1", len(got))
	} else if strings.Contains(got[0].Raw, noticeHeldTitle) || got[0].Payload["chat_id"] != heldID {
		say("3: the held chat's notice is %s: it carries the chat's id and never its title", got[0].Raw)
	}

	// 6. The other person cannot see, test or remove the phone.
	var theirs notify.DevicesReply
	rec = w.request("GET", api.Prefix+"me/devices", otherToken, "", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &theirs) != nil || len(theirs.Devices) != 1 || theirs.Devices[0].ID == phone.ID {
		say("6: the other person's list of phones is %d %s", rec.Code, rec.Body.String())
	}
	for _, call := range []struct{ method, path string }{{"POST", "/test"}, {"DELETE", ""}, {"PUT", "/state"}} {
		body := ""
		if call.method == "PUT" {
			body = `{"open":true}`
		}
		if rec := w.request(call.method, api.Prefix+"me/devices/"+phone.ID+call.path, otherToken, body, nil); rec.Code != http.StatusNotFound {
			say("6: the other person's %s of the phone answered %d, want 404", call.method+" "+call.path, rec.Code)
		}
	}

	// 4. A phone the service says is gone is removed.
	stand.Gone(noticeToken)
	if err := away(chatID); err != nil {
		return nil, err
	}
	notices(3, 4)
	var mine notify.DevicesReply
	rec = w.request("GET", api.Prefix+"me/devices", token, "", nil)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &mine) != nil || len(mine.Devices) != 0 {
		say("4: after the service said the phone is gone, the person's phones are %d %s", rec.Code, rec.Body.String())
	}

	// 5. The audit log, and what nothing may hold.
	var started, ok, gone int
	var entries []audit.Entry
	err = with(person.ID, func(s *tenant.Store) error {
		var err error
		entries, err = audit.List(ctx, s, audit.Filter{})
		return err
	})
	if err != nil {
		return nil, err
	}
	body := strings.Split(p8, "\n")[1]
	forbidden := []string{noticeTitle, noticeHeldTitle, noticeToken, noticeOtherToken, body}
	for _, e := range entries {
		all := e.Action + e.Sent + e.Received + e.Actor + e.RequestID
		for _, f := range forbidden {
			if strings.Contains(all, f) && e.Kind != audit.KindModel && e.Kind != audit.KindAPI {
				say("5: an audit entry of %s holds %q", e.Action, f)
			}
			if f != noticeTitle && f != noticeHeldTitle && strings.Contains(all, f) {
				say("5: an audit entry of %s holds a device token or the key", e.Action)
			}
		}
		if e.Action != notify.ActionSend {
			continue
		}
		switch e.Outcome {
		case audit.OutcomeStarted:
			started++
		case audit.OutcomeOK:
			ok++
		case audit.OutcomeRefused:
			gone++
		}
	}
	if started != 4 || ok != 3 || gone != 1 {
		say("5: the audit log has %d sends started, %d sent and %d refused, want 4, 3 and 1", started, ok, gone)
	}
	logMu.Lock()
	logged := logBuf.String()
	logMu.Unlock()
	for _, f := range forbidden {
		if strings.Contains(logged, f) {
			say("5: the server's log holds %q: a notice's words, a device token or the key", f)
		}
	}
	return problems, nil
}

// lockedWriter is a log the server writes from several goroutines.
type lockedWriter struct {
	mu *sync.Mutex
	b  *bytes.Buffer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// hostShape is a name with a dot that ends in a top-level word, as a host
// does.
var hostShape = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)*\.(com|net|org|io|dev|app|test|example|invalid|local)$`)

// noticeSourceProblems reads the sender's source.
func noticeSourceProblems(root string) []string {
	var problems []string
	say := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	pkg := filepath.Join(root, "internal", "notify")
	entries, err := os.ReadDir(pkg)
	if err != nil {
		return []string{err.Error()}
	}
	// The words a log line of the package may never be given: the key, a
	// token, or what a notice says.
	secretWords := map[string]bool{"pem": true, "priv": true, "token": true, "Token": true, "providerToken": true, "tok": true,
		"p8": true, "ChatTitle": true, "title": true, "Payload": true, "alert": true, "body": true, "nt": true, "notice": true, "key": true, "k": true}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, filepath.Join(pkg, name), nil, 0)
		if err != nil {
			say("internal/notify/%s does not parse: %v", name, err)
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				v, err := strconv.Unquote(x.Value)
				if err != nil {
					return true
				}
				if strings.Contains(v, "://") && v != "https://" {
					say("internal/notify/%s names an address, %q: the sender makes its addresses from Apple's two hosts alone", name, v)
				}
				if hostShape.MatchString(v) && v != notify.HostProduction && v != notify.HostDevelopment {
					say("internal/notify/%s names the host %q: the sender reaches Apple's two hosts alone", name, v)
				}
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "logf" && sel.Sel.Name != "Printf" && sel.Sel.Name != "Println" && sel.Sel.Name != "Print") {
					return true
				}
				for _, arg := range x.Args[1:] {
					ast.Inspect(arg, func(m ast.Node) bool {
						id, ok := m.(*ast.Ident)
						if ok && secretWords[id.Name] {
							say("internal/notify/%s:%d logs %s: no log line is given the key, a token or a notice's words", name, fset.Position(x.Pos()).Line, id.Name)
						}
						return true
					})
				}
			}
			return true
		})
	}
	// Only the stand-in, the app's pass-through and the checks point the
	// sender elsewhere, and only by the connection.
	allowed := map[string]bool{
		"internal/notify/apns.go":              true, // the field itself
		"internal/notify/notify.go":            true, // Options.Reach
		"internal/notify/apnstest/apnstest.go": true, // the stand-in's Reach
		"internal/app/app.go":                  true, // Config.NotifyReach, nil as shipped
		"internal/app/notify.go":               true, // handed to the notifier
		"tools/tenant/notify.go":               true, // notifyReach, nil but in its test
		"tools/verify/notices.go":              true, // this check
	}
	reachUse := regexp.MustCompile(`\bReach\b|notifyReach|NotifyReach`)
	filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || rel == "web" || rel == "data" || rel == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || allowed[rel] {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err == nil && bytes.Contains(raw, []byte("keystone/internal/notify")) && reachUse.Match(raw) {
			say("%s points the sender at a Reach: only the stand-in and the checks may", rel)
		}
		return nil
	})
	if c, err := app.Defaults(); err != nil || c.NotifyReach != nil {
		say("the server ships with a Reach for the sender: it ships reaching Apple over the network")
	}
	return problems
}

// noticeSettingsProblems checks the settings ship as the item gives them.
func noticeSettingsProblems() []string {
	var problems []string
	reg, err := settings.Registry()
	if err != nil {
		return []string{err.Error()}
	}
	want := map[string]string{
		notify.KeyOn: "true", notify.KeyKinds: "approval,reply,job,brief,today", notify.KeyAfter: "30s", notify.KeyGap: "2m",
		notify.KeyQuietHours: "", notify.KeyCardsInQuiet: "true", notify.KeyTitles: "true",
	}
	for key, value := range want {
		s, ok := settings.Lookup(reg, key)
		switch {
		case !ok:
			problems = append(problems, key+" is missing from the registry")
		case s.Default != value:
			problems = append(problems, fmt.Sprintf("%s ships as %q, want %q", key, s.Default, value))
		case s.Scope != settings.ScopeTenant:
			problems = append(problems, key+" is not the person's own setting")
		}
	}
	return problems
}
