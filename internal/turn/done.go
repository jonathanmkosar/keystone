package turn

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/fixes"
	"keystone/internal/hooks"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/undo"
)

// What was done, with how to undo it (P23-02, decision 1120): the turn's side
// of internal/undo. A call that changed something and gave its result is put
// on the person's list, and the routes list it and take a thing back.

const (
	undoSkill = "skill_kept"
	undoHook  = "hook_kept"
	donePage  = 50
)

// noteDone puts a call that ran on the list: what the tool said it did, or
// one that changes something outside Keystone and said nothing.
func (r *Runner) noteDone(ctx context.Context, s *tenant.Store, t row, c tools.Call, res tools.Result, noted func() (undo.Note, bool)) {
	note, ok := noted()
	ctx = context.WithoutCancel(ctx)
	var err error
	switch tool, known := r.toolFor(t, c.Name); {
	case ok: // a tool says so once it is done, whatever became of its result
		err = undo.Keep(ctx, s, t.ChatID, t.ID, c.ID, c.Name, note, time.Now())
	case known && res.Status == tools.StatusOK && !tool.ReadOnly && !tool.Inside:
		err = undo.KeepOther(ctx, s, t.ChatID, t.ID, c.ID, c.Name, tools.Summary(tool, c.Input), time.Now())
	}
	if err != nil {
		r.logf("turns: %s turn %s: noting what %s did: %v", t.requestID, t.ID, c.Name, err)
	}
}

type keptSkill struct {
	ID string `json:"id"`
	// Changed says it was there before, and At is when it was kept.
	Changed bool      `json:"changed,omitempty"`
	At      time.Time `json:"at"`
}

type keptHook struct {
	ID string `json:"id"`
	// Was is the hook as it was, when it was there before.
	Was *hooks.Rule `json:"was,omitempty"`
	At  time.Time   `json:"at"`
}

var errKept = errors.New("what was kept of it does not read")

func undoSkillKept(ctx context.Context, s *tenant.Store, data json.RawMessage) (string, error) {
	var k keptSkill
	if json.Unmarshal(data, &k) != nil {
		return "", errKept
	}
	now, err := skills.Get(ctx, s, k.ID)
	switch {
	case errors.Is(err, skills.ErrNotFound):
		return "", undo.Refused{Why: "The skill is not there any more."}
	case err != nil:
		return "", err
	case !now.Changed.Equal(k.At):
		return "", undo.Refused{Why: "The skill was changed since, so it was left as it is."}
	case k.Changed:
		_, err = skills.Back(ctx, s, k.ID)
		if errors.Is(err, skills.ErrInvalid) {
			err = undo.Refused{Why: err.Error()}
		}
		return "The skill is as it was.", err
	}
	return "The skill is removed.", skills.Remove(ctx, s, k.ID)
}

func undoHookKept(ctx context.Context, s *tenant.Store, data json.RawMessage) (string, error) {
	var k keptHook
	if json.Unmarshal(data, &k) != nil {
		return "", errKept
	}
	now, err := hooks.Get(ctx, s, k.ID)
	switch {
	case errors.Is(err, hooks.ErrNotFound):
		return "", undo.Refused{Why: "The hook is not there any more."}
	case err != nil:
		return "", err
	case !now.Changed.Equal(k.At):
		return "", undo.Refused{Why: "The hook was changed since, so it was left as it is."}
	case k.Was != nil:
		l, err := hookLimits(ctx, s)
		if err == nil {
			_, err = hooks.Change(ctx, s, l, k.ID, *k.Was)
		}
		return "The hook is as it was.", err
	}
	return "The hook is removed.", hooks.Remove(ctx, s, k.ID)
}

// ways are the ways back this server knows: the turn's own, and what
// Options.Undo gives.
func (r *Runner) ways() undo.Ways {
	out := undo.Ways{undoSkill: undoSkillKept, undoHook: undoHookKept, undoFact: r.undoFactCorrected}
	maps.Copy(out, r.o.Undo)
	return out
}

// DoneRoutes returns the routes of what was done, served by r.
func DoneRoutes(r *Runner) []api.Route {
	const list = api.Prefix + "done"
	return []api.Route{
		{
			Method: "GET", Path: list, Handle: r.listDone, Reply: undo.Page{},
			Summary: "What the agent did for you that changed something, newest first, a page at a time: each with whether it can be undone, and what undoing it does or why it cannot be.",
			Query: []api.Param{{Name: "chat", Description: "Only what was done in this chat."},
				{Name: "before", Description: "The next of the page before. Absent for the newest page."}},
		},
		{
			Method: "POST", Path: list + "/{thing}/undo", Handle: r.undoDone, Reply: undo.Thing{},
			Summary: "Undo one thing. It takes no body. A thing that changed since is left as it is (409 changed), and one that cannot be undone, or is undone, answers 409 cannot. One that fails can be tried again (502 failed).",
		},
	}
}

func (r *Runner) listDone(w http.ResponseWriter, req *http.Request, c api.Call) {
	before, err := strconv.ParseInt(req.URL.Query().Get("before"), 10, 64)
	if v := req.URL.Query().Get("before"); v != "" && (err != nil || before < 1) {
		api.Error(w, req, http.StatusBadRequest, "bad_request", "before is the next of a page.")
		return
	}
	out, err := undo.List(req.Context(), c.Store, strings.TrimSpace(req.URL.Query().Get("chat")), before, donePage)
	if err != nil {
		r.logf("turns: %s reading what was done: %v", c.RequestID, err)
		api.Error(w, req, http.StatusInternalServerError, "failed", "What was done could not be read.")
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (r *Runner) undoDone(w http.ResponseWriter, req *http.Request, c api.Call) {
	got, err := r.ways().Undo(req.Context(), c.Store, req.PathValue("thing"), c.RequestID, api.ActorPerson, time.Now())
	var no undo.Refused
	switch {
	case errors.Is(err, undo.ErrNotFound):
		api.Error(w, req, http.StatusNotFound, "not_found", "There is no such thing on your list.")
	case errors.As(err, &no):
		api.Error(w, req, http.StatusConflict, "changed", no.Why)
	case errors.Is(err, undo.ErrCannot):
		api.Error(w, req, http.StatusConflict, "cannot", "This cannot be undone, or it is undone already.")
	case err != nil:
		r.logf("turns: %s undoing %s: %v", c.RequestID, req.PathValue("thing"), err)
		api.Error(w, req, http.StatusBadGateway, "failed", "It was not undone: "+err.Error()+".")
	default:
		if err := r.setup(); err == nil && got.Tool != "memory" { // P27-01: a fix taken back is not a new fault
			r.notice(req.Context(), c.Store, fixes.Noticed{Key: "undone:" + got.Tool, How: fixes.Undone, ChatID: got.ChatID, TurnID: got.TurnID, Tool: got.Tool, What: "You took this back: " + got.Did})
		}
		api.WriteJSON(w, http.StatusOK, got)
	}
}
