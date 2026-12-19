package turn

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/budget"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/memory"
	"keystone/internal/models"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
)

// A page changed by saying what to change (P6-10): the person writes a
// sentence under a page of their own, a model is shown the page and the
// sentence and writes the page again, and that is saved as any change to
// the page is. docs/architecture/memory-pages.md describes it; decision
// 1034 says what was weighed.
//
// The call has no chat behind it, so nothing says what else it may have
// been shown. It is always taken as sensitive (fixed rule 3): its route
// holds only models that are local or trusted, whatever the page's space is
// labelled and whatever the settings say.

// MemoryPageAsk is what a person asks to have changed in a page.
type MemoryPageAsk struct {
	Ask string `json:"ask"`
}

// routedAside is the route for a model call with no chat behind it. The
// ask is sensitive, always: routing.Plan keeps only models that may read
// sensitive content, and the chain is built as a sensitive one, so no
// fallback can add another. The order is the kind's rule model, the
// person's default chat model, the fallback chain, and then, when none of
// those may take it, each model of the registry by name. The test tenant
// has no route and gets its recorded turns.
func (r *Runner) routedAside(ctx context.Context, s *tenant.Store, t row, kind routing.Kind) (models.Model, seam.Provider, []string, *TurnError) {
	none := func(failure *TurnError) (models.Model, seam.Provider, []string, *TurnError) {
		return models.Model{}, nil, nil, failure
	}
	test, err := testtenant.IsTest(s)
	if err != nil {
		return none(&TurnError{Code: CodeFailed, Message: "the test tenant's mark could not be read: " + err.Error()})
	}
	if test {
		tm := r.testModel()
		return tm, budget.Guard(tm, r.test, r.o.Config.Budget), nil, nil
	}
	usable, err := r.candidates(ctx, s)
	if err != nil {
		r.logf("turns: tenant %s: reading the registry: %v", s.TenantID(), err)
		return none(&TurnError{Code: CodeFailed, Message: "The registry of models could not be read. The reason is in the server's log."})
	}
	rules := r.rules(ctx, s)
	names := []string{r.setting(ctx, s, KeyDefaultModel)}
	byName := slices.Clone(usable)
	slices.SortFunc(byName, func(a, b models.Model) int { return strings.Compare(a.Name, b.Name) })
	for _, m := range byName {
		names = append(names, m.Name)
	}
	var route routing.Route
	sensitiveOnly := false
	for _, name := range names {
		route, err = routing.Plan(rules, routing.Ask{Kind: kind, Model: name, Sensitive: true}, usable)
		if err == nil {
			break
		}
		sensitiveOnly = sensitiveOnly || errors.Is(err, routing.ErrSensitive)
	}
	if err != nil {
		if sensitiveOnly {
			return none(&TurnError{Code: CodeSensitive, Message: "A call with no chat behind it goes only to a model that is local or trusted, and you have none. Add a local model, or mark one trusted, in Settings."})
		}
		return none(&TurnError{Code: CodeNoModel, Message: "No model in your registry can take this call."})
	}

	var links []routing.Link
	var secrets []string
	for _, m := range route.Models {
		if !m.MayReadSensitive() {
			continue // routing.Plan never gives one; this says so a second time
		}
		om, op, os, failure := r.openNamed(ctx, s, m.Name)
		if failure != nil {
			continue // openNamed wrote why to the log
		}
		links = append(links, routing.Link{Model: om, Provider: op})
		secrets = append(secrets, os...)
	}
	chain, err := routing.NewChain(true, links, routing.Hooks{
		Gate:  r.gate(s, kind),
		Moved: r.moved(s, t, kind, &secrets),
	})
	if err != nil {
		r.logf("turns: tenant %s: no model of the route for a %s call with no chat could be opened: %v", s.TenantID(), kind, err)
		return none(&TurnError{Code: CodeModelUnavailable, Message: "None of the models this call could be sent to can be used."})
	}
	return links[0].Model, chain, secrets, nil
}

// memoryPageRevise changes a page by what the person asked. Nothing is
// written unless the model's answer reads as a page.
func (r *Runner) memoryPageRevise(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body MemoryPageAsk
	if !api.ReadJSON(w, req, &body) {
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	caps := ks.Capabilities()
	if !caps.WritePage {
		r.pageFailed(w, req, c, knowledge.ErrNotSupported)
		return
	}
	s := c.Store
	o, problems := memory.ReadReviseOptions(func(key string) string { return r.setting(req.Context(), s, key) })
	for _, p := range problems {
		r.logf("turns: tenant %s: %s", s.TenantID(), p)
	}
	if o.Prompt == "" {
		api.Error(w, req, http.StatusConflict, "no_model", "changing a page by asking is switched off on this install: "+memory.SettingRevisePrompt+" is empty")
		return
	}
	ask, err := o.Ask(body.Ask)
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	id := req.PathValue("id")
	p, err := ks.ReadPage(req.Context(), id)
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	lead, rest := knowledge.SplitLead(p.Body)
	was := memory.Draft{Title: p.Title, Summary: lead, Body: rest}

	ctx, cancel := context.WithTimeout(audit.WithRequestID(req.Context(), c.RequestID), o.Timeout)
	defer cancel()
	t := row{requestID: c.RequestID, actor: api.ActorPerson}
	m, provider, secrets, failure := r.routedAside(ctx, s, t, routing.KindMemory)
	if failure != nil {
		api.Error(w, req, http.StatusConflict, "no_model", failure.Message)
		return
	}
	out := r.call(ctx, s, t, stepMemory, m, provider, secrets, memory.ReviseRequest(o, was, ask), func(string, any) {})
	switch {
	case out.closing:
		api.Error(w, req, http.StatusServiceUnavailable, "unavailable", "Keystone is stopping; ask again in a moment")
		return
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		api.Error(w, req, http.StatusGatewayTimeout, "revise_failed", "the model took longer than "+memory.SettingReviseTimeout+" allows; the page is as it was")
		return
	case out.stopped:
		return // the caller went away
	case out.err != nil:
		why := "the model call failed"
		if out.failure != nil {
			why += ": " + out.failure.Message
		}
		api.Error(w, req, http.StatusBadGateway, "revise_failed", why+"; the page is as it was")
		return
	}
	draft, err := memory.Revised(out.resp, was)
	if err != nil {
		r.logf("turns: %s: the answer to a page change did not read: %v", c.RequestID, err)
		api.Error(w, req, http.StatusBadGateway, "revise_failed", "the model's answer was not the page asked for; the page is as it was")
		return
	}
	// The page is written for the person even if they have gone: the call
	// was made and is in the audit log.
	changed, err := memory.ChangePage(context.Background(), ks, id, draft, r.pageLimits(req.Context(), s))
	if err != nil {
		if errors.Is(err, knowledge.ErrInvalid) || errors.Is(err, memory.ErrTooLarge) {
			r.logf("turns: %s: the page a model wrote was not kept: %v", c.RequestID, err)
			api.Error(w, req, http.StatusBadGateway, "revise_failed", "the page the model wrote could not be kept; the page is as it was")
			return
		}
		r.pageFailed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, pageView(changed, caps))
}
