package wikijobs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"keystone/internal/tenant"
)

// auditLog serves the three calls Writers makes, as Waymarks answers them:
// entries newest first, at most limit of them, older than before.
func auditLog(t *testing.T, token string, grant []string, entries []map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			refuse(w, http.StatusUnauthorized, "unauthenticated", "no valid token")
			return
		}
		switch r.URL.Path {
		case "/v1/whoami":
			answerJSON(w, 200, map[string]any{"name": "keeper", "grant": []map[string]any{{"space": "*", "actions": grant}}})
		case "/v1/principals":
			answerJSON(w, 200, []map[string]string{{"name": "keeper", "kind": "person"}, {"name": "older-notes", "kind": "agent", "tool": "An older program"}, {"name": "keystone-intake", "kind": "agent", "tool": "Keystone"}})
		case "/v1/audit":
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			before, _ := strconv.Atoi(r.URL.Query().Get("before"))
			page := []map[string]any{}
			for i := len(entries) - 1; i >= 0 && len(page) < limit; i-- {
				if id := entries[i]["id"].(int); before == 0 || id < before {
					page = append(page, entries[i])
				}
			}
			answerJSON(w, 200, page)
		default:
			refuse(w, http.StatusNotFound, "not_found", "no such route")
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWhoWroteIsReadFromTheAuditLog(t *testing.T) {
	const token = "invented-admin-token"
	admin := []string{"read", "administer"}
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	var entries []map[string]any
	add := func(minute int, actor, action, outcome, space string) {
		entries = append(entries, map[string]any{"id": len(entries) + 1, "at": start.Add(time.Duration(minute) * time.Minute).Format(time.RFC3339), "actor": actor, "action": action, "outcome": outcome, "space": space})
	}
	g := newRig(t)
	read := func(since time.Time) WritersReport {
		t.Helper()
		g.set("knowledge.waymarks_address", auditLog(t, token, admin, entries).URL)
		var out WritersReport
		g.with(func(s *tenant.Store) {
			var err error
			if out, err = Writers(context.Background(), s, " "+token+"\n", since); err != nil {
				t.Fatal(err)
			}
		})
		return out
	}

	// Before the cutover an older program wrote, and so did a person.
	add(-60, "older-notes", "source.add", "ok", "home")
	add(-50, "keeper", "issue.raise", "ok", "home")
	// After it: calls and an administrator's work, which write nothing.
	add(0, "keeper", "principal.create", "ok", "")
	add(0, "keystone-reader", "api.search", "ok", "")
	if got := read(start); got.OnlyKeystone() || len(got.Writers) != 0 || got.Entries != 2 {
		t.Errorf("with no write since the cutover: %+v; nothing written shows nothing", got)
	}
	// What Waymarks wrote itself is shown, and is nobody's doing.
	add(0, "core", "page.create", "ok", "wiki")
	if got := read(start); got.OnlyKeystone() || len(got.Writers) != 1 || !got.Writers[0].Waymarks {
		t.Errorf("with only Waymarks' own write: %+v", got)
	}
	// More than one page of the log, all of it Keystone's agents' work.
	for i := range auditPage {
		add(1, "keystone-intake", "source.add", "ok", []string{"home", "garden"}[i%2])
	}
	add(2, "keystone-compile", "batch.open", "ok", "")
	add(2, "keystone-compile", "page.create", "ok", "home")
	add(2, "keystone-embedder", "vector.put", "ok", "home")
	add(3, "older-notes", "source.add", "refused", "home")
	got := read(start)
	if !got.OnlyKeystone() || len(got.Writers) != 4 || got.Entries != auditPage+7 {
		t.Fatalf("after the cutover: only %v, %d entries, %+v", got.OnlyKeystone(), got.Entries, got.Writers)
	}
	intake := got.Writers[3]
	if intake.Name != "keystone-intake" || !intake.Keystone || intake.Did["source.add"] != auditPage || strings.Join(intake.Spaces, " ") != "garden home" || intake.Title == "" || !intake.First.Equal(start.Add(time.Minute)) {
		t.Errorf("the intake: %+v", intake)
	}

	// The whole log holds the time before.
	if got := read(time.Time{}); got.OnlyKeystone() || len(got.Writers) != 6 {
		t.Errorf("from the start of the log: %+v", got.Writers)
	}

	// An action Keystone has never heard of counts, and so does one of its
	// own agents doing another's work.
	add(4, "older-notes", "scroll.write", "ok", "home")
	got = read(start)
	if w := got.Writers[len(got.Writers)-1]; got.OnlyKeystone() || w.Name != "older-notes" || w.Keystone || w.Kind != "agent" || w.Tool != "An older program" || w.Did["scroll.write"] != 1 || w.Did["source.add"] != 0 {
		t.Errorf("another agent's write: %+v", got.Writers)
	}
	entries = entries[:len(entries)-1]
	add(4, "keystone-reader", "page.update", "ok", "home")
	got = read(start)
	if w := got.Writers[len(got.Writers)-1]; got.OnlyKeystone() || w.Name != "keystone-reader" || strings.Join(w.Outside, " ") != "page.update" {
		t.Errorf("the reader writing a page: %+v", got.Writers)
	}

	// A token that is not an administrator's reads nothing.
	for name, try := range map[string]string{"a token without administer": token, "a token Waymarks does not know": "invented-other-token", "no token": " "} {
		g.set("knowledge.waymarks_address", auditLog(t, token, []string{"read"}, entries).URL)
		g.with(func(s *tenant.Store) {
			if got, err := Writers(context.Background(), s, try, start); err == nil || strings.Contains(err.Error(), "invented-") || len(got.Writers) != 0 {
				t.Errorf("%s: %+v, error %v", name, got, err)
			}
		})
	}
}

func TestEachAgentsOwnWork(t *testing.T) {
	of := map[string]Job{}
	for _, j := range kept() {
		of[j.Principal] = j
	}
	for _, c := range []struct {
		who, action string
		want        bool
	}{
		{"keystone-reader", "source.add", false}, {"keystone-reader", "page.create", false},
		{"keystone-intake", "source.add", true}, {"keystone-intake", "page.create", false},
		{"keystone-embedder", "vector.put", true}, {"keystone-embedder", "page.update", false},
		{"keystone-compile", "page.create", true}, {"keystone-compile", "page.delete", true}, {"keystone-compile", "issue.raise", false}, {"keystone-compile", "source.add", false},
		{"keystone-lint", "issue.raise", true}, {"keystone-lint", "issue.close", false},
		{"keystone-upkeep", "issue.close", true}, {"keystone-upkeep", "page.erase", false},
		{"keystone-fix-issues", "issue.fix", true}, {"keystone-fix-issues", "page.delete", false},
	} {
		if got := within(of[c.who], c.action); got != c.want {
			t.Errorf("%s doing %s: %v, want %v", c.who, c.action, got, c.want)
		}
	}
}
