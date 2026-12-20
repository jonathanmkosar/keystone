package wikijobs

import (
	"errors"
	"net/http"

	"keystone/internal/api"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/crossing"
	"keystone/internal/knowledge/waymarks"
)

// The way across from the built-in store, as two routes (P12-01, decision
// 1072). The work is internal/knowledge/crossing; here it is asked for by
// the signed-in person, for their own store and their own Waymarks.

// MoveState answers GET knowledge/waymarks/move.
type MoveState struct {
	crossing.Counts `json:"counts"`
	// Can says a send would be tried: the person's store is Waymarks and
	// there is something to send. Problem says why not, for a person.
	Can     bool   `json:"can"`
	Problem string `json:"problem,omitempty"`
	// Address is the Waymarks a send goes to.
	Address string `json:"address,omitempty"`
}

// moveState is GET knowledge/waymarks/move. It calls no Waymarks.
func (r *Runner) moveState(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx := req.Context()
	out := MoveState{}
	adapter, err := r.setting(ctx, c.Store, knowledge.SettingAdapter)
	if err != nil {
		r.failed(w, req, c, err)
		return
	}
	address, err := r.setting(ctx, c.Store, waymarks.SettingAddress)
	if err != nil {
		r.failed(w, req, c, err)
		return
	}
	if base, err := checkAddress(address); err == nil {
		out.Address = base
	}
	if out.Counts, err = crossing.State(ctx, c.Store, out.Address); err != nil {
		r.failed(w, req, c, err)
		return
	}
	switch {
	case out.Pages+out.Sources == 0:
		out.Problem = "Keystone's built-in memory holds nothing to send."
	case adapter != StoreWaymarks || out.Address == "":
		out.Problem = "Your memory is not kept in Waymarks. Connect Waymarks first."
	case out.Waiting+out.Changed == 0:
		out.Problem = "Everything Keystone's built-in memory holds is in your Waymarks."
	default:
		out.Can = true
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// move is POST knowledge/waymarks/move.
func (r *Runner) move(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx := req.Context()
	adapter, err := r.setting(ctx, c.Store, knowledge.SettingAdapter)
	if err != nil {
		r.failed(w, req, c, err)
		return
	}
	if adapter != StoreWaymarks {
		api.Error(w, req, http.StatusConflict, "not_set_up", "your memory is not kept in Waymarks: connect Waymarks first")
		return
	}
	out, err := crossing.Send(ctx, c.Store, c.RequestID)
	switch {
	case err == nil:
	case errors.Is(err, knowledge.ErrUnavailable):
		// Nothing was sent: Waymarks is not set up, or did not say which
		// of its spaces are sensitive.
		api.Error(w, req, http.StatusServiceUnavailable, "unavailable", err.Error())
		return
	case errors.Is(err, crossing.ErrBusy):
		api.Error(w, req, http.StatusConflict, "busy", err.Error())
		return
	default:
		r.failed(w, req, c, err)
		return
	}
	r.logf("%s the built-in memory of tenant %s was sent to Waymarks: %d sent, %d again, %d already there, %d held, %d failed, %d left", c.RequestID, c.Store.TenantID(), out.Sent, out.SentAgain, out.Already, out.Held, out.Failed, out.Left)
	api.WriteJSON(w, http.StatusOK, out)
}
