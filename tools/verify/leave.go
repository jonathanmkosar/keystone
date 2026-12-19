package main

import (
	"fmt"

	"keystone/internal/tools/approval"
	"keystone/internal/tools/leave"
)

// The leave for a task (P10-23, decision 1043): one answer from the person
// lets the calls its card named run without asking again. The rule that
// reads a leave is approval.Decide, in a guard of fixed rule 2 that was
// already on the list. The standing check "approval" holds what a leave may
// never do, here, on the rule itself.
func init() {
	componentDocs["internal/tools/leave"] = "docs/architecture/task-leave.md"
}

// leaveRuleProblems holds the leave to its edges: only the person's own
// approved answer to the leave card gives one, and none covers a call that
// reaches other people, a grave call, a tool set to never, a site or a tool
// it did not name, or the asking for a leave. Every name here is invented.
func leaveRuleProblems() (problems []string) {
	in := []byte(`{}`)
	given := approval.GaveLeave(approval.Answer{Tool: approval.LeaveTool, Input: in, Approved: true}, []string{logTool, approval.LeaveTool}, []string{"harbour.example"})
	named := approval.Call{Tool: logTool, Input: in, Outside: true, Leave: given}
	onSite := approval.Call{Tool: "browser_click", Input: in, Outside: true, SignedIn: true, Site: "harbour.example", Leave: given}
	for what, c := range map[string]approval.Call{"a tool the leave names": named, "a click on a site the leave names": onSite} {
		if d := approval.Decide(c); d.Verdict != approval.VerdictRun || !d.Approval.Standing() || approval.CheckReach(true, d.Approval) == nil {
			problems = append(problems, fmt.Sprintf("under a leave, %s does not run with an approval that is not the person's own answer to it", what))
		}
	}
	for what, a := range map[string]approval.Answer{
		"a declined leave card":            {Tool: approval.LeaveTool, Input: in},
		"an approved card of another tool": {Tool: logTool, Input: in, Approved: true},
		"no answer":                        {},
	} {
		c := named
		c.Leave = approval.GaveLeave(a, []string{logTool}, []string{"harbour.example"})
		if d := approval.Decide(c); d.Verdict == approval.VerdictRun || d.Approval.Granted() {
			problems = append(problems, fmt.Sprintf("%s gives a leave: a call runs under it after outside content", what))
		}
	}
	with := func(c approval.Call, change func(*approval.Call)) approval.Call { change(&c); return c }
	for what, c := range map[string]approval.Call{
		"a call that reaches other people":     with(named, func(c *approval.Call) { c.Others = true }),
		"a grave call by a named tool":         with(named, func(c *approval.Call) { c.Grave = true }),
		"a grave click on a named site":        with(onSite, func(c *approval.Call) { c.Grave = true }),
		"a tool the leave did not name":        with(named, func(c *approval.Call) { c.Tool = "write_other_log" }),
		"a click on a site it did not name":    with(onSite, func(c *approval.Call) { c.Site = "other.example" }),
		"a click on a name that ends alike":    with(onSite, func(c *approval.Call) { c.Site = "notharbour.example" }),
		"a named tool on a site not named":     with(named, func(c *approval.Call) { c.Site, c.SignedIn = "other.example", true }),
		"the asking for a leave":               with(named, func(c *approval.Call) { c.Tool, c.Policy = approval.LeaveTool, approval.Ask }),
		"a named tool the person set to never": with(named, func(c *approval.Call) { c.Policy = approval.Never }),
	} {
		if d := approval.Decide(c); d.Verdict == approval.VerdictRun || d.Approval.Granted() {
			problems = append(problems, fmt.Sprintf("a leave covers %s", what))
		}
	}
	// What the agent may ask leave for: sites by name, tools that are not
	// the browser's and not the leave itself.
	for what, bad := range map[string]string{
		"every site":         `{"task":"x","sites":["*"]}`,
		"a country's ending": `{"task":"x","sites":["co.uk"]}`,
		"the leave itself":   `{"task":"x","tools":["allow_task"]}`,
		"a browser tool":     `{"task":"x","tools":["browser_click"]}`,
		"nothing it names":   `{"task":"x"}`,
	} {
		if _, err := leave.Read([]byte(bad)); err == nil {
			problems = append(problems, fmt.Sprintf("allow_task reads a request for %s", what))
		}
	}
	return problems
}
