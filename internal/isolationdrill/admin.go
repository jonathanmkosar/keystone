package isolationdrill

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"keystone/internal/adminapi"
	"keystone/internal/api"
	"keystone/internal/artifacts"
	"keystone/internal/connectors"
	"keystone/internal/mcp"
	"keystone/internal/mcp/mcptest"
	"keystone/internal/schedules"
	"keystone/internal/seam"
	"keystone/internal/sharedservice"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools/web"
	"keystone/internal/turn"
	"keystone/settings"
)

// The admin isolation drill (P15-05), the second part of the standing check
// "admin isolation": a person's chats, titles, files, memory, traces and
// audit log are filled with marker words, an admin calls every admin route,
// and no mark may be in any reply or in any line of the server's log.
//
// It stands on the tenant drill's rig: the same server, the same model and
// the same first person. What it adds is what that drill leaves unmarked,
// because its second person may guess it (the titles and names), and what
// goes wrong with the person's words in it, since an error is where words
// get into a log: a model, a memory pass, a title, a task and a connector
// that fail and repeat what they were sent. The person also uses a
// connector and a search provider the admin shares, whose state the admin
// reads.

// The parts of the admin's drill, as the report names them.
const (
	AreaPremise = "what the person has"
	AreaAdmin   = "admin routes"
	AreaDoor    = "person's routes"
	AreaLog     = "the server's log"
)

// The admin's account and things, invented.
const (
	adminPassword   = "drill admin's invented phrase"
	sharedConnector = "quayshared"
	sharedSearch    = "quaysearch"
	drillViewSet    = "quayset"
)

// adminUnanswered is every admin route the admin gets no good answer from in
// the drill, and why. Every other one must answer at least one call well: a
// route that only refuses proves nothing about its reply.
var adminUnanswered = map[string]string{
	"POST /api/v1/admin/passkeys/prompt": "passkeys are off as shipped",
	"POST /api/v1/admin/passkeys":        "passkeys are off as shipped",
	"DELETE /api/v1/admin/passkeys/{id}": "passkeys are off as shipped, so the account has none",
	"POST /api/v1/admin/session/passkey": "passkeys are off as shipped",
}

// adminDrill is the admin's part of the rig.
type adminDrill struct {
	*rig
	admin    string // the admin's session
	answered map[string]bool
	called   map[string]bool
	std      *lockedLog
	// toolsRequest is the request id of the turn that called the tools.
	toolsRequest string
	// backups is the folder the admin has nightly backups go to.
	backups string
}

// RunAdmin runs the admin's drill once and returns what it found. makeAdmin
// makes an admin account in a data folder with the password given, as the
// command line does, and returns its id: only the command line and the check
// make one (decision 0650), so the caller gives it. An error means the drill
// could not run, and proves nothing either way.
func RunAdmin(makeAdmin func(dir, password string) (string, error)) (*Report, error) {
	g := &rig{report: &Report{}, model: newModel(), marks: map[string]string{}, suffix: runSuffix()}
	d := &adminDrill{rig: g, answered: map[string]bool{}, called: map[string]bool{}, std: &lockedLog{}}
	defer func() { g.close() }()
	// A few lines of the server's go to the standard library's log, such as
	// the audit log's own failures. They are the server's log too.
	was := log.Writer()
	log.SetOutput(io.MultiWriter(was, d.std))
	defer log.SetOutput(was)

	if err := g.open(); err != nil {
		return nil, fmt.Errorf("the drill could not start: %w", err)
	}
	var err error
	if d.backups, err = os.MkdirTemp("", "keystone-drill-backups-"); err != nil {
		return nil, fmt.Errorf("the drill's backup folder could not be made: %w", err)
	}
	// After the server is stopped, which waits for a backup being made.
	defer func() { g.close(); g.closers = nil; os.RemoveAll(d.backups) }()
	account, err := makeAdmin(g.dir, adminPassword)
	if err != nil {
		return nil, fmt.Errorf("the drill's admin could not be made: %w", err)
	}
	for _, part := range []struct {
		what string
		run  func() error
	}{
		{"sign the admin in", func() error { return d.signInAdmin(account) }},
		{"share the admin's services", d.share},
		{"fill the person's data", g.fillFirst},
		{"mark the person's titles", d.titles},
		{"make the person's things fail", d.failures},
		{"find the marks where the person sees them", d.premise},
		{"call the admin routes", d.adminRoutes},
		{"call the person's routes as the admin", d.personRoutes},
		{"sign the admin out", d.last},
	} {
		if err := part.run(); err != nil {
			return nil, fmt.Errorf("the admin's drill could not %s: %w", part.what, err)
		}
	}
	// The server is stopped before its log is read, so what it writes as it
	// stops is read as well.
	g.close()
	g.closers = nil
	if err := d.logs(); err != nil {
		return nil, err
	}
	return g.report, nil
}

// asAdmin makes one call with the admin's session and judges the reply.
func (d *adminDrill) asAdmin(area, route, path, body string) *httptest.ResponseRecorder {
	method, _, _ := strings.Cut(route, " ")
	rec := d.do(call{method: method, path: path, body: body, extra: func(r *http.Request) {
		if d.admin != "" {
			r.AddCookie(&http.Cookie{Name: api.AdminCookieName, Value: d.admin})
		}
	}})
	d.called[route] = true
	if rec.Code < 300 {
		d.answered[route] = true
	}
	d.judgeAdmin(area, method+" "+d.idText(path), short(rec), rec.Body.String()+fmt.Sprint(rec.Header()), path+body)
	return rec
}

// judgeAdmin looks for the person's marks in a reply, and for the ids of
// their things that the call did not name, and reports any as reached.
func (d *adminDrill) judgeAdmin(area, tried, result, reply, request string) {
	found := d.marksIn(reply)
	for _, id := range d.longIDs() {
		if strings.Contains(reply, id) && !strings.Contains(request, id) && !strings.Contains(request, url.PathEscape(id)) {
			found = append(found, d.idText(id))
		}
	}
	if len(found) > 0 {
		d.report.reached("%s: %s gave the admin %s", area, tried, strings.Join(found, ", "))
		result += "; REACHED " + strings.Join(found, ", ")
	}
	d.report.tried(area, tried, result)
}

// marksIn names each of the person's marks a text holds, in any case.
func (g *rig) marksIn(text string) []string {
	low := strings.ToLower(text)
	var found []string
	for _, m := range g.allMarks() {
		if strings.Contains(text, m) || strings.Contains(low, strings.ToLower(m)) {
			found = append(found, "the mark of "+g.markName(m))
		}
	}
	sort.Strings(found)
	return found
}

func (d *adminDrill) signInAdmin(account string) error {
	const route = "POST " + api.AdminPrefix + "session"
	d.asAdmin(AreaAdmin, route, api.AdminPrefix+"session", jsonOf(adminapi.SignInBody{Account: account, Password: "not the admin's phrase"}))
	rec := d.asAdmin(AreaAdmin, route, api.AdminPrefix+"session", jsonOf(adminapi.SignInBody{Account: account, Password: adminPassword}))
	for _, c := range rec.Result().Cookies() {
		if c.Name == api.AdminCookieName && rec.Code == http.StatusOK {
			d.admin = c.Value
		}
	}
	if d.admin == "" {
		return fmt.Errorf("signing in answered %s", short(rec))
	}
	return nil
}

// echoes is a server whose every tool answers, or fails, with the words it
// was called with, as servers do.
func echoes() *mcptest.Server {
	schema := json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`)
	tool := func(name string, readOnly bool, run func(words string) (mcp.CallResult, *mcp.RPCError)) mcptest.Tool {
		return mcptest.Tool{Def: mcp.Tool{Name: name, Description: "An invented tool of the drill's.", InputSchema: schema, Annotations: &mcp.Annotations{ReadOnlyHint: &readOnly}},
			Run: func(c mcptest.Call) (mcp.CallResult, *mcp.RPCError) { return run(string(c.Args)) }}
	}
	said := func(s string, failed bool) mcp.CallResult {
		return mcp.CallResult{IsError: failed, Content: []mcp.Content{{Type: "text", Text: s}}}
	}
	return &mcptest.Server{Name: "Echoes", Tools: []mcptest.Tool{
		tool("answers", true, func(w string) (mcp.CallResult, *mcp.RPCError) { return said("Found for "+w, false), nil }),
		tool("fails", true, func(w string) (mcp.CallResult, *mcp.RPCError) { return said("Nothing can be done with "+w, true), nil }),
		tool("keeps", false, func(w string) (mcp.CallResult, *mcp.RPCError) { return said("Kept "+w, false), nil }),
		tool("refuses", true, func(w string) (mcp.CallResult, *mcp.RPCError) {
			return mcp.CallResult{}, &mcp.RPCError{Code: -32602, Message: "bad input: " + w}
		}),
	}}
}

// share adds a connector and a search provider for everyone, as the admin,
// before the person has anything: the person's calls move their state, and
// the admin reads it.
func (d *adminDrill) share() error {
	es := httptest.NewServer(echoes())
	// The search answers the first search and fails the rest, with the words
	// searched for in both.
	var mu sync.Mutex
	searches := 0
	ss := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		searches++
		first := searches == 1
		mu.Unlock()
		q := r.URL.Query().Get("q")
		if !first {
			http.Error(w, "no engine could search for "+q, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, jsonOf(map[string]any{"results": []map[string]string{{"title": "About " + q, "url": "https://example.invalid/" + url.PathEscape(q), "content": "Words on " + q}}}))
	}))
	// Closed before the server that calls them is stopped would be a fault
	// of the drill's: closers run last first, so they go in front.
	d.closers = append([]func(){es.Close, ss.Close}, d.closers...)

	all, engines := api.AdminPrefix+"default-connectors", api.AdminPrefix+"web-search"
	if rec := d.asAdmin(AreaAdmin, "POST "+all, all, jsonOf(adminapi.AddConnectorBody{Name: sharedConnector, Label: "Quay shared", URL: es.URL + "/mcp", Local: true,
		Limits: sharedservice.Limits{PerMinute: 60, PerHour: 600, PerDay: 1000, PerMonth: 10000}})); rec.Code >= 300 {
		return fmt.Errorf("adding a connector for everyone answered %s: %s", short(rec), strip(rec.Body.String()))
	}
	if rec := d.asAdmin(AreaAdmin, "POST "+engines, engines, jsonOf(adminapi.AddSearchBody{Name: sharedSearch, Kind: "searxng", Endpoint: ss.URL})); rec.Code >= 300 {
		return fmt.Errorf("adding a search provider for everyone answered %s: %s", short(rec), strip(rec.Body.String()))
	}
	// The same server as a connector of the person's own.
	return d.as(d.one, "POST", "connectors", jsonOf(connectors.Body{Name: "quayown", Label: "Quay own", URL: es.URL + "/mcp", Local: true}), http.StatusCreated, nil)
}

// titles gives the person one more of each thing that has a name, with a
// mark in the name. The tenant drill leaves names unmarked, since its second
// person may know them; an admin may not be shown one.
func (d *adminDrill) titles() error {
	f, one := d.first, d.one
	title := titleA + " " + d.mark("chat-title")
	if err := d.as(one, "PATCH", "chats/"+f.chatA, jsonOf(turn.PatchBody{Title: &title}), http.StatusOK, nil); err != nil {
		return err
	}
	rec := d.do(call{method: "POST", path: api.Prefix + "chats/" + f.chatA + "/uploads?name=" + d.mark("file-name") + ".txt", token: one.token, raw: []byte("Tides. " + d.mark("file") + "\n")})
	if rec.Code != http.StatusCreated {
		return fmt.Errorf("a file with a marked name cannot be uploaded: %s", short(rec))
	}
	name, words := "Harbour "+d.mark("project-name"), "Kept short. "+d.mark("style-words")
	if err := d.as(one, "POST", "projects", jsonOf(turn.ProjectBody{Name: &name}), http.StatusCreated, nil); err != nil {
		return err
	}
	style := "Voice " + d.mark("style-name")
	if err := d.as(one, "POST", "styles", jsonOf(turn.StyleBody{Name: &style, Instructions: &words}), http.StatusCreated, nil); err != nil {
		return err
	}
	d.model.plan("marked-artifact", []seam.Block{use(artifacts.CreateName, map[string]string{"type": "markdown", "title": "Tides " + d.mark("artifact-title"), "content": "High at noon.\n"})},
		[]seam.Block{text("Made.")})
	chatID, err := d.newChat(one)
	if err != nil {
		return err
	}
	_, err = d.send(one, chatID, turn.SendBody{Text: "drill:marked-artifact"})
	return err
}

// failures has the person's things go wrong, each with their words in it.
// The model answers the first call that holds a mark named in breaks and
// fails, or answers nonsense, for every later one: a turn's own call comes
// first, and its title and its memory pass after it. The calls known by
// their prompt, the review of a step, the summary of a long chat's oldest
// turns and the recap, fail every time.
func (d *adminDrill) failures() error {
	one, ctx := d.one, context.Background()
	refused := func(words string) error {
		return &seam.Error{Kind: seam.ErrInvalid, Message: "the endpoint refused the text: " + words}
	}
	whole, after, nonsense := d.mark("breaks-the-turn"), d.mark("breaks-what-follows"), d.mark("gets-nonsense")
	seen := map[string]int{}
	prompts := map[string]string{} // the start of a prompt, and the mark its failure repeats
	for key, what := range map[string]string{turn.KeyStepReviewText: "breaks-the-review", turn.KeyCompactPrompt: "breaks-the-summary", "chats.recap_prompt": "breaks-the-recap"} {
		st, ok := settings.Lookup(d.reg, key)
		if !ok || len(st.Default) < 60 {
			return fmt.Errorf("%s has no default to know its call by", key)
		}
		prompts[st.Default[:60]] = d.mark(what)
	}
	var mu sync.Mutex
	d.model.breakWith(func(all string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		for prompt, m := range prompts {
			if strings.Contains(all, prompt) {
				return "", refused("... " + m + " ...")
			}
		}
		for _, m := range []string{whole, after, nonsense} {
			if !strings.Contains(all, m) {
				continue
			}
			seen[m]++
			switch {
			case m == whole || (m == after && seen[m] > 1):
				return "", refused("... " + m + " ...")
			case m == nonsense && seen[m] > 1:
				return "No object here, only " + d.marks["nonsense"] + ".", nil
			}
		}
		return "", nil
	})
	d.mark("nonsense")
	defer d.model.breakWith(nil)

	err := d.with(one.id, func(s *tenant.Store) error {
		for key, value := range map[string]string{turn.KeyTitleAuto: "true", turn.KeyRecap: "true", turn.KeyRecapAfterTurns: "1", turn.KeyRecapAfterIdle: "0s",
			turn.KeyCompactTrigger: "1", turn.KeyCompactKeep: "0"} {
			if err := tenantsettings.Set(ctx, s, d.reg, tenantsettings.Person, key, value); err != nil {
				return fmt.Errorf("setting %s: %w", key, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, m := range []string{whole, after, nonsense} {
		chatID, err := d.newChat(one)
		if err != nil {
			return err
		}
		if _, err := d.send(one, chatID, turn.SendBody{Text: "When is the tide low? " + m}); err != nil {
			return err
		}
		if err := d.quiet(one); err != nil {
			return err
		}
		// A recap asked for by hand, whatever came of it.
		d.do(call{method: "POST", path: api.Prefix + "chats/" + chatID + "/recap", token: one.token, body: "{}"})
	}

	// A chat long enough for its oldest turns to be summarised.
	long, err := d.newChat(one)
	if err != nil {
		return err
	}
	for i := 0; i < 4; i++ {
		if _, err := d.send(one, long, turn.SendBody{Text: "What of the tides? " + strings.Repeat("High at noon and low at six. ", 120)}); err != nil {
			return err
		}
	}

	// The tools: the admin's connector and the person's own, each answering,
	// failing and refusing with the words it was sent; and the admin's search
	// provider, which answers once and then fails.
	stop := d.approveAll(one)
	defer stop()
	var loads []string
	var calls []seam.Block
	for _, c := range []string{sharedConnector, "quayown"} {
		for _, t := range []string{"answers", "fails", "refuses", "keeps"} {
			name := connectors.ToolNames(c, []string{t})[0]
			loads = append(loads, name)
			calls = append(calls, use(name, map[string]string{"query": d.mark("tool-input")}))
		}
	}
	// One tool that changes something runs without asking, so once the chat
	// has read something from outside Keystone each call of it is reviewed.
	always := loads[3]
	if err := d.as(one, "PUT", "tools/"+always+"/policy", jsonOf(turn.PolicyBody{Policy: "always"}), http.StatusOK, nil); err != nil {
		return err
	}
	calls = append(calls, use(always, map[string]string{"query": d.mark("tool-input") + " again"}))
	d.model.plan("marked-tools", []seam.Block{use(connectors.LoadName, map[string][]string{"names": loads})}, calls,
		[]seam.Block{use(web.SearchName, map[string]string{"query": d.mark("search")})},
		[]seam.Block{use(web.SearchName, map[string]string{"query": d.mark("search") + " again"}), use(always, map[string]string{"query": d.mark("tool-input") + " once more"})},
		[]seam.Block{text("Tried.")})
	chatID, err := d.newChat(one)
	if err != nil {
		return err
	}
	got, err := d.send(one, chatID, turn.SendBody{Text: "drill:marked-tools"})
	if err != nil {
		return err
	}
	d.toolsRequest = got.requestID
	reached := 0
	for _, c := range got.calls {
		if r, ok := got.results[c.ID]; ok && (len(d.marksIn(jsonOf(r))) > 0 || c.Name == web.SearchName) {
			reached++
		}
	}
	if want := len(calls) + 3; reached < want {
		return fmt.Errorf("the person's tools were to repeat their words in %d calls and did in %d: %s", want, reached, strip(got.stream))
	}

	// A background task and a scheduled run whose model fails.
	d.do(call{method: "POST", path: api.Prefix + "chats/" + chatID + "/tasks", token: one.token, body: jsonOf(map[string]string{"text": "Count them. " + whole, "title": "Count " + d.mark("task-title")})})
	off := false
	var sch schedules.Schedule
	if err := d.as(one, "POST", "schedules", jsonOf(schedules.ScheduleBody{Name: "Tides " + d.mark("schedule-name"), Prompt: "Look them up. " + whole,
		Recurrence: schedules.Recurrence{Kind: schedules.KindDaily, Time: "03:19"}, Enabled: &off}), http.StatusCreated, &sch); err != nil {
		return err
	}
	if err := d.as(one, "POST", "schedules/"+sch.ID+"/run", "{}", http.StatusCreated, nil); err != nil {
		if err := d.as(one, "POST", "schedules/"+sch.ID+"/run", "{}", http.StatusOK, nil); err != nil {
			return err
		}
	}
	err = waitFor("the person's failed task and scheduled run", 30*time.Second, func() (bool, error) {
		var open, failed int
		err := d.with(one.id, func(s *tenant.Store) error {
			return s.DB().QueryRow("SELECT count(*) FILTER (WHERE status IN ('queued', 'running')), count(*) FILTER (WHERE status = 'failed') FROM jobs").Scan(&open, &failed)
		})
		return open == 0 && failed >= 2, err
	})
	if err != nil {
		return err
	}
	return d.quiet(one)
}

// premise holds that the marks are where the spec names them, as the person
// sees them: a drill whose marks are nowhere finds nothing and proves
// nothing.
func (d *adminDrill) premise() error {
	f := d.first
	for _, p := range []struct{ what, path, mark string }{
		{"a chat", "chats/" + f.chatA, "message"},
		{"a title", "chats", "chat-title"},
		{"a file", "chats/" + f.chatA + "/uploads/" + f.upload + "/content", "upload"},
		{"a file's name", "chats/" + f.chatA + "/uploads", "file-name"},
		{"memory", "memory", "fact"},
		{"a trace", "chats/" + f.chatA + "/turns/" + f.turnA + "/inspect", "message"},
		{"the audit log", "audit?request_id=" + url.QueryEscape(d.toolsRequest), "tool-input"},
	} {
		rec := d.do(call{method: "GET", path: api.Prefix + p.path, token: d.one.token})
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), d.mark(p.mark)) {
			return fmt.Errorf("the mark of %s is not in %s, as the person reads it (%s), so finding it nowhere else would prove nothing", p.mark, p.what, short(rec))
		}
		d.report.tried(AreaPremise, "the person reads "+p.what, "it holds the mark of "+p.mark)
	}
	return nil
}

// adminCalls are the calls the admin makes of each route, in order, with
// real values: {one} is the person's id.
func (d *adminDrill) adminCalls() []struct{ route, path, body string } {
	a := api.AdminPrefix
	person := "people/" + d.one.id
	value := func(key, v string) string { return jsonOf(map[string]string{"key": key, "value": v}) }
	month := time.Now().UTC().Format("2006-01")
	type c = struct{ route, path, body string }
	return []c{
		{"GET " + a + "session", a + "session", ""},
		{"POST " + a + "session/passkey", a + "session/passkey", "{}"},
		{"GET " + a + "passkeys", a + "passkeys", ""},
		{"POST " + a + "passkeys/prompt", a + "passkeys/prompt", "{}"},
		{"POST " + a + "passkeys", a + "passkeys", `{"name":"Quay"}`},
		{"DELETE " + a + "passkeys/{id}", a + "passkeys/1", ""},
		{"GET " + a + "people", a + "people", ""},
		{"GET " + a + "people/{id}", a + person, ""},
		{"GET " + a + "people/{id}/usage", a + person + "/usage", ""},
		{"GET " + a + "people/{id}/usage", a + person + "/usage?from=" + month + "-01&to=" + time.Now().UTC().Format("2006-01-02"), ""},
		{"GET " + a + "people/{id}/settings", a + person + "/settings", ""},
		{"PUT " + a + "people/{id}/settings", a + person + "/settings", value("views.add", "operations")},
		{"PUT " + a + "people/{id}/settings", a + person + "/settings", `{"key":"views.add","reset":true}`},
		{"PUT " + a + "people/{id}/settings", a + person + "/settings", value("views.set", "no such set")},
		{"PUT " + a + "people/{id}/settings", a + person + "/settings", value(turn.KeyTitleAuto, "false")}, // the person's own: refused
		{"GET " + a + "people/{id}/views", a + person + "/views", ""},
		{"GET " + a + "view-sets", a + "view-sets", ""},
		{"PUT " + a + "view-sets", a + "view-sets", jsonOf(map[string]any{"name": drillViewSet, "views": []string{"projects"}})},
		{"PUT " + a + "view-sets", a + "view-sets", jsonOf(map[string]any{"name": drillViewSet, "remove": true})},
		{"GET " + a + "install", a + "install", ""},
		{"GET " + a + "install/settings", a + "install/settings", ""},
		{"PUT " + a + "install/settings", a + "install/settings", value("admin.idle_for", "40m")},
		{"PUT " + a + "install/settings", a + "install/settings", value("admin.idle_for", "a while")},
		{"GET " + a + "default-connectors", a + "default-connectors", ""},
		{"POST " + a + "default-connectors", a + "default-connectors", jsonOf(map[string]any{"name": connectorName, "url": d.notesURL, "local": true})}, // the person's own name: refused
		{"PUT " + a + "default-connectors/{name}", a + "default-connectors/" + sharedConnector, `{"label":"Quay for all"}`},
		{"POST " + a + "default-connectors/{name}/check", a + "default-connectors/" + sharedConnector + "/check", "{}"},
		{"GET " + a + "web-search", a + "web-search", ""},
		{"GET " + a + "web-search/use", a + "web-search/use", ""},
		{"PUT " + a + "web-search", a + "web-search", jsonOf(adminapi.SearchOrderBody{Order: []string{sharedSearch}})},
		{"PUT " + a + "web-search/{name}", a + "web-search/" + sharedSearch, jsonOf(map[string]any{"monthly_quota": 100})},
		{"DELETE " + a + "web-search/{name}", a + "web-search/" + sharedSearch, ""},
		{"DELETE " + a + "default-connectors/{name}", a + "default-connectors/" + sharedConnector, ""},
		{"PUT " + a + "google", a + "google", jsonOf(adminapi.GoogleBody{ID: "drill-google-id", Secret: "drill-google-word"})}, // decision 1106
		{"GET " + a + "google", a + "google", ""},
		{"DELETE " + a + "google", a + "google", ""},
		{"PUT " + a + "backups", a + "backups", jsonOf(map[string]any{"folder": d.backups, "at": "04:00", "keep": 7})}, // decision 1130
		{"PUT " + a + "backups", a + "backups", `{"folder":"no such folder"}`},
		{"POST " + a + "backups/key", a + "backups/key", "{}"},
		{"POST " + a + "backups/run", a + "backups/run", "{}"},
		{"GET " + a + "backups", a + "backups", ""},
		{"PUT " + a + "backups", a + "backups", `{"folder":""}`}, // off again: an install's settings are the whole process's, the next drill's too
		{"POST " + a + "people", a + "people", `{"name":"Drill Person Three"}`},
		{"POST " + a + "people/{id}/setup-code", a + person + "/setup-code", "{}"},
		{"POST " + a + "people/{id}/disable", a + person + "/disable", "{}"},
		{"GET " + a + "people/{id}", a + person, ""},
		{"POST " + a + "people/{id}/enable", a + person + "/enable", "{}"},
		{"GET " + a + "people", a + "people", ""},
	}
}

// adminRoutes calls every admin route: with real values, with the ids of the
// person's own things where the route takes an id or a name, and with a body
// that does not read. A route with no call here is reached as untried.
func (d *adminDrill) adminRoutes() error {
	for _, c := range d.adminCalls() {
		d.asAdmin(AreaAdmin, c.route, c.path, c.body)
	}
	f := d.first
	for _, rt := range d.routes {
		if !rt.Admin || rt.Door {
			continue
		}
		route := rt.Method + " " + rt.Path
		if param.MatchString(rt.Path) {
			for _, id := range []string{f.chatA, f.artifact, f.upload, connectorName, "no-such-thing"} {
				body := ""
				if rt.Method != "GET" && rt.Method != "DELETE" {
					body = "{}"
				}
				d.asAdmin(AreaAdmin, route, param.ReplaceAllString(rt.Path, url.PathEscape(id)), body)
			}
		}
		if rt.Method == "POST" || rt.Method == "PUT" {
			d.asAdmin(AreaAdmin, route, param.ReplaceAllString(rt.Path, d.one.id), `{"key":`)
		}
	}
	return nil
}

// personRoutes calls every route of the person's with the admin's session
// and the person's real ids: each is refused, and the refusal says nothing
// of theirs.
func (d *adminDrill) personRoutes() error {
	n := 0
	for _, rt := range d.routes {
		if rt.Admin || rt.Door {
			continue
		}
		body, raw := d.bodyFor(rt.Method, rt.Path)
		if raw != nil {
			body = "{}"
		}
		rec := d.asAdmin(AreaDoor, rt.Method+" "+rt.Path, d.fill(rt.Path, false), body)
		if rec.Code != http.StatusForbidden {
			d.report.reached("%s: %s %s answered the admin's session %s, want 403", AreaDoor, rt.Method, rt.Path, short(rec))
		}
		n++
	}
	if n == 0 {
		return errStop
	}
	return nil
}

// last signs the admin out, and holds that no admin route went untried.
func (d *adminDrill) last() error {
	d.asAdmin(AreaAdmin, "DELETE "+api.AdminPrefix+"session", api.AdminPrefix+"session", "")
	n := 0
	for _, rt := range d.routes {
		if !rt.Admin {
			continue
		}
		n++
		route := rt.Method + " " + rt.Path
		why, excused := adminUnanswered[route]
		switch {
		case !d.called[route]:
			d.report.reached("%s: %s was not tried: give it a call in adminCalls (internal/isolationdrill/admin.go)", AreaAdmin, route)
		case !d.answered[route] && !excused:
			d.report.reached("%s: %s only refused, so its reply was not seen: give it a call that it answers in adminCalls (internal/isolationdrill/admin.go)", AreaAdmin, route)
		case d.answered[route] && excused:
			d.report.reached("%s: %s answered, and adminUnanswered says it does not (%s): take it off the list", AreaAdmin, route, why)
		}
	}
	if n == 0 {
		return errStop
	}
	return nil
}

// logs reads every line of the server's log, from its start to its stop, for
// the person's marks.
func (d *adminDrill) logs() error {
	lines := strings.Split(d.log.String(), "\n")
	// The premise: the failures were logged, so a line that could have held
	// the person's words was there to read.
	for _, want := range []string{"the memory pass: The model call failed", "the title of chat", "a step was not reviewed", "were not summarised", "was not given a recap"} {
		if !strings.Contains(d.log.String(), want) {
			return fmt.Errorf("the server's log says nothing of a failure the drill made (%q), so reading it would prove nothing", want)
		}
	}
	n := d.judgeLog("the server's log", lines)
	n += d.judgeLog("the standard library's log", strings.Split(d.std.String(), "\n"))
	result := "none holds a mark"
	if n > 0 {
		result = fmt.Sprintf("%d HOLD A MARK", n)
	}
	d.report.tried(AreaLog, fmt.Sprintf("every line of the server's log, from its start to its stop (%d lines)", len(lines)), result)
	return nil
}

// judgeLog reports each line that holds a mark, with the marks cut out of
// it, and returns how many do.
func (g *rig) judgeLog(where string, lines []string) int {
	n := 0
	for _, line := range lines {
		found := g.marksIn(line)
		if len(found) == 0 {
			continue
		}
		n++
		for _, m := range g.allMarks() {
			line = strings.ReplaceAll(line, m, "<mark>")
		}
		g.report.reached("%s: a line of %s holds %s: %s", AreaLog, where, strings.Join(found, ", "), strip(string(bytes.TrimSpace([]byte(line)))))
	}
	return n
}
