package api

import (
	"net/http"
	"regexp"

	"keystone/internal/audit"
)

// Views at the door (P15-04). A view is a part of Keystone a person may or
// may not have, and a view that is off is off: the routes that are its own
// are refused, not only left out of a menu. internal/views says which
// routes are whose and who has what; this package reads no setting, so it
// is told. A Route carries its view's id, and Options.ViewOff answers for
// one person.
//
// The refusal is made inside audit.Wrap, after the session resolved to the
// one tenant's store, so it is in that person's own audit log like any
// other refused call, and the route's handler never runs.

var viewShape = regexp.MustCompile(`^[a-z][a-z.]{0,62}[a-z]$`)

// CodeViewOff is the code of the refusal.
const CodeViewOff = "view_off"

// viewRefused answers a call to a route of a view the person does not
// have, and reports whether it did. A view whose state cannot be read
// refuses the call too: the door does not open on a guess.
func viewRefused(w http.ResponseWriter, r *http.Request, o Options, h *held, view string) bool {
	if o.ViewOff == nil {
		return false
	}
	off, err := o.ViewOff(r.Context(), h.store, view)
	if err != nil {
		o.Log.Printf("%s the views of tenant %s could not be read, so the call was refused: %v", audit.RequestID(r.Context()), h.store.TenantID(), err)
		Error(w, r, http.StatusInternalServerError, "failed", "the call failed")
		return true
	}
	if !off {
		return false
	}
	Error(w, r, http.StatusForbidden, CodeViewOff, "This is not part of your Keystone. Ask the admin if you need it.")
	return true
}
