package approval

import "strings"

// Leave for a task (P10-23, decision 1043). A person who gives the agent a
// task answers one card that names where it will act: the sites it will
// click and type on, signed in as them, and the tools it will use. Their
// answer to that card is a Leave, and Decide lets a call it covers run
// without asking again.
//
// Fixed rule 2 holds as written. A Leave is made only from a person's own
// recorded answer (GaveLeave takes an Answer, as Answered does), so content
// the agent read can ask for a leave and can never give one. A Leave does
// not cover a call that reaches other people, a call marked Grave, a tool
// set to never, or the asking for a leave itself.

// LeaveTool is the tool whose approved call is a leave. It always asks: the
// turn gives Decide its call with the policy ask, whatever the person set.
const LeaveTool = "allow_task"

// Leave is a person's leave for one task. Only GaveLeave makes one that
// covers anything; the zero value covers nothing.
type Leave struct {
	granted bool
	tools   map[string]bool
	sites   map[string]bool
}

// GaveLeave makes the leave a person's answer to the leave card gives: for
// the tools and the sites the card named. An answer that did not approve,
// or that answered another tool, gives none.
func GaveLeave(a Answer, tools, sites []string) Leave {
	if !a.Approved || a.Tool != LeaveTool {
		return Leave{}
	}
	l := Leave{granted: true, tools: map[string]bool{}, sites: map[string]bool{}}
	for _, t := range tools {
		if t = strings.TrimSpace(t); t != "" && t != LeaveTool {
			l.tools[t] = true
		}
	}
	for _, s := range sites {
		if s = strings.ToLower(strings.TrimSpace(s)); s != "" {
			l.sites[s] = true
		}
	}
	return l
}

// Granted reports whether the person gave a leave at all.
func (l Leave) Granted() bool { return l.granted }

// covers says whether the leave names where a call acts: its site, for a
// call that acts on a site, or else its tool. The asking for a leave is
// never covered by one.
func (l Leave) covers(tool, site string) bool {
	switch {
	case !l.granted || tool == LeaveTool:
		return false
	case site != "":
		return l.under(strings.ToLower(strings.TrimSpace(site)))
	}
	return l.tools[tool]
}

// under says whether a site is one the leave names or a name under one:
// a leave for "harbour.example" covers "harbour.example" and
// "keys.harbour.example", never "notharbour.example".
func (l Leave) under(site string) bool {
	for s := range l.sites {
		if site == s || strings.HasSuffix(site, "."+s) {
			return true
		}
	}
	return false
}
