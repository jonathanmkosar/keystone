package turn

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Archived chats and pinned projects through the API (P10-13), each rule of
// the contract in docs/plan/SPEC-menus-and-settings.md. Every chat, project
// and word here is invented.

func chatIDs(chats []Chat) []string {
	out := []string{}
	for _, c := range chats {
		out = append(out, c.ID)
	}
	return out
}

// audited reports whether the person's audit log has a call of that action
// that ended with that outcome.
func (g *rig) audited(tenantID, action string, outcome audit.Outcome) bool {
	g.t.Helper()
	found := false
	g.with(tenantID, func(s *tenant.Store) {
		all, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindAPI})
		if err != nil {
			g.t.Fatal(err)
		}
		for _, e := range all {
			if e.Action == action && e.Outcome == outcome && e.Actor == "person" {
				found = true
			}
		}
	})
	return found
}

func TestArchivedChatsThroughTheAPI(t *testing.T) {
	g := newRig(t)
	sv := g.serveManage(nil)
	var kiln, glaze, pots string
	g.with(g.test.ID, func(s *tenant.Store) {
		pots = written(t, s, "Throwing pots", "How wet should the clay be?", "Damp, not sticky.")
		glaze = written(t, s, "Glaze recipes", "A celadon glaze, please.", "Here is one with iron oxide.")
		kiln = written(t, s, "Kiln firing", "How long is a bisque firing?", "About eight hours.")
	})

	var changed Chat
	sv.call(g.test.ID, "PATCH", "chats/"+kiln, `{"starred":true}`, http.StatusOK, &changed)
	sv.call(g.test.ID, "PATCH", "chats/"+kiln, `{"archived":true}`, http.StatusOK, &changed)
	if !changed.Archived || !changed.Starred || changed.Title != "Kiln firing" {
		t.Errorf("the archived chat reads %+v: archived, with its star and title, was expected", changed)
	}
	if !g.audited(g.test.ID, "PATCH /api/v1/chats/"+kiln, audit.OutcomeOK) {
		t.Error("archiving is not in the person's audit log")
	}
	var one ChatReply
	sv.call(g.test.ID, "GET", "chats/"+kiln, "", http.StatusOK, &one)
	if !one.Chat.Archived {
		t.Errorf("the chat read alone is %+v: it should say it is archived", one.Chat)
	}

	// The default list leaves it out; archived=only lists it alone.
	var list ListReply
	sv.call(g.test.ID, "GET", "chats", "", http.StatusOK, &list)
	if got := chatIDs(list.Chats); slices.Contains(got, kiln) || !slices.Contains(got, glaze) || !slices.Contains(got, pots) {
		t.Errorf("the list is %v: it should hold the others and not the archived chat", got)
	}
	shown := len(list.Chats)
	sv.call(g.test.ID, "GET", "chats?starred=true", "", http.StatusOK, &list)
	if slices.Contains(chatIDs(list.Chats), kiln) {
		t.Errorf("the starred list holds %v: an archived chat is in neither Pinned nor Recents", chatIDs(list.Chats))
	}
	sv.call(g.test.ID, "GET", "chats?archived=only", "", http.StatusOK, &list)
	if got := chatIDs(list.Chats); !slices.Equal(got, []string{kiln}) || list.More || !list.Chats[0].Archived {
		t.Errorf("archived=only gave %v (more %v)", got, list.More)
	}
	sv.call(g.test.ID, "GET", "chats?archived=true", "", http.StatusBadRequest, nil)
	sv.call(g.test.ID, "PATCH", "chats/"+pots, `{"archived":true}`, http.StatusOK, nil)
	sv.call(g.test.ID, "GET", "chats?archived=only&limit=1", "", http.StatusOK, &list)
	if got := chatIDs(list.Chats); !slices.Equal(got, []string{kiln}) || !list.More {
		t.Errorf("a page of one archived chat gave %v (more %v), want the one active last and more", got, list.More)
	}
	sv.call(g.test.ID, "PATCH", "chats/"+pots, `{"archived":false}`, http.StatusOK, &changed)
	if changed.Archived {
		t.Errorf("bringing a chat back gave %+v", changed)
	}

	// The table leaves it out, and a search does not find it, unless the
	// archived filter is asked; then it shows only archived chats.
	if table := sv.tableOf(g.test.ID, ""); slices.Contains(rowIDs(table.Rows), kiln) || table.Total != shown {
		t.Errorf("the default table holds %v (total %d, the list %d)", rowIDs(table.Rows), table.Total, shown)
	}
	if got := rowIDs(sv.tableOf(g.test.ID, "?q=bisque").Rows); slices.Contains(got, kiln) {
		t.Errorf("a search without the archived filter found %v", got)
	}
	if got := rowIDs(sv.tableOf(g.test.ID, "?filter=starred").Rows); slices.Contains(got, kiln) {
		t.Errorf("the starred filter without archived found %v", got)
	}
	archived := sv.tableOf(g.test.ID, "?filter=archived")
	if got := rowIDs(archived.Rows); !slices.Equal(got, []string{kiln}) || archived.Total != 1 || !archived.Rows[0].Archived {
		t.Errorf("the archived filter gave %v (total %d)", got, archived.Total)
	}
	if got := rowIDs(sv.tableOf(g.test.ID, "?filter=archived,starred&q=bisque").Rows); !slices.Equal(got, []string{kiln}) {
		t.Errorf("a search under the archived and starred filters found %v", got)
	}
	if got := rowIDs(sv.tableOf(g.test.ID, "?filter=archived&q=celadon").Rows); len(got) != 0 {
		t.Errorf("a search under the archived filter found a chat that is not archived: %v", got)
	}

	// Another person cannot archive it, read it or list it.
	sv.call(g.ordinary.ID, "PATCH", "chats/"+glaze, `{"archived":true}`, http.StatusNotFound, nil)
	sv.call(g.ordinary.ID, "GET", "chats?archived=only", "", http.StatusOK, &list)
	if len(list.Chats) != 0 {
		t.Errorf("another person's archived list holds %v", chatIDs(list.Chats))
	}

	// A new message brings it back, with its star, at the top.
	g.with(g.test.ID, func(s *tenant.Store) {
		path, err := chat.Path(s, kiln)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := chat.Append(s, kiln, chat.NewMessage{ParentID: path[len(path)-1].ID, Role: seam.RoleUser,
			Blocks: []seam.Block{{Type: seam.BlockText, Text: "And a glaze firing?"}}}); err != nil {
			t.Fatal(err)
		}
	})
	sv.call(g.test.ID, "GET", "chats", "", http.StatusOK, &list)
	if got := chatIDs(list.Chats); len(got) != shown+1 || got[0] != kiln || list.Chats[0].Archived || !list.Chats[0].Starred {
		t.Errorf("after a new message the list is %v, with the chat first as %+v", got, list.Chats[0])
	}
}

// The patch of a chat still asks for something to change.
func TestArchivePatchNeedsAField(t *testing.T) {
	g := newRig(t)
	sv := g.serveManage(nil)
	id := sv.newChat(g.test.ID)
	resp := sv.request(g.test.ID, "PATCH", "chats/"+id, `{}`, nil)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "archived") {
		t.Errorf("an empty patch answered %d %s: it should name archived among the fields", resp.StatusCode, raw)
	}
}

func TestPinnedProjectsThroughTheAPI(t *testing.T) {
	g := newRig(t)
	sv := g.serveManage(nil)
	var made ProjectReply
	sv.call(g.test.ID, "POST", "projects", `{"name":"Allotment plans"}`, http.StatusCreated, &made)
	pid := made.Project.ID
	if made.Project.Pinned {
		t.Fatal("a new project is pinned")
	}
	sv.call(g.test.ID, "POST", "projects", `{"name":"Seed swap","pinned":true}`, http.StatusBadRequest, nil)

	var read ProjectReply
	sv.call(g.test.ID, "PATCH", "projects/"+pid, `{"pinned":true}`, http.StatusOK, &read)
	if !read.Project.Pinned {
		t.Errorf("pinning gave %+v", read.Project)
	}
	if !g.audited(g.test.ID, "PATCH /api/v1/projects/"+pid, audit.OutcomeOK) {
		t.Error("pinning is not in the person's audit log")
	}
	var all ProjectsReply
	sv.call(g.test.ID, "GET", "projects", "", http.StatusOK, &all)
	if len(all.Projects) != 1 || !all.Projects[0].Pinned {
		t.Errorf("the list is %+v: the pin should show in it", all.Projects)
	}
	// The list says pinned in its JSON, as the screens read it.
	resp := sv.request(g.test.ID, "GET", "projects", "", nil)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var loose struct {
		Projects []map[string]any `json:"projects"`
	}
	if err := json.Unmarshal(raw, &loose); err != nil || len(loose.Projects) != 1 || loose.Projects[0]["pinned"] != true {
		t.Errorf("the list's JSON is %s", raw)
	}

	// Archiving takes the pin off; an archived project is refused a pin.
	sv.call(g.test.ID, "PATCH", "projects/"+pid, `{"archived":true}`, http.StatusOK, &read)
	if !read.Project.Archived || read.Project.Pinned {
		t.Errorf("archiving gave %+v: archived and unpinned was expected", read.Project)
	}
	resp = sv.request(g.test.ID, "PATCH", "projects/"+pid, `{"pinned":true}`, nil)
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "archived project cannot be pinned") {
		t.Errorf("pinning an archived project answered %d %s", resp.StatusCode, raw)
	}
	if !g.audited(g.test.ID, "PATCH /api/v1/projects/"+pid, audit.OutcomeRefused) {
		t.Error("the refused pin is not in the person's audit log")
	}
	sv.call(g.test.ID, "PATCH", "projects/"+pid, `{"archived":false,"pinned":true}`, http.StatusOK, &read)
	if read.Project.Archived || !read.Project.Pinned {
		t.Errorf("bringing it back and pinning it gave %+v", read.Project)
	}
	sv.call(g.test.ID, "PATCH", "projects/"+pid, `{"pinned":false}`, http.StatusOK, &read)
	if read.Project.Pinned {
		t.Errorf("unpinning gave %+v", read.Project)
	}

	// Another person cannot pin it.
	sv.call(g.ordinary.ID, "PATCH", "projects/"+pid, `{"pinned":true}`, http.StatusNotFound, nil)
}
