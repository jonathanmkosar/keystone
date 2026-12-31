package tools

import (
	"context"
	"encoding/json"
)

// Caller runs one call that a running tool makes itself, for a tool whose own
// input names other tools (run_code, P25-01). Whoever runs the tool gives it,
// and puts each call through the rule every other call goes through. An error
// is written for whoever wrote the call.
type Caller func(ctx context.Context, name string, input json.RawMessage) (string, error)

type callerKey struct{}

// WithCaller returns a context a tool may make calls through.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerOf is the context's Caller, or nil where a tool may make no calls.
func CallerOf(ctx context.Context) Caller {
	c, _ := ctx.Value(callerKey{}).(Caller)
	return c
}
