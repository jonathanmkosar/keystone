// Package views is the list of Keystone's views, the named sets an admin
// gives them in, and what one person has (P15-04).
//
// A view is a part of Keystone a person may or may not have: Projects,
// Scheduled, Memory, the Models and keys page of Settings. It is plain
// data: an id, a label, the view it sits under in a menu, its screens, the
// API routes that are its own, the tools that are its own, and whether it
// is always on. A view that is off is off: the door refuses its routes,
// the tool registry withholds its tools, and the screens leave it out
// (answer A3, assumed).
//
// Views are given by named view sets, kept for the install in
// keystone.json, with additions and removals for one person on top (answer
// A4, assumed): the tenant-admin settings views.set, views.add and
// views.remove. A person hides and reorders the views they have with their
// own settings, views.hidden and views.order, and cannot give themselves
// one. A person with no set chosen is on full, which is every view.
//
// The package imports the settings and the tenant package and nothing that
// holds a person's content, so the admin's view of a person may use it.
// docs/architecture/views.md is the whole of it.
package views

import (
	"slices"
	"strings"
)

// The kinds of tool that have no fixed list of names. A view names a kind
// to own every tool of it.
const (
	// KindLookup is a knowledge lookup: a search of the person's knowledge
	// store, or the read of one page or source of it.
	KindLookup = "lookup"
	// KindConnector is a tool of one of the person's connectors, the
	// built-in ones included.
	KindConnector = "connector"
)

// Rule says which API routes are a view's own: every route whose path is
// Path, or starts with Path and a slash, for the methods named. Path is
// written as the route list writes it, without the /api/v1/ in front, and
// with its {names}: chats/{id}/project.
type Rule struct {
	// Methods are the methods the rule covers. None means every method.
	Methods []string
	Path    string
}

// String is the rule as a person reads it: "GET /api/v1/usage".
func (r Rule) String() string {
	m := "any"
	if len(r.Methods) > 0 {
		m = strings.Join(r.Methods, ", ")
	}
	return m + " " + apiPrefix + r.Path
}

const apiPrefix = "/api/v1/"

// Covers reports whether the rule covers a route, given as the route list
// gives it: its method and its path with {names}.
func (r Rule) Covers(method, path string) bool {
	rest, ok := strings.CutPrefix(path, apiPrefix)
	if !ok || (rest != r.Path && !strings.HasPrefix(rest, r.Path+"/")) {
		return false
	}
	return len(r.Methods) == 0 || slices.Contains(r.Methods, method)
}

// View is one view.
type View struct {
	// ID names the view in a set and in a setting: lower-case letters and
	// dots.
	ID string
	// Label is what a menu calls it.
	Label string
	// Parent is the view whose menu this one is drawn in. Empty means the
	// side menu.
	Parent string
	// Screens are the paths of the web interface that are the view's own.
	// A path covers everything under it.
	Screens []string
	// Routes are the API routes that are the view's own. A route no view
	// owns is open to every person.
	Routes []Rule
	// Tools are the names of the tools that are the view's own, and
	// ToolKinds the kinds of tool. A tool no view owns is offered to every
	// person.
	Tools     []string
	ToolKinds []string
	// Always says the view cannot be taken away or hidden.
	Always bool
	// Note says in a line what the view is, for the admin's screens.
	Note string
}

var write = []string{"POST", "PUT", "PATCH", "DELETE"}

// list is every view, in the order a menu draws them when the person has
// not chosen one. Chats and Settings are always on: without them there is
// nothing to sign in to, and nowhere to sign out.
//
// A route is listed under the view whose screen it serves. A route a chat
// needs whoever the person is (the model picker's list of models, the
// tools an approval card names, whether the chat is incognito, which
// chats/{id}/memory answers and the page closes an incognito chat by) is
// left with the chat, and only the routes that change it are the view's.
var list = []View{
	{
		ID: "chat", Label: "Chats", Always: true,
		Screens: []string{"/", "/chats"},
		Note:    "Chats, their search and the new chat screen. Always on.",
	},
	{
		ID: "projects", Label: "Projects",
		Screens: []string{"/projects"},
		Routes:  []Rule{{Path: "projects"}, {Path: "chats/{id}/project"}},
		Note:    "Projects, their instructions and files, and which project a chat is in.",
	},
	{
		ID: "artifacts", Label: "Artifacts",
		Screens: []string{"/artifacts"},
		Routes:  []Rule{{Path: "artifacts"}, {Path: "chats/{id}/artifacts"}, {Path: "chats/{id}/visuals"}},
		Tools:   []string{"create_artifact", "update_artifact", "read_artifact"},
		Note:    "Artifacts a chat makes and keeps, and the tools that make them.",
	},
	{
		ID: "tasks", Label: "Agents",
		Screens: []string{"/agents"},
		Routes:  []Rule{{Path: "agents/subagents"}, {Path: "chats/{id}/tasks"}, {Path: "chats/{id}/subagents"}, {Path: "chats/{id}/research"}, {Path: "research"}},
		Tools:   []string{"start_background_task", "run_subagents", "propose_research"},
		Note:    "Background tasks, sub-agents and research, and the tools that start them.",
	},
	{
		ID: "scheduled", Label: "Scheduled",
		Screens: []string{"/scheduled"},
		Routes:  []Rule{{Path: "schedules"}, {Path: "wiki-jobs"}},
		Tools:   []string{"create_schedule", "list_schedules", "change_schedule"},
		Note:    "Scheduled tasks and the wiki upkeep jobs, and the tools that make and list them. Without it a person keeps their schedules, held.",
	},
	{
		ID: "skills", Label: "Skills",
		Screens: []string{"/skills"},
		Routes:  []Rule{{Path: "skills"}, {Path: "hooks"}},
		Tools:   []string{"load_skill", "save_skill", "save_hook"},
		Note:    "Skills and hooks, and the tools that load and write them. Without it a person's skills are not used, and their hooks still hold.",
	},
	{
		ID: "brief", Label: "Today",
		Screens: []string{"/brief"},
		Routes:  []Rule{{Path: "brief"}, {Path: "state"}},
		Note:    "The morning brief, and the person's goals and promises behind it. Without it no brief is written.",
	},
	{
		ID: "money", Label: "Money",
		Screens: []string{"/money"},
		Routes:  []Rule{{Path: "money"}},
		Tools:   []string{"read_money"},
		Note:    "The person's accounts, spending and budgets, and the tool that reads them. Without it their feeds are still read.",
	},
	{
		ID: "memory", Label: "Memory",
		Screens:   []string{"/memory"},
		Routes:    []Rule{{Path: "memory"}, {Path: "knowledge/embeddings"}, {Path: "waymarks"}},
		ToolKinds: []string{KindLookup},
		Note:      "What Keystone remembers, the knowledge store's lookups, and the memory pass.",
	},
	{
		ID: "connectors", Label: "Connectors in chats",
		Routes:    []Rule{{Methods: []string{"GET"}, Path: "connectors"}, {Path: "chats/{id}/connectors"}},
		ToolKinds: []string{KindConnector},
		Note:      "The connectors a chat may use, and their tools: the person's own and those the admin gives.",
	},
	{
		ID: "settings.general", Label: "Settings", Always: true,
		Screens: []string{"/settings"},
		Note:    "Settings: the profile, the look, and every setting that is the person's own. Always on.",
	},
	{
		ID: "settings.models", Label: "Models and keys", Parent: "settings.general",
		Screens: []string{"/settings/models"},
		Routes:  []Rule{{Methods: write, Path: "models"}, {Path: "secrets"}},
		Note:    "Adding, changing and removing models, and the keys they use.",
	},
	{
		ID: "settings.approvals", Label: "Approvals", Parent: "settings.general",
		Screens: []string{"/settings/approvals"},
		Routes:  []Rule{{Methods: write, Path: "tools"}},
		Note:    "The standing answer for each tool: ask, always or never.",
	},
	{
		ID: "settings.connectors", Label: "Connectors and web search", Parent: "settings.general",
		Screens: []string{"/settings/connectors", "/settings/web-search"},
		Routes:  []Rule{{Methods: write, Path: "connectors"}, {Path: "google"}, {Path: "web-search"}},
		Note:    "Adding and removing connectors, signing in to Google, and the person's own search providers.",
	},
	{
		ID: "usage", Label: "Usage", Parent: "settings.general",
		Screens: []string{"/settings/usage"},
		Routes:  []Rule{{Path: "usage"}},
		Note:    "What the person's model calls cost.",
	},
	{
		ID: "operations", Label: "Operations", Parent: "settings.general",
		Screens: []string{"/operations"},
		Routes:  []Rule{{Path: "operations"}},
		Note:    "The person's own jobs, storage, model health and traces.",
	},
}

// List returns every view, in the shipped order.
func List() []View {
	out := make([]View, len(list))
	for i, v := range list {
		v.Screens, v.Routes = slices.Clone(v.Screens), slices.Clone(v.Routes)
		v.Tools, v.ToolKinds = slices.Clone(v.Tools), slices.Clone(v.ToolKinds)
		out[i] = v
	}
	return out
}

// IDs returns every view's id, in the shipped order.
func IDs() []string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = v.ID
	}
	return out
}

// Get returns one view by id.
func Get(id string) (View, bool) {
	for _, v := range list {
		if v.ID == id {
			return v, true
		}
	}
	return View{}, false
}

// Known reports whether id names a view.
func Known(id string) bool {
	_, ok := Get(id)
	return ok
}

// always reports whether id names a view that is always on.
func always(id string) bool {
	v, ok := Get(id)
	return ok && v.Always
}

// OfRoute returns the id of the view a route is the own route of, or ""
// for a route no view owns. The route is given as the route list gives it:
// its method and its path with {names}.
func OfRoute(method, path string) string {
	for _, v := range list {
		for _, r := range v.Routes {
			if r.Covers(method, path) {
				return v.ID
			}
		}
	}
	return ""
}

// OfTool returns the id of the view a tool is the own tool of, or "" for a
// tool no view owns. kind is KindLookup or KindConnector for a tool of one
// of those kinds, and empty for a tool of the server's own registry.
func OfTool(name, kind string) string {
	for _, v := range list {
		if kind != "" && slices.Contains(v.ToolKinds, kind) {
			return v.ID
		}
		if kind == "" && slices.Contains(v.Tools, name) {
			return v.ID
		}
	}
	return ""
}

// OfScreen returns the id of the view a screen's path is under: the view
// with the longest screen path that covers it, or "" for a path no view
// names.
func OfScreen(path string) string {
	best, id := -1, ""
	for _, v := range list {
		for _, s := range v.Screens {
			covers := path == s || (s != "/" && strings.HasPrefix(path, s+"/"))
			if covers && len(s) > best {
				best, id = len(s), v.ID
			}
		}
	}
	return id
}

// Names reads a setting's list of names: separated by commas, with any
// space around each ignored, the empty ones left out and each kept once,
// in the order written.
func Names(text string) []string {
	var out []string
	for _, part := range strings.Split(text, ",") {
		if name := strings.TrimSpace(part); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// inOrder returns the ids of has in the shipped order.
func inOrder(has map[string]bool) []string {
	var out []string
	for _, v := range list {
		if has[v.ID] {
			out = append(out, v.ID)
		}
	}
	return out
}
