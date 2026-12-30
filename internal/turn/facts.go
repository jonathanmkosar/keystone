package turn

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"keystone/internal/api"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/facts"
	"keystone/internal/knowledge/memory"
	"keystone/internal/tenant"
)

// This file keeps the fact ledger beside the memory pass (P22-06). The
// pass's own record stands without it: a ledger that cannot be written is a
// line in the log.

// learned writes the facts a pass added into the ledger.
func (r *Runner) learned(ctx context.Context, s *tenant.Store, t row, adapter string, src knowledge.Source, words []string) {
	list := make([]facts.Fact, len(words))
	for i, w := range words {
		list[i] = facts.Fact{Words: w, Adapter: adapter, Space: src.Space, SourceID: src.ID, SaidIn: facts.InChat, Ref: t.ChatID + "/" + t.ID,
			Stated: true, Sensitive: src.Label.Sensitive(), Seen: t.Created}
	}
	if err := facts.Learn(ctx, s, list...); err != nil {
		r.logf("turns: %s turn %s: the fact ledger: %v", t.requestID, t.ID, err)
	}
}

// factsMoved follows a fact the person corrected or forgot.
func (r *Runner) factsMoved(ctx context.Context, s *tenant.Store, adapter string, ch memory.Change, e memory.Edit) {
	if err := facts.Moved(context.WithoutCancel(ctx), s, adapter, ch.SourceID, ch.NewSourceID, e.Fact, e.Text); err != nil {
		r.logf("turns: tenant %s: the fact ledger could not follow a change: %v", s.TenantID(), err)
	}
}

// factsLabel follows a space the person marked sensitive or normal.
func (r *Runner) factsLabel(ctx context.Context, s *tenant.Store, space string, sensitive bool) {
	if err := facts.Label(context.WithoutCancel(ctx), s, r.setting(ctx, s, knowledge.SettingAdapter), space, sensitive); err != nil {
		r.logf("turns: tenant %s: the fact ledger could not follow a space's label: %v", s.TenantID(), err)
	}
}

// oldFacts are the replaced facts of a store's sources, by source.
func (r *Runner) oldFacts(ctx context.Context, s *tenant.Store, adapter string) map[string][]facts.Old {
	out := map[string][]facts.Old{}
	list, err := facts.Replaced(ctx, s, adapter)
	if err != nil {
		r.logf("turns: tenant %s: the Memory screen: reading the fact ledger: %v", s.TenantID(), err)
	}
	for _, o := range list {
		out[o.SourceID] = append(out[o.SourceID], o)
	}
	return out
}

// StillTrueBody names a replaced fact, by the id its row has on the Memory
// screen.
type StillTrueBody struct {
	ID int64 `json:"id"`
}

func (r *Runner) memoryStillTrue(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body StillTrueBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	err := facts.StillTrue(req.Context(), c.Store, body.ID)
	if errors.Is(err, facts.ErrNotFound) {
		api.Error(w, req, http.StatusNotFound, "not_found", strings.TrimSpace(facts.ErrNotFound.Error())+"; read the Memory screen again")
		return
	}
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
