package turn

import (
	"errors"
	"net/http"

	"keystone/internal/api"
	"keystone/internal/knowledge"
)

// A group of the Memory screen marked sensitive, or normal again (P6-11).
// The group is a space of the person's knowledge store, and its label is
// what fixed rule 3 is held by: content from a sensitive space reaches only
// models marked local or trusted. docs/architecture/memory-pages.md
// describes it.

// MemorySpaceLabel is what a person asks a space to be, and the answer.
type MemorySpaceLabel struct {
	Name      string `json:"name,omitempty"`
	Sensitive bool   `json:"sensitive"`
}

// memorySpaceLabel marks one space. The label is the person's own to set,
// both ways. Marking a space sensitive takes nothing back that was sent
// before; it holds from the next read.
func (r *Runner) memorySpaceLabel(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body MemorySpaceLabel
	if !api.ReadJSON(w, req, &body) {
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	name := req.PathValue("name")
	label := knowledge.LabelNormal
	if body.Sensitive {
		label = knowledge.LabelSensitive
	}
	err := ks.SetLabel(req.Context(), name, label)
	switch {
	case errors.Is(err, knowledge.ErrNotSupported):
		api.Error(w, req, http.StatusConflict, "cannot_change", "your knowledge store labels its own spaces; mark this one there")
	case err != nil:
		r.pageFailed(w, req, c, err)
	default:
		r.factsLabel(req.Context(), c.Store, name, body.Sensitive) // P22-06, facts.go
		r.logf("turns: %s: tenant %s marked a space of their knowledge store %s", c.RequestID, c.Store.TenantID(), label)
		api.WriteJSON(w, http.StatusOK, MemorySpaceLabel{Name: name, Sensitive: body.Sensitive})
	}
}
