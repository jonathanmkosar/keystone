package turn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/undo"
)

// What a turn's tools did is on the person's list: one that said how it is
// taken back can be undone, once; one that failed to be can be tried again;
// a connector's that says nothing is one row a reply, counted. A tool that
// only reads leaves nothing.
func TestWhatWasDoneIsListedAndTakenBackOnce(t *testing.T) {
	g := newRig(t)
	var ran atomic.Int32
	moor := counting("moor", false, &ran, nil)
	moor.Inside = true
	moor.Run = func(ctx context.Context, _ tools.Input) (string, error) {
		undo.Can(ctx, "Moored the boat", "unmoor", "Casts it off.", map[string]string{"slip": "4"})
		return "moored", nil
	}
	sv := g.serveTools(scripted(t, calls("moor", "poke", "poke", "look")), registry(t, moor, counting("poke", false, &ran, nil), counting("look", true, &ran, nil)), nil)
	broken, undone := true, 0
	sv.runner.o.Undo = undo.Ways{"unmoor": func(_ context.Context, _ *tenant.Store, data json.RawMessage) (string, error) {
		if broken {
			return "", errors.New("the harbour is shut")
		}
		undone++
		return "Cast off from " + string(data), nil
	}}
	for _, name := range []string{"moor", "poke"} {
		sv.call(g.test.ID, "PUT", "tools/"+name+"/policy", `{"policy":"always"}`, http.StatusOK, nil)
	}
	id := sv.newChat(g.test.ID)
	// The second poke comes after outside content, so it asks.
	sv.sendAnswering(g.test.ID, id, `{"text":"Do the task."}`, "approve", nil)
	list := func(who, query string) undo.Page {
		var p undo.Page
		sv.call(who, "GET", "done"+query, "", http.StatusOK, &p)
		return p
	}
	p := list(g.test.ID, "?chat="+id)
	if len(p.Things) != 2 || p.Next != 0 {
		t.Fatalf("the list holds %+v", p)
	}
	poke, moored := p.Things[0], p.Things[1]
	if poke.Tool != "poke" || poke.Times != 2 || !poke.Quiet || moored.Quiet || poke.State != undo.StateCannot || poke.Says == "" {
		t.Errorf("a tool that says nothing is listed as %+v", poke)
	}
	if moored.Did != "Moored the boat" || moored.State != undo.StateCan || moored.Says != "Casts it off." || moored.ChatID != id || moored.TurnID == "" {
		t.Errorf("the other is listed as %+v", moored)
	}
	if other := list(g.ordinary.ID, ""); len(other.Things) != 0 {
		t.Errorf("another person sees %+v", other)
	}
	sv.call(g.ordinary.ID, "POST", "done/"+moored.ID+"/undo", "", http.StatusNotFound, nil)
	sv.call(g.test.ID, "POST", "done/"+poke.ID+"/undo", "", http.StatusConflict, nil)
	sv.call(g.test.ID, "POST", "done/"+moored.ID+"/undo", "", http.StatusBadGateway, nil)
	if again := list(g.test.ID, "").Things[1]; again.State != undo.StateCan || again.Says != "Casts it off." {
		t.Errorf("one that failed to be taken back is %+v", again)
	}
	broken = false
	var got undo.Thing
	sv.call(g.test.ID, "POST", "done/"+moored.ID+"/undo", "", http.StatusOK, &got)
	if got.State != undo.StateUndone || got.Undone == nil || !strings.Contains(got.Says, `"slip":"4"`) {
		t.Errorf("taken back, it is %+v", got)
	}
	sv.call(g.test.ID, "POST", "done/"+moored.ID+"/undo", "", http.StatusConflict, nil)
	if undone != 1 {
		t.Errorf("it was taken back %d times", undone)
	}
	g.with(g.test.ID, func(s *tenant.Store) {
		entries, err := audit.List(context.Background(), s, audit.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range entries {
			if e.Action == "undo moor" {
				n++
			}
		}
		if n != 4 {
			t.Errorf("the two tries are recorded in %d entries, want 4", n)
		}
	})
}
