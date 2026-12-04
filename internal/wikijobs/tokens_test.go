package wikijobs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Every name and token here is invented.

func (f *fakeWaymarks) asked(action string) int {
	n := 0
	for _, e := range f.entries() {
		if e.Action == action {
			n++
		}
	}
	return n
}

func tokenStates(got TokensReply) map[string]string {
	by := map[string]string{}
	for _, tk := range got.Tokens {
		by[tk.Name] = tk.State
	}
	return by
}

// Keystone says which of the tokens it keeps Waymarks refuses (decision
// 1018), sends none of them back, and the one-step setup issues a new one
// for each refused token and leaves the others as they are.
func TestKeystoneSaysWhichTokensWaymarksRefusesAndTheSetupReplacesThem(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	g.set(SettingTokenCheckEvery, "0s")
	reader := f.token("keystone-reader")
	g.secret("knowledge.waymarks.reader", reader)
	// The intake's token and the compile job's were revoked in Waymarks.
	g.secret("knowledge.waymarks.intake", "invented-token-revoked-one")
	g.secret("knowledge.waymarks.compile", "invented-token-revoked-two")
	admin := f.token("keeper")
	g.serve()

	var got TokensReply
	raw := g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &got)
	if strings.Contains(raw, "invented-token") {
		t.Fatalf("a token was sent back: %s", raw)
	}
	by := tokenStates(got)
	if len(got.Tokens) != 3 || by[TokenReader] != TokenKnown || by[TokenIntake] != TokenRefused || by[JobCompile] != TokenRefused {
		t.Fatalf("the tokens stand as %v, want the reader known and the intake and compile refused", by)
	}
	if got.Refused != 2 || got.Unreachable {
		t.Errorf("%d refused, unreachable %v, want 2 and false", got.Refused, got.Unreachable)
	}

	var done SetupReply
	raw = g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, &done)
	if strings.Contains(raw, "invented-token") || strings.Contains(raw, "invented-issued-token") {
		t.Fatalf("a token was sent back: %s", raw)
	}
	if r := done.Roles[0]; r.Name != TokenReader || r.Made || r.Stored || r.Problem != "" {
		t.Errorf("the reader's token was known and it was changed: %+v", r)
	}
	if r := done.Roles[1]; r.Name != TokenIntake || !r.Stored || r.Problem != "" || !strings.Contains(r.Said, "no longer knew") {
		t.Errorf("the intake's refused token: %+v", r)
	}
	for _, j := range done.Jobs {
		if j.Name == JobCompile && (!j.Stored || !strings.Contains(j.Said, "no longer knew")) {
			t.Errorf("the compile job's refused token: %+v", j)
		}
	}
	g.with(func(s *tenant.Store) {
		if tok, _, _ := s.Secrets().Get("knowledge.waymarks.reader"); tok != reader {
			t.Error("the reader's token was replaced")
		}
		for _, name := range []string{"knowledge.waymarks.intake", "knowledge.waymarks.compile"} {
			if tok, _, _ := s.Secrets().Get(name); tok == "" || strings.HasPrefix(tok, "invented-token-revoked") {
				t.Errorf("%s still holds the refused token", name)
			}
		}
	})

	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &got)
	if got.Refused != 0 {
		t.Errorf("after the setup %d are refused: %v", got.Refused, tokenStates(got))
	}
	for name, state := range tokenStates(got) {
		if state != TokenKnown {
			t.Errorf("after the setup %s is %s", name, state)
		}
	}
}

// An answer stands for knowledge.waymarks_token_check_every, so a screen
// that looks often asks Waymarks once; the setup forgets it.
func TestAnAnswerOnTheTokensStandsForAWhile(t *testing.T) {
	g := newRig(t)
	f := newFakeWaymarks(t)
	g.set("knowledge.adapter", "waymarks")
	g.set("knowledge.waymarks_address", f.server.URL)
	g.set(SettingTokenCheckEvery, "1h")
	g.secret("knowledge.waymarks.reader", f.token("keystone-reader"))
	g.secret("knowledge.waymarks.intake", f.token("keystone-intake"))
	admin := f.token("keeper")
	g.serve()

	var got TokensReply
	for range 3 {
		g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &got)
	}
	if n := f.asked("whoami"); n != 2 {
		t.Errorf("Waymarks was asked who a token is %d times in three looks, want once for each of the two tokens", n)
	}
	if len(got.Tokens) != 2 || got.Refused != 0 {
		t.Errorf("the tokens stand as %v", tokenStates(got))
	}
	before := f.asked("whoami")
	g.call("POST", "wiki-jobs/setup", SetupBody{AdminToken: admin}, http.StatusOK, nil)
	mid := f.asked("whoami")
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &got)
	if f.asked("whoami") == mid || mid == before {
		t.Errorf("after the setup the next look did not ask Waymarks again")
	}
}

// A store that is not Waymarks has no tokens to ask about, and a Waymarks
// that does not answer is unreachable, not refused.
func TestNoTokensForAnotherStoreAndAnUnreachableWaymarks(t *testing.T) {
	g := newRig(t)
	gone := httptest.NewServer(http.NotFoundHandler())
	address := gone.URL
	gone.Close()
	g.set("knowledge.waymarks_address", address)
	g.set(SettingTokenCheckEvery, "0s")
	g.secret("knowledge.waymarks.reader", "invented-token-of-a-reader")
	g.serve()

	var got TokensReply
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &got)
	if len(got.Tokens) != 0 || got.Refused != 0 || got.Unreachable {
		t.Fatalf("a store that is not Waymarks answered %+v", got)
	}
	g.set("knowledge.adapter", "waymarks")
	g.call("GET", "knowledge/waymarks/tokens", nil, http.StatusOK, &got)
	if len(got.Tokens) != 1 || got.Tokens[0].State != TokenUnreachable || got.Refused != 0 || !got.Unreachable {
		t.Fatalf("a Waymarks that does not answer: %+v", got)
	}
}
