package suggestions

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/knowledge"
	"github.com/jonathanmkosar/keystone/internal/schedules"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/settings"
)

// The settings, in settings/interface.json.
const (
	// KeyOn is the install's switch: off, nobody is offered any.
	KeyOn = "interface.suggestions"
	// KeyShow is the person's own switch.
	KeyShow = "interface.suggestions_show"
	// KeyMax is the most suggestions shown at once.
	KeyMax = "interface.suggestions_max"
	// KeyContinueWithin is how long after its last message a chat is still
	// offered as Continue.
	KeyContinueWithin = "interface.suggestions_continue_within"
	// KeyLabelChars is the most characters of a name or title in a label.
	KeyLabelChars = "interface.suggestions_label_chars"
	// KeyWikiStarter is what Ask my wiki puts in the composer.
	KeyWikiStarter = "interface.suggestions_wiki_starter"
)

// The bounds of those settings. A value outside them is read as the nearer
// end.
const (
	maxMost       = 8
	labelCharsMin = 8
	labelCharsMax = 80
	// chatsRead is the most chats read as candidates to carry on. The rule
	// takes the first that fits, so a few are plenty.
	chatsRead = 20
)

// Sources are what the facts need that a store alone does not give.
type Sources struct {
	// Schedules lists a person's schedules as the Scheduled screen does:
	// the scheduler's List. Nil offers nothing from schedules.
	Schedules func(ctx context.Context, s *tenant.Store) (schedules.SchedulesReply, error)
	// Research says whether a research task could start now for a person.
	// Nil offers no research.
	Research func(ctx context.Context, s *tenant.Store) (bool, error)
}

// Reply answers GET suggestions.
type Reply struct {
	// On says suggestions are on for this person: the install's switch and
	// their own. Off, there are none.
	On bool `json:"on"`
	// Suggestions are the quick buttons, in the order they are drawn.
	Suggestions []Suggestion `json:"suggestions"`
}

// config is the settings as they stand for one person.
type config struct {
	on, show    bool
	wikiStarter string
	limits      Limits
}

func readConfig(ctx context.Context, s *tenant.Store, reg []settings.Setting) (config, error) {
	var c config
	var err error
	get := func(key string, parse func(string) error) {
		if err != nil {
			return
		}
		var v string
		if v, err = tenantsettings.Get(ctx, s, reg, key); err != nil {
			return
		}
		if perr := parse(v); perr != nil {
			err = fmt.Errorf("%s: %w", key, perr)
		}
	}
	get(KeyOn, func(v string) (e error) { c.on, e = strconv.ParseBool(v); return })
	get(KeyShow, func(v string) (e error) { c.show, e = strconv.ParseBool(v); return })
	get(KeyMax, func(v string) (e error) { c.limits.Max, e = strconv.Atoi(v); return })
	get(KeyContinueWithin, func(v string) (e error) { c.limits.ContinueWithin, e = time.ParseDuration(v); return })
	get(KeyLabelChars, func(v string) (e error) { c.limits.LabelChars, e = strconv.Atoi(v); return })
	get(KeyWikiStarter, func(v string) error { c.wikiStarter = v; return nil })
	if err != nil {
		return config{}, err
	}
	c.limits.Max = min(max(c.limits.Max, 0), maxMost)
	c.limits.LabelChars = min(max(c.limits.LabelChars, labelCharsMin), labelCharsMax)
	return c, nil
}

// Read is the suggestions for one person at now: the one function behind
// GET /api/v1/suggestions. A part of the facts that cannot be read offers
// nothing and is returned among the problems, for the log; the rest is
// still offered.
func Read(ctx context.Context, s *tenant.Store, reg []settings.Setting, src Sources, now time.Time) (Reply, []error, error) {
	cfg, err := readConfig(ctx, s, reg)
	if err != nil {
		return Reply{}, nil, err
	}
	reply := Reply{Suggestions: []Suggestion{}}
	if !cfg.on || !cfg.show || cfg.limits.Max == 0 {
		return reply, nil, nil
	}
	reply.On = true
	facts, problems := gather(ctx, s, reg, src, cfg, now)
	reply.Suggestions = Pick(facts, cfg.limits)
	return reply, problems, nil
}

// gather reads the facts from the person's store and the sources.
func gather(ctx context.Context, s *tenant.Store, reg []settings.Setting, src Sources, cfg config, now time.Time) (Facts, []error) {
	f := Facts{Now: now, Zone: time.Local, WikiStarter: cfg.wikiStarter}
	var problems []error
	note := func(what string, err error) {
		problems = append(problems, fmt.Errorf("%s: %w", what, err))
	}

	if kept, err := connectors.List(ctx, s); err != nil {
		note("connectors", err)
	} else {
		for _, k := range kept {
			f.Connectors = append(f.Connectors, Connector{
				Label: k.DisplayName(), Google: connectors.IsGoogle(k.Connector), SignInGone: connectors.SignInGone(k),
			})
		}
	}

	if src.Schedules != nil {
		if listed, err := src.Schedules(ctx, s); err != nil {
			note("schedules", err)
		} else {
			if listed.Zone.Name != "" {
				if zone, zerr := time.LoadLocation(listed.Zone.Name); zerr == nil {
					f.Zone = zone
				}
			}
			upkeep, err := wikiSchedules(ctx, s)
			if err != nil {
				note("wiki jobs", err)
			}
			for _, sc := range listed.Schedules {
				if upkeep[sc.ID] {
					continue // a wiki upkeep job's schedule is Keystone's own housekeeping
				}
				one := Schedule{ID: sc.ID, Name: sc.Name, Once: sc.Recurrence.Kind == "once"}
				if r := sc.LastRun; r != nil {
					one.LastStatus, one.LastStarted, one.LastChatID, one.LastWaiting = r.Status, r.Started, r.ChatID, r.Waiting
				}
				f.Schedules = append(f.Schedules, one)
			}
		}
	}

	if chats, err := chatsToCarryOn(ctx, s, now, cfg.limits.ContinueWithin); err != nil {
		note("chats", err)
	} else {
		f.Chats = chats
	}

	if adapter, err := tenantsettings.Get(ctx, s, reg, knowledge.SettingAdapter); err != nil {
		note("knowledge store", err)
	} else {
		f.Wiki = adapter != "" && adapter != "none"
	}

	if src.Research != nil {
		if ok, err := src.Research(ctx, s); err != nil {
			note("research", err)
		} else {
			f.Research = ok
		}
	}
	return f, problems
}

// wikiSchedules are the ids of the schedules the wiki upkeep jobs keep
// (internal/wikijobs).
func wikiSchedules(ctx context.Context, s *tenant.Store) (map[string]bool, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT schedule_id FROM wiki_jobs WHERE schedule_id <> ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Times are stored as text of one fixed width, as internal/chat writes
// them, so they compare as text.
const timeLayout = "2006-01-02T15:04:05.000Z"

// chatsToCarryOn reads the chats the person started that could be carried
// on, the newest message first: a chat with a message of theirs that is
// not archived, not incognito, and not the chat a sub-agent, a background
// task, a scheduled run, a wiki job or a research task works in. It reads
// the tables of the parts that keep those marks and changes nothing in
// them, as the table of every chat does (internal/turn/manage.go).
//
// Only chats with work under way, or a message within the window, are
// read: that bounds the read, and Pick applies the rule itself.
func chatsToCarryOn(ctx context.Context, s *tenant.Store, now time.Time, within time.Duration) ([]Chat, error) {
	since := now.UTC().Format(timeLayout) // nothing is newer than now: only work under way is read
	if within > 0 {
		since = now.Add(-within).UTC().Format(timeLayout)
	}
	rows, err := s.DB().QueryContext(ctx, `
		SELECT id, title, active_at, under_way, research FROM (
			SELECT c.id, c.title, c.active_at, c.seq,
				(EXISTS (SELECT 1 FROM turns t WHERE t.chat_id = c.id AND t.status IN ('queued', 'running'))
					OR EXISTS (SELECT 1 FROM jobs j WHERE j.chat_id = c.id AND j.status IN ('queued', 'running'))
					OR EXISTS (SELECT 1 FROM research r WHERE r.chat_id = c.id AND r.status IN ('queued', 'running'))) AS under_way,
				COALESCE((SELECT r.title FROM research r WHERE r.chat_id = c.id AND r.status IN ('queued', 'running') ORDER BY r.seq DESC LIMIT 1), '') AS research
			FROM chats c
			WHERE c.archived = 0
				AND EXISTS (SELECT 1 FROM messages m WHERE m.chat_id = c.id AND m.role = 'user')
				AND NOT EXISTS (SELECT 1 FROM subagents a WHERE a.work_chat_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM jobs j WHERE j.work_chat_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM schedule_runs sr WHERE sr.chat_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM wiki_runs w WHERE w.chat_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM research r WHERE r.work_chat_id = c.id)
				AND NOT EXISTS (SELECT 1 FROM memory_chats mc WHERE mc.chat_id = c.id AND mc.incognito = 1)
		)
		WHERE under_way OR active_at >= ?
		ORDER BY active_at DESC, seq DESC
		LIMIT ?`, since, chatsRead)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Chat
	for rows.Next() {
		var c Chat
		var active string
		if err := rows.Scan(&c.ID, &c.Title, &active, &c.UnderWay, &c.Research); err != nil {
			return nil, err
		}
		if c.Active, err = time.Parse(timeLayout, active); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
