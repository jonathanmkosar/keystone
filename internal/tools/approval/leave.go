package approval

import "strings"

// Leave for a task (P10-23, decision 1043). A person who gives the agent a
// task answers one card that names the tools it will use. Their answer to
// that card is a Leave, and Decide lets a call it covers run without asking
// again.
//
// Fixed rule 2 holds as written. A Leave is made only from a person's own
// recorded answer (GaveLeave takes an Answer, as Answered does), so content
// the agent read can ask for a leave and can never give one. A Leave does
// not cover a call that reaches other people, a tool set to never, or the
// asking for a leave itself.

// LeaveTool is the tool whose approved call is a leave. It always asks: the
// turn gives Decide its call with the policy ask, whatever the person set.
const LeaveTool = "allow_task"

// Leave is a person's leave for one task. Only GaveLeave makes one that
// covers anything; the zero value covers nothing.
type Leave struct {
	granted bool
	tools   map[string]bool
}

// GaveLeave makes the leave a person's answer to the leave card gives: for
// the tools the card named. An answer that did not approve, or that
// answered another tool, gives none.
func GaveLeave(a Answer, tools []string) Leave {
	if !a.Approved || a.Tool != LeaveTool {
		return Leave{}
	}
	l := Leave{granted: true, tools: map[string]bool{}}
	for _, t := range tools {
		if t = strings.TrimSpace(t); t != "" && t != LeaveTool {
			l.tools[t] = true
		}
	}
	return l
}

// Granted reports whether the person gave a leave at all.
func (l Leave) Granted() bool { return l.granted }

// covers says whether the leave names a call's tool. The asking for a
// leave is never covered by one.
func (l Leave) covers(tool string) bool {
	return l.granted && tool != LeaveTool && l.tools[tool]
}
