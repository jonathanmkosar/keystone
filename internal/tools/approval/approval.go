// Package approval is the test for the second fixed rule: a side effect
// outside Keystone happens only under the approval policy, and content the
// agent read never grants approval.
//
// It holds the rule and nothing else: the policy a person sets for a tool
// (always, ask or never), Decide, which says what one call may do, and the
// Approval a tool that changes something needs before it runs. An Approval
// can be made only here, and only two ways: by Decide, for a call the
// person's standing word covers, and by Answered, from a person's answer
// to one call. Whatever a model wrote or a tool returned is data, and no
// function here turns data into an Approval.
//
// Decide makes one for a tool the person has set to always run, in a turn
// that has read nothing from outside Keystone; for a tool their leave for
// a task names (leave.go); and, since decision 1051, for a tool they have
// set to always run in a turn that has read outside content, when the
// caller says the call is cleared: its own review of the call, made from
// the person's own words and the call alone and never from what the chat
// read, found that the call follows from what the person asked.
//
// Once the turn has read outside content, a tool that changes something
// asks unless one of those two covers the call: under the default, under
// ask, and under always when the call is not cleared. A cleared call under
// any policy but the person's own always still asks. A call that reaches
// other people (an email sent, an invitation or an update to an event's
// guests) asks and runs only on a person's own answer (P12-02).
//
// Since P23-03 (decision 1121) the caller may also say that a request counts
// as its own approval (Call.Mandate). A call the person asked for then runs
// with no card: one the review cleared from their words, whose every person
// code found in those words. It is the person's own request that approves
// it, and never what the chat read. Money asks every time, asked for or not.
// Without Mandate the rule is as it was before.
//
// The package imports nothing of Keystone's, so it can read no setting, and
// the fixed rules check in verify fails if that ever changes. What a caller
// stores or reads (the person's policies, whether the turn read outside
// content, what its review found) comes in as arguments.
package approval

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
)

// ErrNoApproval refuses a tool that changes something when the call has no
// approval that covers it. Its text is what the model reads as the tool's
// result.
var ErrNoApproval = errors.New("this tool changes something, and it was not run: a tool that changes something runs only with a person's approval")

// ErrNotBuilt is the name P7-01 gave ErrNoApproval, kept so its callers
// still read.
var ErrNotBuilt = ErrNoApproval

// ErrNotThisCall refuses a call whose approval was given for another call:
// another tool, or the same tool with other input.
var ErrNotThisCall = errors.New("this tool changes something, and it was not run: the approval it came with was given for another call")

// ErrNotAnswered refuses a call that reaches other people when its approval
// is neither a person's own answer to it nor their own request for it: a
// standing policy never covers one.
var ErrNotAnswered = errors.New("this call reaches other people, and it was not run: such a call runs only when the person approves it themselves")

// Approval says a person agreed to one tool call. The zero value says
// nobody did. Its fields are not exported and only this package sets them,
// so code outside it can hold only the zero value or one this package made.
// In particular nothing a tool returned, and nothing a model wrote, can
// become one.
type Approval struct {
	granted bool
	// tool and digest name the one call the approval covers.
	tool   string
	digest [32]byte
	// standing says it came from the person's policy, not from an answer.
	standing bool
	// asked says it came from the person's own request (Call.Mandate): the
	// review cleared the call from their words, and everyone it reaches
	// stands in them. Only Decide sets it.
	asked bool
}

// Granted reports whether a person agreed.
func (a Approval) Granted() bool { return a.granted }

// Standing reports whether the approval came from the person's policy for
// the tool (always), rather than from their answer to this call.
func (a Approval) Standing() bool { return a.granted && a.standing }

// Covers reports whether the approval was given for this call: this tool,
// with this input. Input is compared as JSON, so spacing does not matter.
func (a Approval) Covers(tool string, input []byte) bool {
	return a.granted && a.tool == tool && a.digest == digest(input)
}

// Check says whether a tool may run. readOnly is the tool's own flag: true
// means it only reads. A nil answer lets the tool run. Any other answer
// refuses it, and says why in words the model can be given.
func Check(readOnly bool, a Approval) error {
	if readOnly || a.granted {
		return nil
	}
	return ErrNoApproval
}

// CheckCall is Check for one call: a tool that changes something runs only
// with an approval that covers this tool and this input.
func CheckCall(readOnly bool, a Approval, tool string, input []byte) error {
	if readOnly {
		return nil
	}
	if !a.granted {
		return ErrNoApproval
	}
	if !a.Covers(tool, input) {
		return ErrNotThisCall
	}
	return nil
}

// CheckReach is the second guard of a call that reaches other people: it
// runs only with an approval a person gave by answering that call, or by
// asking for it (Call.Mandate). Decide never makes any other standing
// approval for one; this refuses one if it ever came.
// A call that reaches nobody is not refused here.
func CheckReach(others bool, a Approval) error {
	if !others {
		return nil
	}
	if !a.granted || (a.standing && !a.asked) {
		return ErrNotAnswered
	}
	return nil
}

// Policy is a person's standing answer for one tool.
type Policy string

const (
	// Always runs the tool without asking. Once the turn has read outside
	// content, a tool that changes something runs under it only when the
	// call is cleared (Call.Cleared), and asks otherwise.
	Always Policy = "always"
	// Ask asks the person before each call.
	Ask Policy = "ask"
	// Never refuses every call. A tool set to never is not offered.
	Never Policy = "never"
)

// Policies are the three, in the order a screen offers them.
var Policies = []Policy{Always, Ask, Never}

// Default is a tool's policy until the person sets one: always for a tool
// that only reads, and ask for one that changes something.
func Default(readOnly bool) Policy {
	if readOnly {
		return Always
	}
	return Ask
}

// askFirst names the tools that ask until the person sets a policy,
// although they only read: what they read is the person's own and private,
// so a person is asked once before an agent first reads it (P10-08). It is
// stricter than Default and never weaker: a person who wants such a tool to
// run without asking sets it to always.
var askFirst = map[string]bool{
	"get_location": true, // the person's position, from their open page
}

// DefaultFor is a tool's policy until the person sets one: Default, except
// for a tool that asks first, which asks whatever it does.
func DefaultFor(tool string, readOnly bool) Policy {
	if askFirst[tool] {
		return Ask
	}
	return Default(readOnly)
}

// ParsePolicy reads a policy from text.
func ParsePolicy(s string) (Policy, error) {
	switch p := Policy(strings.TrimSpace(s)); p {
	case Always, Ask, Never:
		return p, nil
	}
	return "", errors.New("a policy is always, ask or never")
}

// Verdict is what happens to one call.
type Verdict string

const (
	// VerdictRun runs the call now.
	VerdictRun Verdict = "run"
	// VerdictAsk runs the call only once a person approves it.
	VerdictAsk Verdict = "ask"
	// VerdictRefuse answers the call with a refusal and never runs it.
	VerdictRefuse Verdict = "refuse"
)

// Reason says why a call asks or is refused.
type Reason string

const (
	// ReasonPolicy: the person's policy for the tool says so.
	ReasonPolicy Reason = "policy"
	// ReasonOutside: the tool changes something and the turn has read
	// outside content, so it asks, unless the person set it to always and
	// the call is cleared.
	ReasonOutside Reason = "outside"
	// ReasonOthers: the call reaches other people, so it asks whatever its
	// policy (P12-02), unless the person asked for it (P23-03).
	ReasonOthers Reason = "others"
	// ReasonMoney: the call moves money, so it asks every time (P23-03).
	ReasonMoney Reason = "money"
)

// Call is what Decide is told about one call.
type Call struct {
	// Tool is the tool's name, and Input the call's arguments as JSON.
	Tool  string
	Input []byte
	// ReadOnly is the tool's own flag: true means it only reads.
	ReadOnly bool
	// Policy is the person's policy for the tool. Empty means the default.
	// A value that is not a policy asks.
	Policy Policy
	// Outside says the turn has read content from outside Keystone: a web
	// page, a fetched file, an email, a connector's answer, a source from
	// the knowledge store.
	Outside bool
	// Others says the call reaches other people: it sends them a message,
	// or invites, updates or tells the guests of an event. Such a call asks
	// whatever its policy, since what it does cannot be taken back from
	// them (P12-02), unless the person asked for it (Mandate).
	Others bool
	// Mandate says that in this turn a person's request counts as their
	// approval of what it asks for (P23-03, decision 1121): the person has
	// left it so, and the turn works on a request of theirs. It approves
	// nothing alone. False leaves every call as it was before.
	Mandate bool
	// Named says code found everyone the call reaches in the person's own
	// words, or among the people they already write to and named there. It
	// counts only with Mandate.
	Named bool
	// Undo says that what the call does can be taken back, by the tool's own
	// kept way back (P23-02). It counts only with Mandate.
	Undo bool
	// Money says the call pays, buys, trades or moves money. A call that
	// changes something then asks, whatever else is true.
	Money bool
	// Carries says the call, though it only reads, sends out something the
	// agent wrote itself: an address to open that neither the person nor
	// anything the chat read gave it. Once the turn has read outside
	// content such a call asks whatever its policy, since what was read may
	// have told the agent to put the chat's content into it.
	Carries bool
	// Leave is the person's leave for a task, if they gave one: their own
	// answer to the leave card, read by the caller from its record
	// (leave.go). A call it covers runs without asking again.
	Leave Leave
	// Cleared says the caller's review of this call, made from the person's
	// own words and the call alone and never from what the chat read, found
	// that the call follows from what the person asked (decision 1051). It
	// counts in two places: a tool that changes something, which the person
	// has set to always, runs after outside content when it is set; and with
	// Mandate it says the call is one the person asked for. It is never an
	// approval and never the person's answer.
	Cleared bool
}

// Decision is what Decide says of one call.
type Decision struct {
	Verdict Verdict
	// Reason is why it asks or is refused. Empty when it runs.
	Reason Reason
	// Approval is set when a tool that changes something runs under the
	// person's standing policy. It covers this call only.
	Approval Approval
}

// Decide is the rule for one call.
//
//   - never refuses, whatever else is true;
//   - a call that changes something and moves money asks, whatever else is
//     true: no policy, no leave and no request covers it;
//   - a call that reaches other people asks, whatever its policy. One is let
//     through: a call the person asked for (asked below), of a tool they
//     have not set to ask;
//   - a call the person's leave for a task covers runs: a tool that changes
//     something gets an approval for this call alone, which never passes as
//     their own answer to it;
//   - a tool that changes something asks once the turn has read outside
//     content: content the agent read never grants approval. One call is
//     let through: a tool the person has set to always, whose call is
//     cleared and carries nothing the agent wrote itself, runs with an
//     approval for this call alone, which never passes as their own
//     answer to it. Under ask, under the default and under anything that
//     is not a policy it asks, cleared or not. A call the person asked for,
//     of a tool they have set nothing for, runs too;
//   - a tool that only reads, but sends out something the agent wrote
//     itself, asks once the turn has read outside content, whatever its
//     policy and whether or not it is cleared;
//   - ask asks, and a policy that is not one of the three asks;
//   - with Mandate, and nothing read from outside, a tool that changes
//     something and that the person has set nothing for runs when they asked
//     for the call or when what it does can be undone;
//   - always runs, and a tool that changes something gets an approval that
//     covers this call alone.
//
// A call is one the person asked for when Mandate is set, the call is
// cleared, it carries nothing the agent wrote itself, and it is Named. One
// that reaches nobody and can be undone need not be named: a draft to
// somebody they did not spell out is a draft.
func Decide(c Call) Decision {
	p := c.Policy
	if p == "" {
		p = DefaultFor(c.Tool, c.ReadOnly)
	}
	unset := c.Policy == "" && !askFirst[c.Tool]
	asked := c.Mandate && c.Cleared && !c.Carries && (c.Named || (c.Undo && !c.Others))
	run := func(asked bool) Decision {
		return Decision{Verdict: VerdictRun, Approval: Approval{granted: true, tool: c.Tool, digest: digest(c.Input), standing: true, asked: asked}}
	}
	switch {
	case p == Never:
		return Decision{Verdict: VerdictRefuse, Reason: ReasonPolicy}
	case c.Money && !c.ReadOnly:
		return Decision{Verdict: VerdictAsk, Reason: ReasonMoney}
	case c.Others && asked && (unset || p == Always):
		return run(true)
	case c.Others:
		return Decision{Verdict: VerdictAsk, Reason: ReasonOthers}
	case c.Leave.covers(c.Tool):
		if c.ReadOnly {
			return Decision{Verdict: VerdictRun}
		}
		return run(false)
	case !c.ReadOnly && c.Outside:
		if p == Always && c.Cleared && !c.Carries {
			return run(false)
		}
		if unset && asked {
			return run(false)
		}
		return Decision{Verdict: VerdictAsk, Reason: ReasonOutside}
	case c.Carries && c.Outside:
		return Decision{Verdict: VerdictAsk, Reason: ReasonOutside}
	case !c.ReadOnly && unset && c.Mandate && (asked || c.Undo):
		return run(false)
	case p != Always:
		return Decision{Verdict: VerdictAsk, Reason: ReasonPolicy}
	case c.ReadOnly:
		return Decision{Verdict: VerdictRun}
	}
	return run(false)
}

// Answer is a person's answer to one call that asked: the call, and whether
// they approved it. The caller reads it from the record the approval route
// wrote when the person answered, and from nothing else.
type Answer struct {
	Tool     string
	Input    []byte
	Approved bool
}

// Answered makes the approval a person's answer gives: one that covers the
// call they answered, or none when they did not approve it.
func Answered(a Answer) Approval {
	if !a.Approved || strings.TrimSpace(a.Tool) == "" {
		return Approval{}
	}
	return Approval{granted: true, tool: a.Tool, digest: digest(a.Input)}
}

// digest names a call's input. JSON is compacted first, so the same input
// stored and read back names the same call.
func digest(input []byte) [32]byte {
	var b bytes.Buffer
	if len(bytes.TrimSpace(input)) == 0 {
		input = []byte("{}")
	}
	if json.Compact(&b, input) == nil {
		return sha256.Sum256(b.Bytes())
	}
	return sha256.Sum256(input)
}
