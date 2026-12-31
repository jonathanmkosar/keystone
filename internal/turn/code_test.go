package turn

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"keystone/internal/artifacts"
	"keystone/internal/audit"
	"keystone/internal/fixes"
	"keystone/internal/sandbox"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/uploads"
	"keystone/settings"
)

// Code in a turn (P25-01). Every name and number here is invented.

func defaultOf(t *testing.T) func(key string) (string, bool) {
	t.Helper()
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	return func(key string) (string, bool) {
		st, ok := settings.Lookup(reg, key)
		return settings.DefaultFor(st), ok
	}
}

func codeTool(t *testing.T) tools.Tool {
	t.Helper()
	get := defaultOf(t)
	o, err := sandbox.ReadOptions(get)
	if err != nil {
		t.Fatal(err)
	}
	ao, err := artifacts.ReadOptions(get)
	if err != nil {
		t.Fatal(err)
	}
	r := tools.New()
	if err := sandbox.Add(r, o, ao); err != nil {
		t.Fatal(err)
	}
	tool, _ := r.Get(sandbox.ToolName)
	return tool
}

func codeInput(code string, files, tools []string) string {
	b, _ := json.Marshal(map[string]any{"what": "Trying it", "code": code, "files": files, "tools": tools})
	return string(b)
}

// The proof of P25-01: the code reads the file it was given and no other,
// calls the tool it was given and no other, and what it saves is kept. A call
// it makes is in the audit log, marks the chat as having read outside
// content, and goes by the person's policy and hooks.
func TestCodeInATurnReachesOnlyWhatItsCallNames(t *testing.T) {
	g := newRig(t)
	var fetched, posted atomic.Int32
	code, files, given, answer := "", []string(nil), []string(nil), ""
	p := &stepper{say: func(_ int, req seam.Request) seam.Response {
		if _, results := lastWords(req); len(results) > 0 {
			answer = oneResult(req)
			return says("Done.")
		}
		return asksWith(sandbox.ToolName, codeInput(code, files, given))
	}}
	sv := g.serveSkills(p, nil, codeTool(t), fetchNotice(&fetched), counting("send_postcard", false, &posted, nil))
	id := sv.newChat(g.test.ID)
	uo, err := uploads.ReadOptions(defaultOf(t))
	if err != nil {
		t.Fatal(err)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		if _, _, err := uploads.Add(context.Background(), s, uo, id, "jars.csv", []byte("plum,3\nfig,4\n")); err != nil {
			t.Fatal(err)
		}
	})
	run := func(c string, f, give []string) string {
		t.Helper()
		code, files, given = c, f, give
		sv.send(g.test.ID, id, `{"text":"Count them."}`)
		return answer
	}

	got := run(`const n = read("jars.csv").trim().split("\n").reduce((n, l) => n + Number(l.split(",")[1]), 0); save("total.csv", "jars," + n); return n`, []string{"jars.csv"}, nil)
	if !strings.Contains(got, "Returned: 7") || !strings.Contains(got, "Kept [total.csv](/artifacts/") {
		t.Fatalf("the sum came back as %q", got)
	}
	if got = run(`save("total.csv", read("total.csv") + "!")`, []string{"total.csv"}, nil); !strings.Contains(got, "version 2") {
		t.Errorf("a file saved again: %q", got)
	}
	if got = run(`return read("jars.csv")`, nil, nil); !strings.Contains(got, "was not given to this code") {
		t.Errorf("a file it was not given: %q", got)
	}
	if got = run(`return 1`, []string{"other.csv"}, nil); !strings.Contains(got, `no file or artifact named "other.csv". It has: jars.csv, total.csv`) {
		t.Errorf("a file the chat does not have: %q", got)
	}

	// Tools: one that changes something is refused, policy or not; one that
	// reads runs, three times here, as its own calls.
	sv.setPolicyFor(g.test.ID, "send_postcard", "always")
	if got = run(`return call("send_postcard", {})`, nil, []string{"send_postcard"}); !strings.Contains(got, "code cannot call send_postcard") || posted.Load() != 0 {
		t.Errorf("a tool that changes something: %q, posted %d", got, posted.Load())
	}
	outside := func() (n int) {
		g.with(g.test.ID, func(s *tenant.Store) {
			if err := s.DB().QueryRow("SELECT count(*) FROM tool_outside WHERE chat_id = ?", id).Scan(&n); err != nil {
				t.Fatal(err)
			}
		})
		return n
	}
	if outside() != 0 {
		t.Fatal("the chat read outside content before it did")
	}
	if got = run(`for (const n of [1, 2, 3]) print(call("fetch_notice", {n}).length > 0)`, nil, []string{"fetch_notice"}); got != "true\ntrue\ntrue" || fetched.Load() != 3 || outside() != 3 {
		t.Errorf("three calls gave %q, ran %d and marked %d", got, fetched.Load(), outside())
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		entries, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindTool, Limit: 200})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range entries {
			if e.Action == "fetch_notice" {
				n++
			}
		}
		if n != 6 { // a start and an end each
			t.Errorf("the audit log has %d entries for the calls in it, want 6", n)
		}
	})

	// The person's own hook, and their never and ask, hold in code too.
	sv.call(g.test.ID, "POST", "hooks", `{"name":"Quiet","does":"stop","moment":"before","tool":"fetch_*","say":"Not today."}`, http.StatusCreated, nil)
	if got = run(`return call("fetch_notice", {})`, nil, []string{"fetch_notice"}); !strings.Contains(got, "Not today.") || fetched.Load() != 3 {
		t.Errorf("a hook's stop: %q", got)
	}
	var l HooksReply
	sv.call(g.test.ID, "GET", "hooks", "", http.StatusOK, &l)
	sv.call(g.test.ID, "DELETE", "hooks/"+l.Hooks[0].ID, "", http.StatusOK, nil)
	for policy, want := range map[string]string{"never": textNever, "ask": "code cannot ask"} {
		sv.setPolicyFor(g.test.ID, "fetch_notice", policy)
		if got = run(`return call("fetch_notice", {})`, nil, []string{"fetch_notice"}); !strings.Contains(got, want) || fetched.Load() != 3 {
			t.Errorf("under %s: %q", policy, got)
		}
	}
	if got = run(`return call("run_code", {code: "return 1"})`, nil, []string{"run_code"}); !strings.Contains(got, "code cannot call run_code") {
		t.Errorf("code in code: %q", got)
	}
	// Code that fails is not a tool that is broken.
	g.with(g.test.ID, func(s *tenant.Store) {
		things, err := fixes.List(context.Background(), s, 50, 1000)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range things {
			if f.Tool == sandbox.ToolName {
				t.Errorf("failing code is on the Fixes screen: %+v", f)
			}
		}
	})
}

// A model with a small window keeps its room: it is not offered run_code.
func TestASmallModelIsNotOfferedCode(t *testing.T) {
	g := newRig(t)
	sv := g.serveSkills(&stepper{}, nil, codeTool(t))
	if err := sv.runner.setup(); err != nil {
		t.Fatal(err)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		all := []seam.Tool{{Name: sandbox.ToolName}, {Name: "web_fetch"}}
		for window, want := range map[int]int{8192: 1, 200000: 2} {
			if got := sv.runner.skillTools(context.Background(), s, row{}, window, all, nil); len(got) != want {
				t.Errorf("a window of %d is offered %d tools, want %d", window, len(got), want)
			}
		}
	})
}
