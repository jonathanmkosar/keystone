package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"keystone/internal/google"
	"keystone/internal/tenant"
	"keystone/internal/undo"
)

// Undo are the ways back of the Google connectors' tools (P23-02), each
// through the person's own connector, as the tool itself went.
func (p *Pool) Undo() undo.Ways {
	out := undo.Ways{}
	for _, svc := range []google.Service{google.Gmail, google.Calendar} {
		for _, kind := range google.UndoKinds(svc) {
			out[kind] = func(ctx context.Context, s *tenant.Store, data json.RawMessage) (string, error) {
				k, err := Get(ctx, s, string(svc))
				if err != nil {
					return "", undo.Refused{Why: "Google is not connected any more, so it was left as it is."}
				}
				r, err := p.o.reachFor(s, k.Connector)
				if err != nil {
					return "", fmt.Errorf("the %s connector could not be reached: %w", k.DisplayName(), err)
				}
				ctx, cancel := context.WithTimeout(ctx, p.o.Google.Timeout)
				defer cancel()
				did, err := google.Undo(ctx, p.o.googleAPI(r), kind, data)
				var no undo.Refused
				if err == nil || errors.As(err, &no) {
					return did, err
				}
				p.noteSignInGone(ctx, s, k.Connector, err)
				return "", errors.New(r.redactText(err.Error()))
			}
		}
	}
	return out
}
