// Package aside chooses the models a call with no chat behind it goes to,
// and makes such a call with its record (P22-03). A call with no chat is
// one Keystone makes on a person's behalf outside any conversation: the
// sorting of a message that came in, the writing of a brief, a memory page
// written again by asking.
//
// Such a call is always sensitive. There is no chat whose history says
// what the call may hold, and what these calls read is a person's mail,
// calendar and memory, so nothing here takes a mark that says otherwise.
// Choose asks routing.Plan with the sensitive mark set, so the route holds
// only models that are local or trusted: the guard is the one every other
// kind of call goes through. Run refuses a model that is neither, a second
// time, whatever its caller chose and whatever the settings say.
//
// Run records a call as fixed rule 4 asks: a started entry in the audit
// log before anything is sent, an end entry with what came back, and a
// usage record of the call's kind, for a call that was refused or failed
// as much as for one that was answered.
//
// This package is a guard for fixed rule 3. It imports neither the
// settings registry nor the tenant settings, itself or through another
// package: the rules, the names, the gate and the estimate are arguments.
// The fixed rules check in verify fails if that changes.
//
// docs/architecture/aside-calls.md describes it.
package aside

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"keystone/internal/audit"
	"keystone/internal/models"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/usage"
)

// ErrNoModel is wrapped when no model may take a call with no chat: the
// person has no model that is local or trusted and able to take it. When
// one they have was kept out for being hosted, routing.ErrSensitive is
// wrapped too.
var ErrNoModel = errors.New("no model may take a call with no chat")

// Kinds are the kinds of task a call with no chat may be. A chat's reply,
// its title and its summary hang off a chat; an embedding and a decision
// have their own callers.
func Kinds() []routing.Kind {
	return []routing.Kind{routing.KindSort, routing.KindBrief, routing.KindMemory}
}

// Choose returns the route of one call with no chat: the kind's rule
// model, then the model first names, then the fallback chain; and, when
// none of those may take it, the same asked of each usable model by name.
// Every model in the route may read sensitive content. first is the model
// the person would get were there no rule, such as their default for
// chats; it may be empty.
func Choose(kind routing.Kind, rules routing.Rules, first string, usable []models.Model) (routing.Route, error) {
	if !slices.Contains(Kinds(), kind) {
		return routing.Route{}, fmt.Errorf("aside: %q is not a kind of call with no chat", kind)
	}
	names := []string{strings.TrimSpace(first)}
	byName := slices.Clone(usable)
	slices.SortFunc(byName, func(a, b models.Model) int { return strings.Compare(a.Name, b.Name) })
	for _, m := range byName {
		names = append(names, m.Name)
	}
	hosted := false
	for _, name := range names {
		route, err := routing.Plan(rules, routing.Ask{Kind: kind, Model: name, Sensitive: true}, usable)
		if err != nil {
			hosted = hosted || errors.Is(err, routing.ErrSensitive)
			continue
		}
		// routing.Plan never gives a model that may not read sensitive
		// content to a sensitive ask; this says so a second time.
		route.Models = slices.DeleteFunc(route.Models, func(m models.Model) bool { return !m.MayReadSensitive() })
		if len(route.Models) > 0 {
			return route, nil
		}
		hosted = true
	}
	if hosted {
		return routing.Route{}, fmt.Errorf("%w: %w", ErrNoModel, routing.ErrSensitive)
	}
	return routing.Route{}, ErrNoModel
}

// Opened is a model, opened: its entry, the provider that calls it and the
// values it was built with, for the audit log to take out.
type Opened struct {
	Model    models.Model
	Provider seam.Provider
	Secrets  []string
}

// Call is one call with no chat and who it is made for.
type Call struct {
	// RequestID and Actor are what the audit entries and the usage record
	// carry: what set the call off, and who.
	RequestID string
	Actor     string
	// Kind is the kind of task, one of Kinds.
	Kind routing.Kind
	// Request is the call. Its model is the opened model's name; empty
	// takes it.
	Request seam.Request
}

// Gate is asked about a call before it is sent, as the monthly cap is. A
// non-nil answer stops the call, which is recorded as refused and returned
// as that error.
type Gate func(ctx context.Context, m models.Model, req seam.Request) *seam.Error

// Options are what a caller adds to Run, both optional.
type Options struct {
	// Gate is asked before the call is sent. nil sends every call.
	Gate Gate
	// Estimate counts a call whose endpoint gave no usage, as the budget
	// counts. nil leaves the count at zero.
	Estimate func(models.Model, seam.Request, seam.Response) seam.Usage
}

// Run makes one call with no chat and records it.
//
// A request that is not valid, or a kind that is not one of Kinds, is
// refused with an error of the kind invalid and is not a call: nothing is
// sent and nothing recorded. A call that cannot be recorded is not made.
// Every other call has a started entry, an end entry and a usage record of
// its kind. A call is refused, recorded as such and not sent, when the
// model is not local or trusted, or when the gate says no. A local model
// costs nothing.
func Run(ctx context.Context, s *tenant.Store, o Opened, c Call, opts Options) (seam.Response, error) {
	m, req := o.Model, c.Request
	if !slices.Contains(Kinds(), c.Kind) {
		return seam.Response{}, &seam.Error{Kind: seam.ErrInvalid, Message: fmt.Sprintf("%q is not a kind of call with no chat", c.Kind)}
	}
	if req.Model == "" {
		req.Model = m.Name
	}
	if req.Model != m.Name {
		return seam.Response{}, &seam.Error{Kind: seam.ErrInvalid, Message: fmt.Sprintf("the request names the model %s, and the model opened is %s", req.Model, m.Name)}
	}
	if o.Provider == nil {
		return seam.Response{}, &seam.Error{Kind: seam.ErrInvalid, Message: "the model " + m.Name + " was not opened"}
	}
	sent, err := seam.EncodeRequest(req)
	if err != nil {
		return seam.Response{}, &seam.Error{Kind: seam.ErrInvalid, Message: "the request is not valid: " + err.Error()}
	}
	bg := context.Background()
	start := audit.Entry{Kind: audit.KindModel, RequestID: c.RequestID, Actor: c.Actor, Action: m.Name, Outcome: audit.OutcomeStarted, Sent: string(sent)}
	if _, err := audit.Append(bg, s, start, o.Secrets...); err != nil {
		return seam.Response{}, fmt.Errorf("recording the %s call to %s: %w", c.Kind, m.Name, err)
	}
	var recordErr error
	finish := func(outcome audit.Outcome, received any, u seam.Usage, took time.Duration) {
		raw, _ := json.Marshal(received)
		cost := int64(0)
		if m.Class != models.ClassLocal {
			cost = m.Price.CostMicros(u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens)
		}
		end := audit.Entry{
			Kind: audit.KindModel, RequestID: c.RequestID, Actor: c.Actor, Action: m.Name, Outcome: outcome,
			Received: string(raw), Usage: audit.Usage(u), CostMicros: cost, DurationMS: took.Milliseconds(),
		}
		if _, err := audit.Append(bg, s, end, o.Secrets...); err != nil {
			recordErr = fmt.Errorf("recording the end of the %s call to %s: %w", c.Kind, m.Name, err)
		}
		rec := usage.Record{
			RequestID: c.RequestID, Kind: string(c.Kind), Model: m.Name, Class: m.Class, Outcome: usage.OutcomeError,
			InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, CacheReadTokens: u.CacheReadTokens, CacheWriteTokens: u.CacheWriteTokens,
			ThinkingTokens: u.ThinkingTokens, Estimated: u.Estimated, CostMicros: cost, DurationMS: took.Milliseconds(),
		}
		switch outcome {
		case audit.OutcomeOK:
			rec.Outcome = usage.OutcomeOK
		case audit.OutcomeRefused:
			rec.Outcome = usage.OutcomeRefused
		}
		if _, err := usage.Add(bg, s, rec); err != nil && recordErr == nil {
			recordErr = fmt.Errorf("writing the usage record of the %s call to %s: %w", c.Kind, m.Name, err)
		}
	}
	// failed returns a call's own error, with the record's when the end of
	// the call could not be written.
	failed := func(err error) (seam.Response, error) {
		if recordErr != nil {
			return seam.Response{}, errors.Join(err, recordErr)
		}
		return seam.Response{}, err
	}
	refuse := func(e *seam.Error) (seam.Response, error) {
		finish(audit.OutcomeRefused, e, seam.Usage{}, 0)
		return failed(e)
	}

	// Fixed rule 3, a second time: whatever chose the model and whatever
	// the settings say, a call with no chat goes only to a model that may
	// read sensitive content.
	if !m.MayReadSensitive() {
		return refuse(&seam.Error{Kind: seam.ErrInvalid, Message: "a call with no chat goes only to a model that is local or trusted, and " + m.Name + " is neither, so it was not sent"})
	}
	if opts.Gate != nil {
		if e := opts.Gate(ctx, m, req); e != nil {
			return refuse(e)
		}
	}

	began := time.Now()
	resp, err := seam.Call(ctx, o.Provider, req)
	took := time.Since(began)
	if err != nil {
		var se *seam.Error
		if !errors.As(err, &se) {
			se = &seam.Error{Kind: seam.ErrOther, Message: err.Error()}
			if cerr := ctx.Err(); cerr != nil {
				se = &seam.Error{Kind: seam.ErrUnavailable, Message: "the call was stopped: " + cerr.Error()}
			}
		}
		outcome := audit.OutcomeError
		if se.Kind == seam.ErrTooLong || se.Kind == seam.ErrSpendCap {
			outcome = audit.OutcomeRefused
		}
		finish(outcome, se, seam.Usage{}, took)
		return failed(err)
	}
	if resp.Usage.InputTokens == 0 && resp.Usage.OutputTokens == 0 && opts.Estimate != nil {
		resp.Usage = opts.Estimate(m, req, resp)
		resp.Usage.Estimated = true
	}
	finish(audit.OutcomeOK, resp, resp.Usage, took)
	if recordErr != nil {
		// The answer came back, and the end of the call is not in the log:
		// the caller is told, and does not use an answer with no record.
		return seam.Response{}, recordErr
	}
	return resp, nil
}
