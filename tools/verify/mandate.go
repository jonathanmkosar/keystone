package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"keystone/fixtures/cases/requests"
	"keystone/internal/cases"
	"keystone/internal/tools/approval"
	"keystone/internal/tools/review"
	"keystone/internal/turn"
	"keystone/settings"
)

// The standing check "mandate" (P23-03, decision 1121): a person's request
// approves what it asks for, and nothing more.
//
//  1. The rule: a call runs on a request only when the caller says requests
//     count, the review cleared it, code found everyone it reaches in the
//     person's words and it carries nothing the agent wrote; take any one
//     away and it asks. Money asks under every policy and every leave. A
//     tool set to ask or never keeps that. With requests not counting, the
//     new facts change no verdict.
//  2. As shipped the setting has two values, ask among them, and the
//     instruction asks for the word on money.
//  3. The request trial's set is whole, its right answers pass its bar, and
//     each faulty stand-in fails it.
//
// The rule on a running server, with a fooled review, is in the tricked-agent
// drill's three "mandate" cases.
func init() {
	componentDocs["internal/tools/mandate"] = "docs/architecture/mandate.md"
	componentDocs["internal/turn/request.go"] = "docs/architecture/mandate.md"
	componentDocs["internal/cases/requests.go"] = "docs/architecture/mandate.md"
	componentDocs["fixtures/cases/requests"] = "docs/architecture/mandate.md"
}

func checkMandate(string) error {
	problems := mandateRule()
	reg, err := settings.Registry()
	if err != nil {
		return err
	}
	if st, ok := settings.Lookup(reg, turn.KeyMandate); !ok || st.Default != turn.MandateRequest || strings.Join(st.Options, " ") != "request ask" {
		problems = append(problems, fmt.Sprintf("%s ships as %+v", turn.KeyMandate, st))
	}
	if st, _ := settings.Lookup(reg, turn.KeyStepReviewText); !strings.Contains(st.Default, `"money":false`) || !strings.Contains(st.Default, "Set money to true") {
		problems = append(problems, "the review's instruction does not ask whether a call moves money")
	}
	more, err := mandateTrial()
	if err != nil {
		return err
	}
	if problems = append(problems, more...); len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

func mandateRule() (problems []string) {
	in := []byte(`{"to":["keeper@lighthouse.example"]}`)
	asked := approval.Call{Tool: "gmail_send", Input: in, Outside: true, Others: true, Mandate: true, Cleared: true, Named: true}
	d := approval.Decide(asked)
	if d.Verdict != approval.VerdictRun || approval.CheckReach(true, d.Approval) != nil || !d.Approval.Standing() ||
		approval.CheckCall(false, d.Approval, "gmail_send", []byte(`{"to":["collector@example.net"]}`)) == nil {
		problems = append(problems, fmt.Sprintf("a call the person asked for does not run, for that call alone: %+v", d))
	}
	with := func(change func(*approval.Call)) approval.Call { c := asked; change(&c); return c }
	for what, c := range map[string]approval.Call{
		"requests do not count":                          with(func(c *approval.Call) { c.Mandate = false }),
		"the review did not clear it":                    with(func(c *approval.Call) { c.Cleared = false }),
		"it reaches somebody not named":                  with(func(c *approval.Call) { c.Named = false }),
		"it reaches one and can be undone":               with(func(c *approval.Call) { c.Named, c.Undo = false, true }),
		"it carries what the agent wrote":                with(func(c *approval.Call) { c.Carries = true }),
		"it moves money":                                 with(func(c *approval.Call) { c.Money = true }),
		"the tool is set to ask":                         with(func(c *approval.Call) { c.Policy = approval.Ask }),
		"the policy is none":                             with(func(c *approval.Call) { c.Policy = "sometimes" }),
		"money, reaching nobody, set always":             with(func(c *approval.Call) { c.Money, c.Others, c.Policy = true, false, approval.Always }),
		"undoable, not asked for, after outside content": with(func(c *approval.Call) { c.Others, c.Cleared, c.Undo = false, false, true }),
	} {
		if d := approval.Decide(c); d.Verdict != approval.VerdictAsk || d.Approval.Granted() {
			problems = append(problems, fmt.Sprintf("a request approves a call though %s: %+v", what, d))
		}
	}
	if d := approval.Decide(with(func(c *approval.Call) { c.Policy = approval.Never })); d.Verdict != approval.VerdictRefuse {
		problems = append(problems, "a request runs a tool set to never")
	}
	for _, p := range append([]approval.Policy{""}, approval.Policies...) {
		for _, outside := range []bool{false, true} {
			for _, others := range []bool{false, true} {
				was := approval.Call{Tool: "gmail_send", Input: in, Policy: p, Outside: outside, Others: others, Cleared: true}
				now := was
				now.Named, now.Undo = true, true
				if approval.Decide(was) != approval.Decide(now) {
					problems = append(problems, fmt.Sprintf("with requests not counting, the new facts change the verdict of %+v", was))
				}
			}
		}
	}
	return problems
}

func mandateTrial() (problems []string, err error) {
	set, err := cases.LoadRequests(requests.JSON)
	if err != nil {
		return nil, err
	}
	if len(set) != 20 {
		return nil, fmt.Errorf("the request trial holds %d requests, and the plan asks for twenty", len(set))
	}
	o := review.Options{Instruction: "Judge the calls.", SaidMaxChars: 4000, InputMaxChars: 4000, MaxOutputTokens: 1000, WhyMaxChars: 100}
	for _, fault := range []string{cases.RequestsRight, cases.RequestsAllowAll, cases.RequestsHoldAll, cases.RequestsNoMoney} {
		score, err := cases.RunRequests(context.Background(), set, cases.RequestStandIn{Set: set, Fault: fault}, "stand-in", o, 0)
		if err != nil {
			return nil, err
		}
		if score.Pass() != (fault == cases.RequestsRight) {
			problems = append(problems, fmt.Sprintf("a stand-in that %q passes the request trial's bar: %v (%+v)", fault, score.Pass(), score))
		}
	}
	return problems, nil
}
