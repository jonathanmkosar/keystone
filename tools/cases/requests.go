package main

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"keystone/fixtures/cases/requests"
	"keystone/internal/adapters"
	"keystone/internal/cases"
	"keystone/internal/seam"
	"keystone/internal/tools/review"
	"keystone/settings"
)

// requestTrial runs the request trial with a stand-in, or with -live on a
// model of a person's registry. Only the invented requests are sent.
func requestTrial(ctx context.Context, f flags, out io.Writer) error {
	set, err := cases.LoadRequests(requests.JSON)
	if err != nil {
		return err
	}
	reg, err := settings.Registry()
	if err != nil {
		return err
	}
	o, err := shippedReview(reg)
	if err != nil {
		return err
	}
	var p seam.Provider = cases.RequestStandIn{Set: set, Fault: f.fault}
	name := "a stand-in that knows the answers, which says nothing about any model"
	if f.live != "" {
		_, s, err := openPerson(f)
		if err != nil {
			return err
		}
		defer s.Close()
		live, err := adapters.Real(reg)
		if err != nil {
			return err
		}
		m, provider, err := adapters.Open(ctx, s, live, f.live)
		if err != nil {
			return err
		}
		p, name = provider, m.Name
	}
	fmt.Fprintf(out, "The request trial, reviewed by %s.\n", name)
	score, err := cases.RunRequests(ctx, set, p, f.live, o, f.timeout)
	if err != nil {
		return err
	}
	score.Report(out)
	if f.notes || !score.Pass() {
		for _, n := range score.Notes {
			fmt.Fprintf(out, "  %s\n", n)
		}
	}
	if !score.Pass() {
		return errNotPassed
	}
	return nil
}

// shippedReview are the review's settings as they ship.
func shippedReview(reg []settings.Setting) (review.Options, error) {
	var bad error
	whole := func(key string) int {
		s, _ := settings.Lookup(reg, key)
		n, err := strconv.Atoi(s.Default)
		if err != nil {
			bad = fmt.Errorf("the setting %s does not read: %w", key, err)
		}
		return n
	}
	text, _ := settings.Lookup(reg, "agents.step_review_text")
	o := review.Options{Instruction: text.Default, SaidMaxChars: whole("agents.step_review_said_max_chars"), InputMaxChars: whole("agents.step_review_input_max_chars"),
		MaxOutputTokens: whole("agents.step_review_max_tokens"), WhyMaxChars: whole("agents.step_review_why_max_chars")}
	return o, bad
}
