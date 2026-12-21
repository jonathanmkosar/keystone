package wikijobs

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/crossing"
	"keystone/internal/schedules"
	"keystone/internal/seam"
	"keystone/internal/tenant"
)

// One round of every Waymarks job on a real Waymarks, from the one-step
// setup to a revoked token put right (P12-01, decision 1070): what
// decisions 1009 and 1018 had only ever done against the fake.
//
// It runs only when asked to, in one of two ways, and skips otherwise:
//
//   - KEYSTONE_WAYMARKS_ADDRESS names a running Waymarks, and
//     KEYSTONE_WAYMARKS_ADMIN_TOKEN_FILE a file that holds an
//     administrator's token for it. The test makes Keystone's own agents
//     there, and writes into a space of its own, named by the time. It is
//     for a test instance: never point it at a Waymarks someone uses.
//   - KEYSTONE_WAYMARKS_BIN names a Waymarks binary. The test starts an
//     instance of its own with a throwaway data folder.
//
// The model is the scripted one, playing each job as its instructions say.

const (
	realAddressEnv   = "KEYSTONE_WAYMARKS_ADDRESS"
	realAdminFileEnv = "KEYSTONE_WAYMARKS_ADMIN_TOKEN_FILE"
	realBinaryEnv    = "KEYSTONE_WAYMARKS_BIN"
)

// realInstance returns a real Waymarks to test against and an
// administrator's token for it, or skips.
func realInstance(t *testing.T) (address, admin string) {
	t.Helper()
	if address = strings.TrimRight(strings.TrimSpace(os.Getenv(realAddressEnv)), "/"); address != "" {
		file := strings.TrimSpace(os.Getenv(realAdminFileEnv))
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s names a Waymarks, and %s must name a file with an administrator's token for it: %v", realAddressEnv, realAdminFileEnv, err)
		}
		return address, strings.TrimSpace(string(raw))
	}
	bin := strings.TrimSpace(os.Getenv(realBinaryEnv))
	if bin == "" {
		t.Skip("no real Waymarks: set " + realBinaryEnv + " to a Waymarks binary, or " + realAddressEnv + " and " + realAdminFileEnv + " to a test instance and its administrator's token")
	}
	dir, err := os.MkdirTemp("", "keystone-waymarks-round-")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		// The instance's mirror may still be writing for a moment.
		for range 40 {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	})
	data := filepath.Join(dir, "waymarks")
	var out, errOut bytes.Buffer
	initCmd := exec.CommandContext(ctx, bin, "init", "--data", data, "--owner", "keeper")
	initCmd.Stdout, initCmd.Stderr = &out, &errOut
	if err := initCmd.Run(); err != nil {
		t.Fatalf("waymarks init: %v: %s", err, errOut.String())
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listen := l.Addr().String()
	l.Close()
	serve := exec.CommandContext(ctx, bin, "serve", "--data", data, "--listen", listen)
	var serveErr bytes.Buffer
	serve.Stdout, serve.Stderr = io.Discard, &serveErr
	if err := serve.Start(); err != nil {
		t.Fatalf("waymarks serve: %v", err)
	}
	t.Cleanup(func() {
		_ = serve.Process.Kill()
		_ = serve.Wait()
	})
	address = "http://" + listen
	deadline := time.Now().Add(20 * time.Second)
	for {
		if resp, err := http.Get(address + "/v1/health"); err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the Waymarks test instance did not answer: %s", serveErr.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	return address, strings.TrimSpace(out.String())
}

// asAdmin makes calls of a real Waymarks under the administrator's token.
type asAdmin struct {
	t              *testing.T
	address, token string
}

func (a asAdmin) call(method, path string, body, into any) {
	a.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.address+path, rd)
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || resp.StatusCode >= 300 {
		a.t.Fatalf("%s %s answered %d: %s", method, path, resp.StatusCode, strings.ReplaceAll(string(raw), a.token, "(a token)"))
	}
	if into != nil {
		if err := json.Unmarshal(env.Data, into); err != nil {
			a.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

// realIssue is an issue as Waymarks lists it.
type realIssue struct {
	ID          int64  `json:"id"`
	PageID      int64  `json:"page_id"`
	Space       string `json:"space"`
	Title       string `json:"title"`
	State       string `json:"state"`
	RaisedBy    string `json:"raised_by"`
	ClosedBy    string `json:"closed_by"`
	CloseReason string `json:"close_reason"`
	FixedIn     int64  `json:"fixed_in"`
}

// idAt finds the id of the item of a JSON list whose field holds a text.
func idAt(list, field, holds string) string {
	var items []map[string]any
	if json.Unmarshal([]byte(list), &items) != nil {
		return "0"
	}
	for _, it := range items {
		if text, _ := it[field].(string); strings.Contains(text, holds) {
			return idText(it["id"])
		}
	}
	return "0"
}

// roundPlayer plays the four Waymarks jobs in one space, each as its
// instructions say: it reads with the job's tools and ends with the one
// JSON answer.
func roundPlayer(space string) func(seam.Request) (seam.Message, bool) {
	in := `{"space": "` + space + `"}`
	answer := func(said, plan string) seam.Message { return says(said + "\n\n```json\n" + plan + "\n```") }
	return func(req seam.Request) (seam.Message, bool) {
		text := allText(req)
		got := results(req)
		switch {
		case strings.Contains(text, "You are the compile job of this person's Waymarks wiki"):
			if got["list_sources"] == "" {
				return calls("whoami", `{}`, "read_schema", `{}`, "list_sources", in), true
			}
			id := idAt(got["list_sources"], "space", space)
			if got["read_source"] == "" {
				return calls("read_source", `{"source_id": `+id+`}`), true
			}
			return answer("I filed the beehives under the garden.", `{"batches": [{"note": "File the beehives from chat", "writes": [`+
				`{"ref": "hives", "space": "`+space+`", "path": "garden/beehives", "title": "Beehives", "body": "`+beehiveFact+` [[source:`+id+`]] Part of [[new:garden|the garden]].", "properties": {"kind": "topic"}, "sources": [`+id+`]},`+
				`{"ref": "garden", "space": "`+space+`", "path": "garden", "title": "Garden", "body": "The allotment by the harbour. See [[new:hives]] [[source:`+id+`]].", "sources": [`+id+`]}]}],`+
				` "report": "Two pages, citing source `+id+`."}`), true

		case strings.Contains(text, "You are the lint job of this person's Waymarks wiki"):
			if got["lint_report"] == "" {
				return calls("whoami", `{}`, "lint_report", in, "list_pages", in, "list_issues", in), true
			}
			hives, garden := idAt(got["list_pages"], "path", "garden/beehives"), idAt(got["list_pages"], "title", "Garden")
			return answer("Two things a person should look at.", `{"issues": [`+
				`{"raise": {"page_id": `+hives+`, "title": "The hives are not dated", "quote": "two beehives", "body": "The page does not say when the hives were counted."}},`+
				`{"raise": {"page_id": `+garden+`, "title": "The garden page is short", "body": "It says only where the allotment is."}}],`+
				` "report": "Two issues raised."}`), true

		case strings.Contains(text, "You are the fix-issues job of this person's Waymarks wiki"):
			if got["list_issues"] == "" {
				return calls("whoami", `{}`, "list_issues", in), true
			}
			issue := idAt(got["list_issues"], "title", "not dated")
			if got["read_issue"] == "" {
				return calls("read_issue", `{"issue_id": `+issue+`}`), true
			}
			var is struct {
				PageID int64 `json:"page_id"`
			}
			_ = json.Unmarshal([]byte(got["read_issue"]), &is)
			if got["read_page"] == "" {
				return calls("read_page", `{"page_id": `+strconv.FormatInt(is.PageID, 10)+`}`), true
			}
			var page struct {
				Rev     int     `json:"rev"`
				Body    string  `json:"body"`
				Sources []int64 `json:"sources"`
			}
			_ = json.Unmarshal([]byte(got["read_page"]), &page)
			body, _ := json.Marshal(strings.Replace(page.Body, "two beehives", "two beehives, counted in the chat this page cites,", 1))
			sources, _ := json.Marshal(page.Sources)
			return answer("The page now says where the count came from.", `{"batches": [{"note": "Say where the count of hives came from, fixes #`+issue+`", "writes": [`+
				`{"page_id": `+strconv.FormatInt(is.PageID, 10)+`, "base_rev": `+strconv.Itoa(page.Rev)+`, "space": "`+space+`", "path": "garden/beehives", "title": "Beehives", "body": `+string(body)+`, "properties": {"kind": "topic"}, "sources": `+string(sources)+`}]}],`+
				` "issues": [{"note": {"issue_id": `+issue+`, "text": "The source is a chat; the page now says so."}}],`+
				` "report": "One issue fixed."}`), true

		case strings.Contains(text, "You are the upkeep job of this person's Waymarks wiki"):
			if got["list_issues"] == "" {
				return calls("whoami", `{}`, "lint_report", in, "list_issues", in), true
			}
			issue := idAt(got["list_issues"], "title", "is short")
			return answer("The daily round.", `{"issues": [`+
				`{"note": {"issue_id": `+issue+`, "text": "A short page is not a wrong one: the one source says no more."}},`+
				`{"close": {"issue_id": `+issue+`, "reason": "not_a_problem"}}],`+
				` "report": "One issue closed. Nothing to compile."}`), true
		}
		return seam.Message{}, false
	}
}

func TestEveryJobRunsARoundOnARealWaymarksFromTheOneStepSetup(t *testing.T) {
	address, adminToken := realInstance(t)
	admin := asAdmin{t, address, adminToken}
	space := "round-" + strconv.FormatInt(time.Now().Unix(), 36)

	g := newRig(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", address)
	g.set("knowledge.memory_space", space)
	g.set(SettingTokenCheckEvery, "0s")
	g.model.play = roundPlayer(space)
	g.serve()

	// 1. The one step (decision 1009): an administrator's token, once.
	var done SetupReply
	raw := g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: adminToken}, http.StatusOK, &done)
	if strings.Contains(raw, adminToken) || strings.Contains(raw, "wm_") {
		t.Fatal("the setup's answer holds a token")
	}
	if len(done.Roles) != 2 || len(done.Jobs) != 4 {
		t.Fatalf("the setup answered %d roles and %d jobs: %s", len(done.Roles), len(done.Jobs), raw)
	}
	for _, j := range append(done.Roles, done.Jobs...) {
		if j.Problem != "" || !j.Stored {
			t.Errorf("%s was not set up: %+v", j.Name, j)
		}
	}
	if done.Search == nil || done.Search.Problem != "" || done.Search.Stored {
		t.Errorf("with no embedding model search by meaning reads %+v", done.Search)
	}
	var tokens TokensReply
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &tokens)
	if len(tokens.Tokens) != 6 || tokens.Refused != 0 || tokens.Unreachable {
		t.Fatalf("after the setup the tokens stand as %v", tokenStates(tokens))
	}

	// 2. A fact told in chat goes in under the intake's own token.
	g.tell(beehiveMessage)
	type realSource struct {
		ID      int64  `json:"id"`
		AddedBy string `json:"added_by"`
	}
	var sources []realSource
	g.waitFor("the memory pass to add the fact", func() bool {
		admin.call("GET", "/v1/sources?space="+space, nil, &sources)
		return len(sources) == 1
	})
	if sources[0].AddedBy != "keystone-intake" {
		t.Errorf("the source was added by %s", sources[0].AddedBy)
	}

	// 3. One round of each job, in the order a wiki is kept.
	round := func(job string) JobState {
		t.Helper()
		var st JobState
		g.call("POST", "wiki-jobs/"+job+"/on", nil, http.StatusOK, &st)
		if !st.On || st.Problem != "" {
			t.Fatalf("switched on, %s reads %+v", job, st)
		}
		var run schedules.Run
		g.call("POST", "wiki-jobs/"+job+"/run", nil, http.StatusCreated, &run)
		st = g.settled(job, run.ID)
		if st.LastWritten.State != stateApplied {
			t.Fatalf("the %s run was %s: %s", job, st.LastWritten.State, st.LastWritten.Summary)
		}
		return st
	}
	issues := func() map[string]realIssue {
		t.Helper()
		var list []realIssue
		admin.call("GET", "/v1/issues?state=all&space="+space, nil, &list)
		out := map[string]realIssue{}
		for _, is := range list {
			out[is.Title] = is
		}
		return out
	}

	round(JobCompile)
	var pages []fakePage
	admin.call("GET", "/v1/pages?space="+space, nil, &pages)
	if len(pages) != 2 {
		t.Fatalf("after compile the space holds %d pages", len(pages))
	}

	round(JobLint)
	got := issues()
	dated, short := got["The hives are not dated"], got["The garden page is short"]
	if len(got) != 2 || dated.State != "open" || short.State != "open" || dated.RaisedBy != "keystone-lint" || short.RaisedBy != "keystone-lint" {
		t.Fatalf("after lint the issues are %+v", got)
	}

	round(JobFixIssues)
	got = issues()
	if is := got["The hives are not dated"]; is.State != "closed" || is.CloseReason != "fixed" || is.FixedIn == 0 || is.ClosedBy != "keystone-fix-issues" {
		t.Errorf("after fix-issues the issue it fixed is %+v", is)
	}
	if is := got["The garden page is short"]; is.State != "open" {
		t.Errorf("fix-issues closed an issue it did not work on: %+v", is)
	}
	var hives fakePage
	admin.call("GET", "/v1/spaces/"+space+"/pages/garden/beehives", nil, &hives)
	if hives.Rev != 2 || !strings.Contains(hives.Body, "counted in the chat this page cites") || len(hives.Sources) != 1 {
		// Revision 1 is the page as the compile job's batch left it: the
		// second write of it, with its link's id, was in the same batch.
		// Revision 2 is the fix.
		t.Errorf("the fixed page is %+v", hives)
	}

	round(JobUpkeep)
	if is := issues()["The garden page is short"]; is.State != "closed" || is.CloseReason != "not_a_problem" || is.ClosedBy != "keystone-upkeep" {
		t.Errorf("after upkeep the issue it closed is %+v", is)
	}

	// 4. Waymarks' own audit log: each job under its own principal, and
	// nothing written by a principal whose role does not write it.
	var entries []struct {
		Actor   string `json:"actor"`
		Action  string `json:"action"`
		Outcome string `json:"outcome"`
		Space   string `json:"space"`
	}
	admin.call("GET", "/v1/audit?limit=1000&space="+space, nil, &entries)
	by := map[string]map[string]bool{}
	for _, e := range entries {
		if e.Outcome != "ok" {
			t.Errorf("%s by %s was %s", e.Action, e.Actor, e.Outcome)
			continue
		}
		if by[e.Actor] == nil {
			by[e.Actor] = map[string]bool{}
		}
		by[e.Actor][e.Action] = true
	}
	for actor, did := range map[string][]string{
		"keystone-intake":     {"source.add"},
		"keystone-compile":    {"page.create"},
		"keystone-lint":       {"issue.raise"},
		"keystone-fix-issues": {"page.update", "issue.note"},
		"keystone-upkeep":     {"issue.note", "issue.close"},
	} {
		for _, action := range did {
			if !by[actor][action] {
				t.Errorf("Waymarks' audit log has no %s by %s in %s: %v", action, actor, space, by[actor])
			}
		}
	}
	for actor, did := range by {
		for action := range did {
			writes := !strings.HasPrefix(action, "api.")
			switch {
			case !writes:
			case !strings.HasPrefix(actor, "keystone-"):
				t.Errorf("%s wrote in %s: %s", actor, space, action)
			case actor == "keystone-reader":
				t.Errorf("the reader wrote: %s", action)
			case actor == "keystone-intake" && action != "source.add":
				t.Errorf("the intake did more than add a source: %s", action)
			}
		}
	}

	// 5. A token revoked in Waymarks (decision 1018): Keystone says which,
	// and the same one step puts it right and leaves the rest alone.
	admin.call("DELETE", "/v1/principals/keystone-lint/tokens", nil, nil)
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &tokens)
	states := tokenStates(tokens)
	if tokens.Refused != 1 || states[JobLint] != TokenRefused || states[TokenReader] != TokenKnown {
		t.Fatalf("after the lint job's token was revoked the tokens stand as %v", states)
	}
	done = SetupReply{}
	raw = g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: adminToken}, http.StatusOK, &done)
	if strings.Contains(raw, adminToken) || strings.Contains(raw, "wm_") {
		t.Fatal("the setup's answer holds a token")
	}
	for _, j := range append(done.Roles, done.Jobs...) {
		switch {
		case j.Problem != "":
			t.Errorf("%s: %s", j.Name, j.Problem)
		case j.Name == JobLint && (!j.Stored || j.Made || !strings.Contains(j.Said, "no longer knew")):
			t.Errorf("the lint job's refused token: %+v", j)
		case j.Name != JobLint && (j.Stored || j.Made):
			t.Errorf("%s had a token Waymarks knows, and it was changed: %+v", j.Name, j)
		}
	}
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &tokens)
	if tokens.Refused != 0 || len(tokens.Tokens) != 6 {
		t.Errorf("after connecting again the tokens stand as %v", tokenStates(tokens))
	}
	// And the job runs again under its new token.
	g.model.play = func(req seam.Request) (seam.Message, bool) {
		if strings.Contains(allText(req), "You are the lint job") {
			if results(req)["lint_report"] == "" {
				return calls("lint_report", `{"space": "`+space+`"}`), true
			}
			return says("Nothing new.\n\n```json\n{\"report\": \"Nothing to raise.\"}\n```"), true
		}
		return seam.Message{}, false
	}
	round(JobLint)
}

// Connecting in one step, on a real Waymarks (decision 1071): a person
// with no store, no address and no token gives the address and an
// administrator's token, and is on Waymarks with a reader and an intake
// that hold the least grant each needs.
func TestOneStepConnectsARealWaymarks(t *testing.T) {
	address, adminToken := realInstance(t)
	admin := asAdmin{t, address, adminToken}
	space := "connect-" + strconv.FormatInt(time.Now().Unix(), 36)

	g := newRig(t)
	g.set("knowledge.memory_space", space)
	g.serve()

	var got ConnectReply
	raw := g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: address + "/", AdminToken: adminToken}, http.StatusOK, &got)
	if strings.Contains(raw, adminToken) || strings.Contains(raw, "wm_") {
		t.Fatal("the answer holds a token")
	}
	if got.Address != address || got.Adapter != StoreWaymarks || !got.Switched || !got.Store.Answers || got.Store.Pages < 1 {
		t.Fatalf("the reply is %s", raw)
	}
	for _, role := range got.Roles {
		if !role.Stored || role.Problem != "" {
			t.Errorf("%s: %+v", role.Name, role)
		}
	}
	if len(got.Roles) != 2 || len(got.Jobs) != 0 {
		t.Errorf("%d roles and %d jobs", len(got.Roles), len(got.Jobs))
	}
	if kept := g.waymarksSecrets(); len(kept) != 2 {
		t.Errorf("the vault holds %v", kept)
	}
	for name, want := range map[string]string{"keystone-reader": "read search", "keystone-intake": "add_sources"} {
		var p struct {
			Kind  string       `json:"kind"`
			Grant []grantEntry `json:"grant"`
		}
		admin.call("GET", "/v1/principals/"+name, nil, &p)
		if p.Kind != "agent" || len(p.Grant) != 1 || p.Grant[0].Space != "*" || strings.Join(p.Grant[0].Actions, " ") != want {
			t.Errorf("in Waymarks %s is a %s that may %+v, want %s in every normal space", name, p.Kind, p.Grant, want)
		}
	}
	// The store works at once, each call under its own token.
	g.tell(beehiveMessage)
	var sources []struct {
		AddedBy string `json:"added_by"`
	}
	g.waitFor("the memory pass to add the fact", func() bool {
		admin.call("GET", "/v1/sources?space="+space, nil, &sources)
		return len(sources) == 1
	})
	if sources[0].AddedBy != "keystone-intake" {
		t.Errorf("the source was added by %s", sources[0].AddedBy)
	}
	// A token that is not an administrator's changes nothing there.
	var tokens TokensReply
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &tokens)
	if tokens.Refused != 0 || len(tokens.Tokens) != 2 {
		t.Errorf("the tokens stand as %v", tokenStates(tokens))
	}
}

// The way across, on a real Waymarks (decision 1072): what the built-in
// store holds goes as sources under the intake's own token, a sensitive
// page only once Waymarks marks its space sensitive and lets Keystone in,
// and a changed page as a source that replaces the first.
func TestTheBuiltInStoreIsSentToARealWaymarks(t *testing.T) {
	address, adminToken := realInstance(t)
	admin := asAdmin{t, address, adminToken}
	stamp := strconv.FormatInt(time.Now().Unix(), 36)
	home, health := "cross-"+stamp+"-home", "cross-"+stamp+"-health"

	g := newRig(t)
	g.set("knowledge.adapter", "built-in")
	cited := g.kept(home, health, "Kitchen Notes")
	g.serve()
	g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: address, AdminToken: adminToken}, http.StatusOK, nil)

	type realSource struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		Space      string `json:"space"`
		Origin     string `json:"origin"`
		AddedBy    string `json:"added_by"`
		Replaces   int64  `json:"replaces"`
		ReplacedBy int64  `json:"replaced_by"`
	}
	in := func(space string) map[string]realSource {
		t.Helper()
		var list []realSource
		admin.call("GET", "/v1/sources?space="+space, nil, &list)
		out := map[string]realSource{}
		for _, s := range list {
			if s.ReplacedBy == 0 {
				out[s.Name] = s
			}
			if s.AddedBy != "keystone-intake" {
				t.Errorf("the source %d was added by %s", s.ID, s.AddedBy)
			}
		}
		return out
	}
	textOf := func(id int64) string {
		t.Helper()
		var got struct {
			Text string `json:"text"`
		}
		admin.call("GET", "/v1/sources/"+strconv.FormatInt(id, 10)+"/text", nil, &got)
		return got.Text
	}

	var done crossing.Report
	raw := g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if strings.Contains(raw, "wm_") {
		t.Fatal("the answer holds a token")
	}
	if done.Sent != 3 || done.Held != 2 || done.Failed != 0 || len(done.Items) != 2 {
		t.Fatalf("the first send: %s", raw)
	}
	for _, it := range done.Items {
		switch {
		case it.Title == "Sleep notes" && strings.Contains(it.Why, "sensitive here"):
		case it.Title == "Kettle" && strings.Contains(it.Why, "Waymarks would not take it"):
			t.Logf("Waymarks on a space it cannot name: %s", it.Why)
		default:
			t.Errorf("held: %+v", it)
		}
	}
	there := in(home)
	order, page := there["seed-order"], there["garden/beds.md"]
	if len(there) != 3 || order.ID == 0 || page.ID == 0 {
		t.Fatalf("Waymarks holds %+v in %s", there, home)
	}
	want := "# Raised beds\n\nThe raised beds get tomatoes and basil [[source:" + strconv.FormatInt(order.ID, 10) + "]]. The fence is new.\n"
	if got := textOf(page.ID); got != want {
		t.Errorf("the page there is %q, want %q", got, want)
	}
	var none []realSource
	admin.call("GET", "/v1/sources?space="+health, nil, &none)
	if len(none) != 0 {
		t.Errorf("the sensitive page went to a space Waymarks does not mark sensitive: %+v", none)
	}

	// The owner makes the sensitive space in Waymarks and lets Keystone's
	// reader and intake into it, by name.
	admin.call("PUT", "/v1/spaces/"+health, map[string]string{"label": "sensitive", "title": "Health"}, nil)
	for name, actions := range map[string][]string{"keystone-reader": {"read", "search"}, "keystone-intake": {"add_sources"}} {
		var p struct {
			Grant []grantEntry `json:"grant"`
		}
		admin.call("GET", "/v1/principals/"+name, nil, &p)
		// A standing instance is used again: its grants go back as they were.
		was := p.Grant
		t.Cleanup(func() {
			admin.call("PUT", "/v1/principals/"+name+"/grant", map[string]any{"grant": was}, nil)
		})
		admin.call("PUT", "/v1/principals/"+name+"/grant", map[string]any{"grant": append(slices.Clone(was), grantEntry{Space: health, Actions: actions})}, nil)
	}
	// And a page changes here.
	g.builtinStore(func(_ *tenant.Store, store knowledge.Store) {
		if _, err := store.WritePage(context.Background(), knowledge.NewPage{Space: home, Path: "garden/beds", Title: "Raised beds", Kind: "project",
			Body: "The raised beds get tomatoes, basil and beans [[source:" + cited + "]].", Sources: []string{cited}}); err != nil {
			t.Fatal(err)
		}
	})
	done = crossing.Report{}
	raw = g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.SentAgain != 1 || done.Sent != 1 || done.Already != 2 || done.Held != 1 || len(done.Items) != 1 {
		t.Fatalf("the second send: %s", raw)
	}
	again := in(home)["garden/beds.md"]
	if again.ID == page.ID || again.Replaces != page.ID || !strings.Contains(textOf(again.ID), "beans") {
		t.Errorf("the changed page there is %+v, replacing %d", again, page.ID)
	}
	if sleep := in(health)["sleep.md"]; sleep.ID == 0 || !strings.Contains(textOf(sleep.ID), "insomnia") {
		t.Errorf("the sensitive page there: %+v", sleep)
	}
	// Keystone reads it back as sensitive, which is what holds it to a
	// local or trusted model.
	g.with(func(s *tenant.Store) {
		store, err := knowledge.Open(context.Background(), "waymarks", s)
		if err != nil {
			t.Fatal(err)
		}
		defer store.Close()
		hits, err := store.Search(context.Background(), knowledge.Query{Text: "insomnia", Space: health})
		if err != nil || len(hits) != 1 || hits[0].Label != knowledge.LabelSensitive {
			t.Errorf("recall finds %+v, error %v, want the one sensitive source", hits, err)
		}
	})

	done = crossing.Report{}
	g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, &done)
	if done.Sent+done.SentAgain != 0 || done.Already != 4 {
		t.Errorf("the third send: %+v", done)
	}
}

// The cutover's proof, on a real Waymarks: its own audit log says who
// wrote. First only Keystone's agents; then another agent writes, as an
// older program that was not switched off would, and the check names it.
func TestWhoWroteIsReadFromARealWaymarks(t *testing.T) {
	address, adminToken := realInstance(t)
	admin := asAdmin{t, address, adminToken}
	stamp := strconv.FormatInt(time.Now().UnixNano(), 36)
	home := "writers-" + stamp

	// Waymarks' times are whole seconds, and a standing instance was
	// written to just before by another test: wait for the next second.
	since := time.Now().UTC().Truncate(time.Second).Add(time.Second)
	time.Sleep(time.Until(since))

	g := newRig(t)
	g.set("knowledge.adapter", "built-in")
	g.kept(home, home+"-health", "Kitchen Notes")
	g.serve()
	g.call("POST", "knowledge/waymarks/connect", ConnectBody{Address: address, AdminToken: adminToken}, http.StatusOK, nil)
	g.call("POST", "knowledge/waymarks/move", nil, http.StatusOK, nil)

	who := func() WritersReport {
		t.Helper()
		var out WritersReport
		g.with(func(s *tenant.Store) {
			var err error
			if out, err = Writers(context.Background(), s, adminToken, since); err != nil {
				t.Fatal(err)
			}
		})
		return out
	}
	got := who()
	if !got.OnlyKeystone() || len(got.Writers) != 1 || got.Writers[0].Name != "keystone-intake" || got.Writers[0].Did["source.add"] != 3 {
		t.Fatalf("after Keystone alone wrote: %+v", got)
	}

	older := "older-notes-" + stamp
	admin.call("POST", "/v1/principals", map[string]any{"name": older, "kind": "agent", "tool": "An older program", "grant": []grantEntry{{Space: "*", Actions: []string{"add_sources"}}}}, nil)
	var issued struct {
		Token string `json:"token"`
	}
	admin.call("POST", "/v1/principals/"+older+"/tokens", map[string]string{"label": "test"}, &issued)
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	for _, f := range [][2]string{{"space", home}, {"name", "left-on.md"}, {"media_type", "text/markdown"}, {"text", "An invented note."}} {
		_ = mw.WriteField(f[0], f[1])
	}
	file, _ := mw.CreateFormFile("file", "left-on.md")
	_, _ = file.Write([]byte("An invented note."))
	_ = mw.Close()
	req, err := http.NewRequest("POST", address+"/v1/sources", &form)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+issued.Token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("the older program's source answered %d", resp.StatusCode)
	}
	got = who()
	if got.OnlyKeystone() || len(got.Writers) != 2 {
		t.Fatalf("after another agent wrote: %+v", got)
	}
	for _, w := range got.Writers {
		if w.Name == older && (w.Keystone || w.Kind != "agent" || w.Tool != "An older program" || w.Did["source.add"] != 1) {
			t.Errorf("the other writer is %+v", w)
		}
	}
	admin.call("DELETE", "/v1/principals/"+older+"/tokens", nil, nil)
}
