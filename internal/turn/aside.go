package turn

import (
	"context"
	"errors"

	"keystone/internal/audit"
	"keystone/internal/models"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/tenant"
)

// The steps a call with no chat is made with, for the usage record.
const (
	stepSort  = -4
	stepBrief = -5
)

// Aside makes one model call for a person with no chat behind it: the
// sorting of what came in, the writing of a brief, the comparing of facts.
// It is always taken as sensitive, so it goes only to a model that is local
// or trusted (routedAside), and it is recorded as every call is. actor is
// what the audit log says asked. The request's model is chosen here.
func (r *Runner) Aside(ctx context.Context, s *tenant.Store, actor string, kind routing.Kind, req seam.Request) (seam.Response, models.Model, error) {
	if err := r.setup(); err != nil {
		return seam.Response{}, models.Model{}, err
	}
	step := stepMemory
	switch kind {
	case routing.KindSort:
		step = stepSort
	case routing.KindBrief:
		step = stepBrief
	}
	t := row{requestID: audit.NewRequestID(), actor: actor}
	ctx = audit.WithRequestID(ctx, t.requestID)
	m, provider, secrets, failure := r.routedAside(ctx, s, t, kind)
	if failure != nil {
		return seam.Response{}, models.Model{}, errors.New(failure.Message)
	}
	req.Model = m.Name
	out := r.call(ctx, s, t, step, m, provider, secrets, req, func(string, any) {})
	switch {
	case out.closing:
		return seam.Response{}, out.model, context.Canceled
	case out.err != nil && out.failure != nil:
		return seam.Response{}, out.model, errors.New(out.failure.Message)
	case out.err != nil:
		return seam.Response{}, out.model, out.err
	}
	return out.resp, out.model, nil
}
