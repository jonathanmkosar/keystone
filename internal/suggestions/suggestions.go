// Package suggestions picks the quick buttons under the new chat's composer
// (P10-21): up to a few things a person may want to do next, chosen by
// rules over what Keystone already keeps, with no model call.
//
// The rules are one plain function, Pick, over Facts. Read gathers the
// facts from one person's store, and the route answers the list, so the
// page only draws it. In order:
//
//  1. Something needs the person: a connector whose sign-in is gone, a
//     scheduled run that failed today, a run that waits for their answer.
//     Each goes to the fix.
//  2. A scheduled task to run now: the first that has not run today, or
//     whose run today failed.
//  3. The chat to carry on: the most recent one the person started that
//     has work under way or was active within the day.
//  4. The standing ones, by what is set up: the wiki, research.
//
// docs/architecture/suggestions.md is the contract.
package suggestions

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The kinds of suggestion, in the order they are offered.
const (
	// KindNeedsYou is something that waits on the person. The page draws
	// it in the soft accent, and it comes first.
	KindNeedsYou = "needs_you"
	// KindRun starts a scheduled task's run now.
	KindRun = "run"
	// KindContinue opens the chat to carry on.
	KindContinue = "continue"
	// KindStanding depends only on what is set up.
	KindStanding = "standing"
)

// Where a suggestion came from, which the page's small icon shows.
const (
	SourceConnector = "connector"
	SourceSchedule  = "schedule"
	SourceChat      = "chat"
	SourceResearch  = "research"
	SourceWiki      = "wiki"
)

// What pressing a suggestion does. None sends a message.
const (
	// ActionOpen goes to a path of the app, To.
	ActionOpen = "open"
	// ActionRunSchedule starts a run of ScheduleID with POST
	// schedules/{id}/run and opens the run's chat.
	ActionRunSchedule = "run_schedule"
	// ActionOpenChat opens ChatID.
	ActionOpenChat = "open_chat"
	// ActionCompose puts Text in the composer, for the person to finish.
	ActionCompose = "compose"
	// ActionResearch turns the composer's Research control on.
	ActionResearch = "research"
)

// The app's own paths a suggestion opens.
const (
	PathConnectors = "/settings/connectors"
	PathScheduled  = "/scheduled"
)

// Action is what pressing a suggestion does.
type Action struct {
	// Type is open, run_schedule, open_chat, compose or research.
	Type string `json:"type"`
	// To is the app's path, for open.
	To string `json:"to,omitempty"`
	// ScheduleID is the schedule to run, for run_schedule.
	ScheduleID string `json:"schedule_id,omitempty"`
	// ChatID is the chat to open, for open_chat.
	ChatID string `json:"chat_id,omitempty"`
	// Text is what goes in the composer, for compose.
	Text string `json:"text,omitempty"`
}

// Suggestion is one quick button.
type Suggestion struct {
	// Kind is needs_you, run, continue or standing.
	Kind string `json:"kind"`
	// Source is connector, schedule, chat, research or wiki.
	Source string `json:"source"`
	// Label is the button's words, with any name or title in it cut to
	// fit one pill.
	Label string `json:"label"`
	// Says is the whole of it in a sentence, for the button's tooltip.
	Says   string `json:"says"`
	Action Action `json:"action"`
}

// Connector is what the rules know of one of the person's connectors.
type Connector struct {
	// Label is the name the person knows it by.
	Label string
	// Google says it is Gmail or Calendar, which share one sign-in.
	Google bool
	// SignInGone says it is on and its last try failed because its sign-in
	// no longer works.
	SignInGone bool
}

// Schedule is what the rules know of one of the person's scheduled tasks.
type Schedule struct {
	ID   string
	Name string
	// Once says it runs one time, on a date.
	Once bool
	// LastStatus is its newest run's status: starting, queued, running,
	// paused, done, stopped, failed or gone. Empty means it has never run.
	LastStatus string
	// LastStarted is when that run started.
	LastStarted time.Time
	// LastChatID is that run's chat, when it has one.
	LastChatID string
	// LastWaiting says a tool call of that run waits for the person.
	LastWaiting bool
}

// Chat is a chat the person started, as a candidate to carry on.
type Chat struct {
	ID    string
	Title string
	// Active is when its last message was written.
	Active time.Time
	// UnderWay says a reply, a background task or research started from it
	// has not ended.
	UnderWay bool
	// Research is the title of the research under way from it, if any.
	Research string
}

// Facts are everything the rules read, for one person at one moment.
type Facts struct {
	Now time.Time
	// Zone is the person's time zone, which says what today is. Nil means
	// UTC.
	Zone *time.Location
	// Connectors are the person's own, in their order.
	Connectors []Connector
	// Schedules are the person's, oldest first.
	Schedules []Schedule
	// Chats are the chats the person started, the newest message first. A
	// sub-agent's chat, a task's or a research task's own chat, an
	// incognito chat and an archived one are never among them (Read).
	Chats []Chat
	// Wiki says a knowledge store is connected, and WikiStarter is what
	// Ask my wiki puts in the composer.
	Wiki        bool
	WikiStarter string
	// Research says a research task could start now.
	Research bool
}

// Limits are the values of the settings the rules run with.
type Limits struct {
	// Max is the most suggestions: interface.suggestions_max.
	Max int
	// ContinueWithin is how long after its last message a chat is still
	// offered: interface.suggestions_continue_within.
	ContinueWithin time.Duration
	// LabelChars is the most characters of a name or title in a label:
	// interface.suggestions_label_chars.
	LabelChars int
}

// The statuses of a run that has not ended (internal/schedules).
var runOpen = map[string]bool{"starting": true, "queued": true, "running": true, "paused": true}

const runFailed = "failed"

// Pick returns the suggestions for the facts, in order, at most lim.Max of
// them. With nothing to offer it returns none.
func Pick(f Facts, lim Limits) []Suggestion {
	out := []Suggestion{}
	out = append(out, needsYou(f, lim)...)
	if s, ok := runNow(f, lim); ok {
		out = append(out, s)
	}
	if s, ok := carryOn(f, lim); ok {
		out = append(out, s)
	}
	out = append(out, standing(f)...)
	return out[:min(len(out), max(lim.Max, 0))]
}

// needsYou is rule 1: a connector whose sign-in is gone, then a scheduled
// run that failed today, then a run that waits for an answer.
func needsYou(f Facts, lim Limits) []Suggestion {
	var out []Suggestion
	google := false
	for _, c := range f.Connectors {
		if !c.SignInGone {
			continue
		}
		name := c.Label
		if c.Google {
			if google {
				continue // Gmail and Calendar share one sign-in
			}
			google, name = true, "Google"
		}
		out = append(out, Suggestion{
			Kind: KindNeedsYou, Source: SourceConnector,
			Label:  "Reconnect " + Cut(name, lim.LabelChars),
			Says:   "The sign-in for " + name + " no longer works. Connect it again on Settings, Connectors.",
			Action: Action{Type: ActionOpen, To: PathConnectors},
		})
	}
	for _, s := range f.Schedules {
		if s.LastStatus == runFailed && sameDay(s.LastStarted, f.Now, f.Zone) {
			out = append(out, Suggestion{
				Kind: KindNeedsYou, Source: SourceSchedule,
				Label:  Cut(s.Name, lim.LabelChars) + " failed",
				Says:   s.Name + " failed today. See why on Scheduled.",
				Action: Action{Type: ActionOpen, To: PathScheduled},
			})
		}
	}
	for _, s := range f.Schedules {
		if s.LastWaiting && runOpen[s.LastStatus] && s.LastChatID != "" {
			out = append(out, Suggestion{
				Kind: KindNeedsYou, Source: SourceSchedule,
				Label:  "Answer " + Cut(lowerFirst(s.Name), lim.LabelChars),
				Says:   s.Name + " is waiting for your answer in its chat.",
				Action: Action{Type: ActionOpenChat, ChatID: s.LastChatID},
			})
		}
	}
	return out
}

// runNow is rule 2: the first schedule, oldest first, that has not run
// today or whose run today failed. A schedule with a run under way is
// passed over, since a second run of it is refused, and so is a one-time
// schedule, whose day is its own.
func runNow(f Facts, lim Limits) (Suggestion, bool) {
	for _, s := range f.Schedules {
		if s.Once || runOpen[s.LastStatus] {
			continue
		}
		today := s.LastStatus != "" && sameDay(s.LastStarted, f.Now, f.Zone)
		if today && s.LastStatus != runFailed {
			continue
		}
		says := "Run " + s.Name + " now, in a chat of its own."
		if today {
			says = "Run " + s.Name + " again: its run today failed."
		}
		return Suggestion{
			Kind: KindRun, Source: SourceSchedule,
			Label:  "Run " + mine(Cut(s.Name, lim.LabelChars)),
			Says:   says,
			Action: Action{Type: ActionRunSchedule, ScheduleID: s.ID},
		}, true
	}
	return Suggestion{}, false
}

// carryOn is rule 3: the most recent chat the person started that has work
// under way, or whose last message is within lim.ContinueWithin.
func carryOn(f Facts, lim Limits) (Suggestion, bool) {
	for _, c := range f.Chats {
		recent := lim.ContinueWithin > 0 && !c.Active.After(f.Now) && f.Now.Sub(c.Active) <= lim.ContinueWithin
		if !c.UnderWay && !recent {
			continue
		}
		s := Suggestion{Kind: KindContinue, Source: SourceChat, Action: Action{Type: ActionOpenChat, ChatID: c.ID}}
		title := strings.TrimSpace(c.Title)
		switch {
		case c.Research != "":
			s.Source = SourceResearch
			if title == "" {
				title = strings.TrimSpace(c.Research)
			}
			s.Says = "Open " + quoted(title) + ", where research is still under way."
		case c.UnderWay:
			s.Says = "Open " + quoted(title) + ", where work is still under way."
		default:
			s.Says = "Open " + quoted(title) + ", your most recent chat."
		}
		s.Label = "Continue your last chat"
		if title != "" {
			s.Label = "Continue " + Cut(title, lim.LabelChars)
		}
		return s, true
	}
	return Suggestion{}, false
}

// standing is rule 4: what is set up.
func standing(f Facts) []Suggestion {
	var out []Suggestion
	if f.Wiki && strings.TrimSpace(f.WikiStarter) != "" {
		out = append(out, Suggestion{
			Kind: KindStanding, Source: SourceWiki,
			Label:  "Ask my wiki",
			Says:   "Start a question for your knowledge store. Nothing is sent until you send it.",
			Action: Action{Type: ActionCompose, Text: f.WikiStarter},
		})
	}
	if f.Research {
		out = append(out, Suggestion{
			Kind: KindStanding, Source: SourceResearch,
			Label:  "Start a research report",
			Says:   "Turn Research on: your next message starts a long report from many sources.",
			Action: Action{Type: ActionResearch},
		})
	}
	return out
}

// sameDay reports whether two moments fall on one calendar day in the
// person's zone.
func sameDay(a, b time.Time, zone *time.Location) bool {
	if a.IsZero() || b.IsZero() {
		return false
	}
	if zone == nil {
		zone = time.UTC
	}
	ay, am, ad := a.In(zone).Date()
	by, bm, bd := b.In(zone).Date()
	return ay == by && am == bm && ad == bd
}

// quoted puts a title in quotation marks, or names the chat when it has
// no title.
func quoted(title string) string {
	if title == "" {
		return "your last chat"
	}
	return "“" + title + "”"
}

// mine puts "my" before a schedule's name, as a person would say it: "my
// morning brief". A name that already starts with "my" keeps its one.
func mine(name string) string {
	low := lowerFirst(name)
	if strings.HasPrefix(strings.ToLower(low), "my ") {
		return low
	}
	return "my " + low
}

// lowerFirst lowers a name's first letter when its first word is written
// as a sentence's first word is, one capital and then small letters, so
// "Morning brief" reads "morning brief" inside a label. A first word in
// capitals or mixed, as "NOAA tides" or "iPad notes", is left as it is.
func lowerFirst(name string) string {
	word := name
	if i := strings.IndexFunc(name, unicode.IsSpace); i >= 0 {
		word = name[:i]
	}
	first, size := utf8.DecodeRuneInString(word)
	if size == 0 || !unicode.IsUpper(first) || len(word) == size {
		return name
	}
	for _, r := range word[size:] {
		if !unicode.IsLower(r) {
			return name
		}
	}
	return string(unicode.ToLower(first)) + name[size:]
}

// Cut returns s on one line and at most most characters long. A longer one
// is cut at the end of a word where one ends in its second half, and ends
// with an ellipsis.
func Cut(s string, most int) string {
	s = strings.Join(strings.Fields(s), " ")
	if most < 1 || utf8.RuneCountInString(s) <= most {
		return s
	}
	runes := []rune(s)[:most-1]
	for i := len(runes) - 1; i >= most/2; i-- {
		if runes[i] == ' ' {
			runes = runes[:i]
			break
		}
	}
	return strings.TrimRight(string(runes), " ,.;:-–—") + "…"
}
