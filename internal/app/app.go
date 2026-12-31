// Package app is the one list of every route Keystone serves, and the
// place the API's settings are read.
//
// The binary serves app.Handler, the verify checks walk app.Routes, and the
// OpenAPI document is built from the same list, so all three see the same
// routes. A part that brings routes of its own adds them in Routes.
package app

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strconv"
	"time"

	"keystone/internal/access"
	"keystone/internal/adapters"
	"keystone/internal/adminaccount"
	"keystone/internal/adminapi"
	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/artifacts"
	"keystone/internal/brief"
	"keystone/internal/connectors"
	"keystone/internal/debugfile"
	"keystone/internal/jobs"
	"keystone/internal/knowledge/facts"
	"keystone/internal/knowledge/waymarks/keeper"
	"keystone/internal/moneyapi"
	"keystone/internal/nightly"
	"keystone/internal/notify"
	"keystone/internal/operations"
	"keystone/internal/research"
	"keystone/internal/sandbox"
	"keystone/internal/schedules"
	"keystone/internal/settingsapi"
	"keystone/internal/setupapi"
	"keystone/internal/shareapi"
	"keystone/internal/signals"
	"keystone/internal/signin"
	"keystone/internal/subagents"
	"keystone/internal/suggestions"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
	"keystone/internal/tools"
	"keystone/internal/tools/leave"
	"keystone/internal/tools/web"
	"keystone/internal/turn"
	"keystone/internal/unattended"
	"keystone/internal/uploads"
	"keystone/internal/usagereport"
	"keystone/internal/viewsapi"
	"keystone/internal/visuals"
	"keystone/internal/waymarksweb"
	"keystone/internal/wikijobs"
	"keystone/settings"
)

// APIVersion is the version of the API, as the OpenAPI document states it.
// It matches the v1 in every route's path, and is not the binary's version.
const APIVersion = "1"

// Config is everything the API runs with.
type Config struct {
	// Install is the data folder. It is not a setting: the caller opens it.
	Install *tenant.Install
	// Log is where the server's own log goes. Nil means nowhere.
	Log io.Writer

	// The rest are settings, in settings/core.json.

	SignIn       signin.Options
	ListPeople   bool          // signin.list_people
	SecureCookie bool          // server.secure_cookie
	MaxBodyBytes int64         // server.max_body_bytes
	Heartbeat    time.Duration // server.stream_heartbeat
	PageLimit    int           // server.page_limit
	// Admin is what admin accounts sign in and keep sessions with: the
	// signin. settings, admin.session_for and admin.idle_for (P15-01).
	Admin adminaccount.Options

	// Turns are the settings chats and turns run with, in
	// settings/chats.json.
	Turns turn.Config
	// Adapters are the model adapters this binary has. It is not a setting:
	// whoever starts the server makes the set. Nil means the fake alone.
	Adapters adapters.Set
	// runner works the turns. Handler and Open make it.
	runner *turn.Runner
	// Tools are the tools a turn may offer a model and run. It is not a
	// setting: whoever starts the server may make the registry. Nil means
	// the built-in tools, as Tools returns them.
	Tools *tools.Registry
	// toolsPlaced is turnOptions' own mark.
	toolsPlaced bool
	// Connectors is what each person's connectors run with (P7-04):
	// settings in settings/agents.json.
	Connectors connectors.Options
	// Web is what web_search and web_fetch run with (P7-03): settings in
	// settings/agents.json. A caller may give Web.Searcher its own search
	// provider, or point Web.SearchEndpoint somewhere else.
	Web   web.Options
	Leave leave.Options // P10-23: the leave for a task
	// Jobs is what background tasks run with (P8-01), in
	// settings/agents.json.
	Jobs jobs.Config
	// jobs works the background tasks. Handler, Open and Routes make it,
	// before the turn runner, so the tool that starts a task can be given
	// it, and bind it to the turn runner after.
	jobs *jobs.Runner
	// Schedules is what scheduled tasks run with (P8-03), in
	// settings/agents.json.
	Schedules schedules.Config
	// Clock is the scheduler's clock (P8-03). It is not a setting. Nil means
	// the machine's; a check sets it to stand for time that passed while
	// the server was stopped.
	Clock func() time.Time
	// schedules keeps the schedules and starts their runs. Handler and
	// routes make it, after the task runner; Handler starts it.
	schedules *schedules.Scheduler
	// Unattended is what the switch that pauses every agent and schedule
	// runs with (P8-05), in settings/agents.json.
	Unattended unattended.Config
	// Uploads is what may be uploaded to a chat (P9-02), in
	// settings/uploads.json.
	Uploads uploads.Options
	// Artifacts is what artifacts are kept and shown with (P9-03), in
	// settings/artifacts.json.
	Artifacts artifacts.Options
	// Code is the limits of code a model runs (P25-01), in settings/agents.json.
	Code sandbox.Options
	// DebugFile is what a chat's debug file is made with (decision 1024),
	// in settings/chats.json.
	DebugFile debugfile.Options
	// WikiJobs is what the wiki upkeep jobs run with (P8-06), in
	// settings/agents.json.
	WikiJobs wikijobs.Config
	// wiki keeps the wiki jobs' schedules and writes their answers. Handler
	// and routes make it, after the scheduler; Handler starts it.
	wiki *wikijobs.Runner
	// Waymarks is what the Waymarks Keystone runs for each person runs
	// with (P12-06), in settings/knowledge.json.
	Waymarks keeper.Config
	// waymarks runs them. Handler makes it when they are on.
	waymarks *keeper.Keeper
	// Operations is what the sampler of every person's limits runs with
	// (P11-03), in settings/core.json.
	Operations operations.Config
	// Subagents is what sub-agents run with (P8-02), in settings/agents.json.
	Subagents subagents.Config
	// subagents starts sub-agents and gathers their results. Handler, Open
	// and routes make it before the turn runner, so run_subagents can be
	// given it, and bind it to the turn runner after.
	subagents *subagents.Runner
	// Research is what research mode runs with (P8-04), in settings/agents.json.
	Research research.Config
	// research starts and works research tasks. Handler, Open and routes make
	// it after the sub-agents' runner and before the turn runner, and bind it
	// to the turn runner after.
	research *research.Runner
	// Access is what sign-in through Cloudflare Access runs with (P2-06):
	// the signin.access settings, in settings/core.json.
	Access access.Options
	// AccessVerifier checks Access tokens at the door. It is not a setting:
	// nil means one made from Access, when that is switched on and whole
	// (access.go). A check gives its own, whose client trusts a stand-in
	// team served on this machine.
	AccessVerifier *access.Verifier
	// Notify is what notices on the phone are sent with (P22-04): the
	// install's settings in settings/notify.json.
	Notify notify.Config
	// Money is how often feeds are looked for and how large a statement may
	// be (P30).
	Money moneyapi.Config
	// Brief is the morning brief's settings (P22-09).
	Brief brief.Config
	// Sorting is how what is new is sorted (P22-11).
	Sorting signals.SortConfig
	// Facts is how new facts are compared with old ones (P22-06).
	Facts facts.Config
	// Signals is how often mail and calendars are asked what is new (P22-10).
	Signals signals.Config
	// NotifyReach is how Apple's push service is reached. It is not a
	// setting: nil means the network; a check gives a stand-in's
	// (notify/apnstest).
	NotifyReach *notify.Reach
	// notifier decides and sends notices. Handler, Open and routes make it
	// before the task runner, research and the turn runner, which are
	// given its Func (notify.go).
	notifier *notify.Notifier
	// money reads the person's feeds and serves the Money page (P30).
	// Handler and routes make it when it is nil.
	money *moneyapi.Keeper
	// nightly backs everyone up each night, once there is a folder and a key (P13-06).
	nightly *nightly.Keeper
	// brief writes each person's morning brief and serves its page (P22-09).
	brief *brief.Keeper
}

// Defaults returns the configuration as the settings registry ships it,
// with no data folder and no log.
func Defaults() (Config, error) {
	reg, err := settings.Registry()
	if err != nil {
		return Config{}, err
	}
	return ReadConfig(func(key string) (string, bool) {
		s, ok := settings.Lookup(reg, key)
		return s.Default, ok
	})
}

// ReadConfig builds the configuration from wherever setting values are
// kept. get returns the value for a setting's key.
func ReadConfig(get func(key string) (string, bool)) (Config, error) {
	var c Config
	var err error
	if c.SignIn, err = signin.ReadOptions(get); err != nil {
		return Config{}, err
	}
	if c.Turns, err = turn.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// The connectors' settings (P7-04), in settings/agents.json.
	if c.Connectors, err = connectors.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// The web tools' settings (P7-03), in settings/agents.json.
	if c.Web, err = web.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// How long a leave for a task lasts (P10-23), in settings/agents.json.
	if c.Leave, err = leave.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// Background tasks' settings (P8-01), in settings/agents.json.
	if c.Jobs, err = jobs.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Scheduled tasks' settings (P8-03), in settings/agents.json.
	if c.Schedules, err = schedules.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// The pause switch's settings (P8-05), in settings/agents.json.
	if c.Unattended, err = unattended.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Uploads' settings (P9-02), in settings/uploads.json.
	if c.Uploads, err = uploads.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// Artifacts' settings (P9-03), in settings/artifacts.json.
	if c.Artifacts, err = artifacts.ReadOptions(get); err != nil {
		return Config{}, err
	}
	if c.Code, err = sandbox.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// The debug file's setting (decision 1024), in settings/chats.json.
	if c.DebugFile, err = debugfile.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// The wiki upkeep jobs' settings (P8-06), in settings/agents.json.
	if c.WikiJobs, err = wikijobs.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// The Waymarks Keystone runs for each person (P12-06), in settings/knowledge.json.
	if c.Waymarks, err = keeper.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// The sampler's settings for Operations (P11-03), in settings/core.json.
	if c.Operations, err = operations.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Sub-agents' settings (P8-02), in settings/agents.json.
	if c.Subagents, err = subagents.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Research mode's settings (P8-04), in settings/agents.json.
	if c.Research, err = research.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Sign-in through Cloudflare Access (P2-06), in settings/core.json.
	if c.Access, err = access.ReadOptions(get); err != nil {
		return Config{}, err
	}
	// The morning brief (P22-09), in settings/brief.json.
	if c.Brief, err = brief.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// The signal inbox (P22-10), in settings/brief.json.
	if c.Signals, err = signals.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// The quick pass over the inbox (P22-11), in settings/brief.json.
	if c.Sorting, err = signals.ReadSortConfig(get); err != nil {
		return Config{}, err
	}
	// The fact ledger (P22-06), in settings/knowledge.json.
	if c.Facts, err = facts.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Money (P30), in settings/money.json.
	if c.Money, err = moneyapi.ReadConfig(get); err != nil {
		return Config{}, err
	}
	// Notices on the phone (P22-04), in settings/notify.json.
	if c.Notify, err = notify.ReadConfig(get); err != nil {
		return Config{}, err
	}
	read := func(key string, parse func(string) error) {
		if err != nil {
			return
		}
		v, ok := get(key)
		if !ok {
			err = fmt.Errorf("the %s setting is missing", key)
			return
		}
		if perr := parse(v); perr != nil {
			err = fmt.Errorf("%s: %w", key, perr)
		}
	}
	read("signin.list_people", func(v string) (e error) { c.ListPeople, e = strconv.ParseBool(v); return })
	read("server.secure_cookie", func(v string) (e error) { c.SecureCookie, e = strconv.ParseBool(v); return })
	read("server.max_body_bytes", func(v string) (e error) { c.MaxBodyBytes, e = strconv.ParseInt(v, 10, 64); return })
	read("server.stream_heartbeat", func(v string) (e error) { c.Heartbeat, e = time.ParseDuration(v); return })
	read("server.page_limit", func(v string) (e error) { c.PageLimit, e = strconv.Atoi(v); return })
	if err != nil {
		return Config{}, err
	}
	// The admin accounts' settings (P15-01), in settings/core.json.
	if c.Admin, err = adminaccount.ReadOptions(get); err != nil {
		return Config{}, err
	}
	switch {
	case c.MaxBodyBytes < 1:
		return Config{}, errors.New("server.max_body_bytes must be 1 or more")
	case c.Heartbeat <= 0:
		return Config{}, errors.New("server.stream_heartbeat must be longer than nothing")
	case c.PageLimit < 1:
		return Config{}, errors.New("server.page_limit must be 1 or more")
	}
	return c, nil
}

// Routes returns every route Keystone serves, in the order they are listed
// in the OpenAPI document. A part that brings routes adds them here:
//
//	all = append(all, chat.Routes(...)...)
func Routes(c Config) []api.Route {
	return routes(c, api.NewLog(c.Log))
}

func routes(c Config, log *api.Log) []api.Route {
	var all []api.Route
	all = append(all, api.ShellRoutes(api.Shell{
		Install:      c.Install,
		SignIn:       c.SignIn,
		ListPeople:   c.ListPeople,
		SecureCookie: c.SecureCookie,
		PageLimit:    c.PageLimit,
		Version:      APIVersion,
		Routes:       func() []api.Route { return all },
		Log:          log,
		Access:       c.accessVerifier(log), // P2-06: access.go
	})...)
	// The admin's connectors and the install's shared service ledger are
	// kept in data/admin/ (P7-10).
	c.Connectors.Install = c.Install
	if c.notifier == nil {
		c.notifier = c.newNotifier(log) // notices on the phone (P22-04), before the runners that tell it
	}
	if c.money == nil {
		c.money = moneyapi.New(moneyapi.Options{Install: c.Install, Config: c.Money, Logf: log.Printf, Now: c.Clock}) // P30
	}
	if c.nightly == nil {
		c.nightly = nightly.New(c.Install, log, c.Clock, testtenant.IsTest) // P13-06
	}
	if c.brief == nil {
		c.brief = c.newBrief(log) // P22-09, after the notifier that tells of it
	}
	if c.jobs == nil {
		c.jobs = c.newJobs(log) // background tasks (P8-01), before the turn runner and its tools
	}
	if c.subagents == nil {
		c.subagents = c.newSubagents(log) // sub-agents (P8-02), before the turn runner and its tools
	}
	if c.research == nil {
		c.research = c.newResearch(log) // research mode (P8-04), after the sub-agents' runner and before the turn runner
	}
	if c.schedules == nil {
		c.schedules = c.newSchedules(log) // scheduled tasks (P8-03), after the task runner and before the turn runner and its tools
	}
	runner := c.runner
	if runner == nil {
		runner = turn.NewRunner(c.turnOptions(log))
	}
	c.jobs.Bind(runner)
	c.subagents.Bind(runner)
	c.research.Bind(runner) // research mode (P8-04)
	all = append(all, turn.Routes(runner)...)
	all = append(all, turn.ApprovalRoutes(runner)...) // the approval policy's (P7-02)
	all = append(all, turn.SteerRoutes(runner)...)    // a message sent while a turn works (P24, steering)
	all = append(all, turn.LocationRoutes(runner)...) // the page's answer to get_location (P10-08)
	all = append(all, turn.MemoryRoutes(runner)...)   // the memory pass's: a chat's passes and its incognito flag (P6-06)
	// The Memory screen's, view, correct and forget, and incognito chats
	// that keep no record (P6-07).
	all = append(all, turn.MemoryScreenRoutes(runner)...)
	all = append(all, turn.IncognitoRoutes(runner)...)
	// The table of every chat and the batch delete (P4-06).
	all = append(all, turn.ManageRoutes(runner)...)
	// Embeddings: where a person's page vectors stand, and a refresh now (P6-08).
	all = append(all, turn.EmbeddingRoutes(runner)...)
	// The turn inspector's (P5-04).
	all = append(all, turn.InspectorRoutes(runner)...)
	all = append(all, turn.RecapRoutes(runner)...)        // chat recaps (P5-05)
	all = append(all, turn.AttachRoutes(runner)...)       // attached chats and handoff (P5-06)
	all = append(all, turn.ProjectRoutes(runner)...)      // projects (P9-01)
	all = append(all, turn.StyleRoutes(runner)...)        // styles (P9-05)
	all = append(all, turn.SkillRoutes(runner)...)        // skills (P26)
	all = append(all, turn.HookRoutes(runner)...)         // hooks (P26)
	all = append(all, turn.FixRoutes(runner)...)          // what went wrong, and its fix (P27-01)
	all = append(all, turn.DoneRoutes(runner)...)         // what was done, and its undo (P23-02)
	all = append(all, turn.ThinkingRoutes(runner)...)     // a chat's thinking level (P10-17)
	all = append(all, turn.AutoRoutes(runner)...)         // Auto in the turn: try a stronger model (P14-04)
	all = append(all, connectors.Routes(c.Connectors)...) // the connectors' (P7-04)
	all = append(all, settingsapi.Routes()...)
	all = append(all, jobs.Routes(c.jobs)...)           // background tasks' (P8-01)
	all = append(all, schedules.Routes(c.schedules)...) // scheduled tasks' (P8-03)
	// The switch that pauses every agent and schedule (P8-05).
	all = append(all, unattended.Routes(unattended.Options{Config: c.Unattended, Log: log,
		Runs: c.jobs.Runs, Subagents: subagents.Working, Pause: c.jobs.PauseAll, Rearm: c.schedules.Rearm, Resume: c.jobs.ResumeAll})...)
	// Uploads to a chat (P9-02).
	all = append(all, uploads.Routes(c.Uploads)...)
	all = append(all, usagereport.Routes(usagereport.Options{PageLimit: c.PageLimit, Log: log})...) // the usage report (P11-02)
	// Artifacts (P9-03): a chat's, one with its versions, compare, restore,
	// download and the sandboxed page.
	all = append(all, artifacts.Routes(c.Artifacts)...)
	// A chat's debug file (decision 1024): everything held about one chat,
	// as a file for its own person to save.
	all = append(all, debugfile.Routes(c.DebugFile)...)
	// The wiki upkeep jobs (P8-06), after the scheduler.
	if c.wiki == nil {
		c.wiki = c.newWiki(log)
	}
	all = append(all, wikijobs.Routes(c.wiki)...)
	all = append(all, waymarksweb.Routes(c.instances())...) // each person's own Waymarks, opened inside Keystone (P12-06)
	// Operations and Monitor (P11-03).
	all = append(all, operations.Routes(operations.Options{Schedules: c.schedules.List, Log: log, Now: c.Clock})...)
	// The new chat screen's suggestions (P10-21): rules over what is kept, with no model call.
	all = append(all, suggestions.Routes(suggestions.Options{Sources: c.suggestionSources(), Log: log, Now: c.Clock})...)
	// Share links (P10-04): the person's four, and the two doors that show a
	// link's chat without a session.
	all = append(all, shareapi.Routes(shareapi.Options{Install: c.Install, Log: log})...)
	// Sub-agents (P8-02): a chat's lanes, and a stop for one.
	all = append(all, subagents.Routes(c.subagents)...)
	// Inline visuals (P9-04): the page a reply's diagram is drawn in, and
	// keeping one as an artifact.
	all = append(all, visuals.Routes(visuals.Options{Artifacts: c.Artifacts})...)
	// Research mode (P8-04): what a task would run with, a chat's tasks, one,
	// and its stop.
	all = append(all, research.Routes(c.research)...)
	// Notices on the phone (P22-04): the person's phones, the app's word
	// that it is open, and a test notice.
	all = append(all, notify.Routes(c.notifier)...)
	// Money (P30): the person's accounts, what they report, and the files.
	all = append(all, c.money.Routes()...)
	// The morning brief, and the goals and promises behind it (P22-07, P22-09).
	all = append(all, c.brief.Routes()...)
	// The admin account's routes (P15-01), behind the admin door. They are
	// given the one view of people, and never the install (decision 0644).
	all = append(all, adminapi.Routes(adminapi.Options{View: adminview.New(c.Install), Open: c.openAdmin, Accounts: c.Admin, SecureCookie: c.SecureCookie, Log: log})...)
	// People, the install and monitoring (P15-02): adding a person with a
	// setup code, disabling and enabling, a person's usage and the install,
	// through a view handed the pause switch's hooks, never the packages.
	all = append(all, adminapi.PeopleRoutes(adminapi.PeopleOptions{View: adminview.NewWith(c.Install, adminview.Options{
		Pause: c.jobs.PauseAll, Rearm: c.schedules.Rearm, Resume: c.jobs.ResumeAll,
		SetupCodeFor: c.Admin.SetupCodeFor, SampleEvery: c.Operations.SnapshotEvery, Now: c.Clock,
	}), Log: log})...)
	// The door a new person sets their password at, with a setup code (P15-02).
	all = append(all, setupapi.Routes(setupapi.Options{Install: c.Install, SignIn: c.SignIn, SecureCookie: c.SecureCookie, Log: log})...)
	// Settings from the browser (P15-03): a person's tenant-admin settings and the install's values.
	all = append(all, adminapi.GoogleRoutes(adminapi.Options{View: adminview.New(c.Install), Log: log})...)                          // decision 1106
	all = append(all, adminapi.BackupRoutes(adminapi.BackupOptions{View: adminview.New(c.Install), Keeper: c.nightly, Log: log})...) // P13-06
	all = append(all, adminapi.SettingsRoutes(adminapi.Options{View: adminview.New(c.Install), Log: log})...)
	// The admin's connectors, for everyone or one person (P7-10), through a
	// view handed the connectors' checks and reach, never the package.
	all = append(all, adminapi.ConnectorRoutes(adminapi.ConnectorOptions{View: adminview.NewConnectors(c.Install, adminview.ConnectorOptions{
		Hooks: c.Connectors.Hooks(), Check: c.Connectors.ListShared, Stand: c.Connectors.Standing,
	}), Log: log})...)
	// Web search providers (P7-08): a person's own and the admin's they get
	// by name; and the admin's, through a view handed the web tools'
	// functions (search.go), never the package.
	all = append(all, web.Routes(web.RouteOptions{Install: c.Install, Log: log, Now: c.Clock})...)
	all = append(all, adminapi.SearchRoutes(adminapi.SearchOptions{View: adminview.NewSearch(c.Install, searchOptions(c.Install)), Log: log})...)
	// A person's own view of what admin accounts read of theirs (P15-01).
	all = append(all, api.AdminEntriesRoute(c.PageLimit, log))
	// Views and view sets (P15-04): the person's own views, the admin's sets
	// and one person's views; then every route is marked with its view
	// (views.go).
	all = append(all, viewsapi.Routes(viewsapi.Options{Install: c.Install, Log: log})...)
	all = append(all, adminapi.ViewRoutes(adminapi.Options{View: adminview.New(c.Install), Log: log})...)
	markViews(all)
	return all
}

// Handler returns the handler for everything under /api/, and for the pages
// of the Waymarks Keystone runs, under waymarksweb.Base.
func Handler(c Config) (http.Handler, error) {
	log := api.NewLog(c.Log)
	if c.notifier == nil {
		c.notifier = c.newNotifier(log) // notices on the phone (P22-04), before the runners that tell it
	}
	if c.money == nil {
		c.money = moneyapi.New(moneyapi.Options{Install: c.Install, Config: c.Money, Logf: log.Printf, Now: c.Clock}) // P30
	}
	if c.nightly == nil {
		c.nightly = nightly.New(c.Install, log, c.Clock, testtenant.IsTest) // P13-06
	}
	if c.brief == nil {
		c.brief = c.newBrief(log) // P22-09, after the notifier that tells of it
	}
	if c.jobs == nil {
		c.jobs = c.newJobs(log) // background tasks (P8-01), before the turn runner and its tools
	}
	if c.subagents == nil {
		c.subagents = c.newSubagents(log) // sub-agents (P8-02), before the turn runner and its tools
	}
	if c.research == nil {
		c.research = c.newResearch(log) // research mode (P8-04), after the sub-agents' runner and before the turn runner
	}
	if c.schedules == nil {
		c.schedules = c.newSchedules(log) // scheduled tasks (P8-03), after the task runner and before the turn runner and its tools
	}
	if c.runner == nil {
		c.runner = turn.NewRunner(c.turnOptions(log))
	}
	// A turn that was waiting when the server last stopped runs now.
	c.runner.Recover()
	// Incognito chats that were left, or idle too long, are deleted now and
	// from then on (P6-07).
	c.runner.SweepIncognito()
	// Page vectors that are missing or stale are made now and from then on
	// (P6-08).
	c.runner.SweepEmbeddings()
	// Last known positions older than each person's location.keep_for are
	// removed now and every location.sweep_every (P10-08).
	c.runner.SweepLocations()
	// Then a background task whose round the stop cut short goes on (P8-01).
	c.jobs.Bind(c.runner)
	c.bindBrief()
	c.jobs.Recover()
	// Then sub-agents a stop left unfinished are ended as interrupted, as
	// the turns that started them were (P8-02).
	c.subagents.Bind(c.runner)
	c.subagents.Recover()
	// Then a research task a stop left unfinished goes on from its stage,
	// with what its parts had (P8-04).
	c.research.Bind(c.runner)
	c.research.Recover()
	// Then the scheduler starts, and a run missed while the server was
	// stopped starts once (P8-03).
	c.schedules.Start(c.runner)
	// Then the wiki upkeep jobs keep their schedules and write their runs'
	// answers (P8-06).
	c.wiki = c.newWiki(log)
	c.wiki.Start(c.runner)
	// Then each person's own Waymarks is run, when the admin turned it on (P12-06).
	c.waymarks = c.keepWaymarks(log)
	// Then every person's limits are recorded now and every
	// operations.snapshot_every, for Operations' trends (P11-03).
	operations.Start(c.runner, c.Install, c.Operations, log, c.Clock)
	// Then each person's provider.tavily becomes their first own search
	// provider, and search providers out of the rotation are soft-tested
	// now and every web.test_tick (P7-06).
	web.StartSweep(c.runner, c.Install, c.Web, log.Printf)
	// Then each person's connected accounts are read when they are due
	// (P30).
	c.money.Start(c.runner)
	// Then everyone is backed up at night, once the admin set it up (P13-06).
	c.nightly.Start(c.runner)
	// Then each person's morning brief is written at its time (P22-09).
	c.brief.Start(c.runner)
	// And what is new in each person's mail and calendar is noted (P22-10).
	c.newSignals(log).Start(c.runner)
	c.newSorter(log).Start(c.runner)
	// And what was newly learned is compared with what was known (P22-06).
	c.newFacts(log).Start(c.runner)
	// And what went wrong is looked at while nobody waits (P27-01).
	c.runner.StartFixes()
	h, err := api.Handler(api.Options{
		Install:      c.Install,
		Log:          log,
		MaxBodyBytes: c.MaxBodyBytes,
		Heartbeat:    c.Heartbeat,
		SignIn:       c.SignIn, // P2-07: how often a session in use is noted
		Admin:        c.Admin,  // P15-01: the admin sessions' limits
		// P15-04: a route of a view the person lacks is refused (views.go).
		ViewOff: c.viewOff(),
	}, routes(c, log))
	if err != nil {
		return nil, err
	}
	return withWaymarksPages(h, c.instances()), nil
}

// OpenAPI returns the OpenAPI document for the routes Keystone serves. It
// needs no data folder, because the document describes the routes and
// calls none of them.
func OpenAPI() ([]byte, error) {
	c, err := Defaults()
	if err != nil {
		return nil, err
	}
	return api.Document(Routes(c), APIVersion)
}

// turnOptions is what the runner of chats and turns is made with.
func (c Config) turnOptions(log *api.Log) turn.Options {
	// The tool loop's lines (P7-01). They are added ahead of the line
	// below and change nothing in it: the options are made as before, and
	// then given the tools. An integrator may fold this into one literal.
	if !c.toolsPlaced {
		c.toolsPlaced = true
		o := c.turnOptions(log)
		// The admin's connectors are kept in data/admin/ (P7-10).
		c.Connectors.Install = c.Install
		// P7-11: the position for a weather call with no place (weather.go).
		c.Connectors.Weather.Locate = locateForWeather
		pool := connectors.NewPool(c.Connectors, log.Printf)
		o.Connectors = pool // the connectors' sessions (P7-04), closed with the runner
		// The ways back of what an agent does (P23-02).
		o.Undo = pool.Undo()
		if c.schedules != nil {
			maps.Copy(o.Undo, c.schedules.Undo())
		}
		o.Clock = c.Clock // a hook's hours (P26)
		if o.Tools = c.Tools; o.Tools == nil {
			o.Tools = c.toolsOrNone(log)
		}
		o.Gate = jobs.Gate // a background task's budget (P8-01)
		// Unattended work at the cap or its budget: a local model with a
		// notice, or a stop (P8-05).
		o.Moved = unattended.Moved
		o.ReplyRoom = unattended.ReplyRoom // a run's calls keep a room its budget can hold
		// Wiki upkeep jobs (P8-06): a job's tools in its runs' chats, only local
		// or trusted models for them, and no memory pass of them.
		o.Connectors = wikijobs.Connectors(o.Connectors)
		o.Gate = wikijobs.Gate(o.Gate)
		// A research task at its budget asks before a call is refused (decision 1007).
		o.Gate = research.BudgetGate(o.Gate)
		o.SkipMemory = wikijobs.SkipMemory
		// Sub-agents (P8-02): a sub-agent's chat has its own step limit, and no
		// memory pass reads it.
		if c.subagents != nil {
			o.MaxSteps = c.subagents.MaxSteps
			o.SkipMemory = c.subagents.SkipMemory(o.SkipMemory)
		}
		// Research mode (P8-04): no memory pass reads a research task's own chat.
		if c.research != nil {
			o.SkipMemory = c.research.SkipMemory(o.SkipMemory)
			o.ResearchChat = research.InResearch // P8-10: research's turns share the person's local slots
		}
		// Views (P15-04, views.go): the tools of a view a person does not
		// have are withheld from their turns, and a person without the
		// memory view has no memory pass.
		o.Withheld = c.withheld()
		o.SkipMemory = c.skipMemoryWithoutTheView(o.SkipMemory)
		o.AskedFor = askedFor        // a task's, a scheduled run's and a sub-agent's steps are reviewed by what they were asked (mandate.go)
		o.WritesTo = writesTo        // P23-03: who the person writes to, so a name of theirs names an address (mandate.go)
		o.Notify = c.notifier.Func() // P22-04: a card that waits and a reply that ended (notify.go)
		return o
	}
	return turn.Options{Install: c.Install, Log: log, Config: c.Turns, PageLimit: c.PageLimit, Adapters: c.Adapters}
}

// Open returns the handler as Handler does, and a function that stops the
// work the handler started and waits for it: the goroutines that run
// turns. A turn that is cut short this way is finished by the next start.
// A caller that removes the data folder afterwards, as a check does, calls
// it first.
func Open(c Config) (http.Handler, func(), error) {
	c.notifier = c.newNotifier(api.NewLog(c.Log)) // notices on the phone (P22-04): closed after the turn runner
	c.jobs = c.newJobs(api.NewLog(c.Log))         // background tasks (P8-01): closed with the turn runner

	// Sub-agents (P8-02): their supervisors are closed with the turn runner.
	c.subagents = c.newSubagents(api.NewLog(c.Log))
	c.research = c.newResearch(api.NewLog(c.Log))   // research mode (P8-04): closed with the turn runner
	c.schedules = c.newSchedules(api.NewLog(c.Log)) // scheduled tasks (P8-03): its tools go in the turn runner's registry
	c.runner = turn.NewRunner(c.turnOptions(api.NewLog(c.Log)))
	h, err := Handler(c)
	if err != nil {
		c.runner.Close()
		c.notifier.Close()
		return nil, nil, err
	}
	return h, func() { c.runner.Close(); c.notifier.Close() }, nil
}
