package turn

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/portable"
	"keystone/internal/memfile"
	"keystone/internal/tenantsettings"
)

// A copy is saved, sealed or open, and brought in by another person, over
// the routes the Memory screen uses (P28-01).
func TestAMemoryIsCopiedOverTheRoutes(t *testing.T) {
	g := newRig(t)
	for _, id := range []string{g.test.ID, g.ordinary.ID} {
		g.setFor(id, tenantsettings.Person, knowledge.SettingAdapter, "built-in")
	}
	sv := g.serveScreens()
	sv.call(g.ordinary.ID, "POST", "memory/copy", `{"open":true}`, http.StatusConflict, nil)
	var page MemoryPageView
	sv.call(g.test.ID, "POST", "memory/pages", `{"space":"topics","title":"The tide table","summary":"","body":"- High at noon"}`, http.StatusCreated, &page)
	sv.call(g.test.ID, "PUT", "memory/spaces/topics", `{"sensitive":true}`, http.StatusOK, nil)

	save := func(body, name string) []byte {
		resp := sv.request(g.test.ID, "POST", "memory/copy", body, nil)
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Disposition"), name) || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("the copy answered %d with %v: %.200s", resp.StatusCode, resp.Header, raw)
		}
		return raw
	}
	sealed := save(`{"passphrase":"wet sand and gulls"}`, ".ksmem")
	open := save(`{"open":true}`, ".mem.zip")
	if !memfile.IsSealed(sealed) || strings.Contains(string(sealed), "tide") {
		t.Error("the copy is not sealed")
	}

	send := func(file []byte, passphrase string) string {
		raw, _ := json.Marshal(MemoryCopyIn{File: file, Passphrase: passphrase})
		return string(raw)
	}
	sv.call(g.ordinary.ID, "POST", "memory/copy/in", send(sealed, "not the passphrase"), http.StatusForbidden, nil)
	sv.call(g.ordinary.ID, "POST", "memory/copy/in", send(sealed[:len(sealed)-9], "wet sand and gulls"), http.StatusBadRequest, nil)
	sv.call(g.ordinary.ID, "POST", "memory/copy/in", send(open, "wet sand and gulls"), http.StatusBadRequest, nil)
	var in portable.Taken
	sv.call(g.ordinary.ID, "POST", "memory/copy/in", send(sealed, "wet sand and gulls"), http.StatusOK, &in)
	if in.Added != 1 || len(in.Skipped) != 0 {
		t.Errorf("bringing it in did %+v", in)
	}
	// The open form goes the way of any export, and finds it all there.
	sv.call(g.ordinary.ID, "POST", "memory/import", string(open), http.StatusOK, &in)
	if in.Same != 1 || in.Added != 0 {
		t.Errorf("the open copy did %+v", in)
	}
	var theirs MemoryOverview
	sv.call(g.ordinary.ID, "GET", "memory", "", http.StatusOK, &theirs)
	if len(theirs.Spaces) != 1 || !theirs.Spaces[0].Sensitive || theirs.Spaces[0].Pages[0].Title != "The tide table" {
		t.Errorf("their Memory screen shows %+v", theirs.Spaces)
	}

	for _, body := range []string{`{}`, `{"passphrase":"short"}`, `{"open":true,"passphrase":"wet sand and gulls"}`} {
		sv.call(g.test.ID, "POST", "memory/copy", body, http.StatusBadRequest, nil)
	}
}
