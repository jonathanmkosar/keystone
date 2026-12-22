package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/hooks"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
)

// Hooks in a turn (phase 26, decision 1097): the person's own checks around
// a tool call. internal/hooks keeps them and says which are about a call.
// What is here is where they are asked.
//
// A hook that stops a call is asked when its step is decided, before a
// review or a card, so nobody is asked about a call that would not run; and
// again just before the call runs, since a card may have waited past the
// hour a hook starts. It only ever turns a call that would run or ask into
// one that does not: nothing here gives an approval, and a call the rules
// refuse is refused whatever a hook says. docs/architecture/hooks.md is the
// whole of it.

// ToolSaveHook is the tool the agent writes a hook with.
const ToolSaveHook = "save_hook"

// The settings of hooks, in settings/agents.json.
const (
	KeyHooksMost   = "agents.hooks_most"
	KeyHookSayMax  = "agents.hook_say_max_chars"
	keyPersonsZone = "agents.time_zone"
)

// textHooksUnread is what a model reads when the person's hooks could not
// be read: a check that breaks stops the call it was to check.
const textHooksUnread = "This tool was not run: the person's hooks could not be read, so nothing could say whether one stops it. Tell the person."

func hookStopped(h hooks.Hook) string {
	text := "This tool was not run: the person's own hook “" + h.Name + "” stops it."
	if h.Say != "" {
		text += " It says: " + h.Say
	}
	return text + " Do not look for a way around it. Tell the person what it stopped."
}

// personsNow is the time in the person's own time zone.
func (r *Runner) personsNow(ctx context.Context, s *tenant.Store) time.Time {
	now := time.Now()
	if r.o.Clock != nil {
		now = r.o.Clock()
	}
	if name := r.setting(ctx, s, keyPersonsZone); name != "" {
		if z, err := time.LoadLocation(name); err == nil {
			return now.In(z)
		}
	}
	return now.In(time.Local)
}

// hookBefore asks the person's hooks about a call that has not run. stop is
// what the model reads when one of them stops it, and notes what the others
// add to its result.
func (r *Runner) hookBefore(ctx context.Context, s *tenant.Store, t row, id, name string, input json.RawMessage) (stop string, notes []string) {
	on, err := hooks.On(ctx, s)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil // the turn was stopped: the call does not run, and is not said to be a hook's
		}
		r.logf("turns: %s turn %s: reading the person's hooks, so a call to %s is not run: %v", t.requestID, t.ID, name, err)
		return textHooksUnread, nil
	}
	if len(on) == 0 {
		return "", nil
	}
	call := hooks.Call{Tool: name, Input: inputOf(input), At: r.personsNow(ctx, s)}
	for _, h := range on {
		if h.Does == hooks.Stop && h.Matches(hooks.Before, call) {
			r.noteHook(s, t, h, id, name)
			return hookStopped(h), nil
		}
	}
	for _, h := range on {
		if h.Does == hooks.Note && h.Matches(hooks.Before, call) {
			r.noteHook(s, t, h, id, name)
			notes = append(notes, hookNote(h))
		}
	}
	return "", notes
}

// hookStops is hookBefore for a step that is being decided: it only says
// whether a hook stops the call.
func (r *Runner) hookStops(ctx context.Context, s *tenant.Store, t row, c seam.Block) string {
	on, err := hooks.On(ctx, s)
	if err != nil {
		return "" // asked again just before it runs, where it does not run
	}
	call := hooks.Call{Tool: c.Name, Input: inputOf(c.Input), At: r.personsNow(ctx, s)}
	for _, h := range on {
		if h.Does == hooks.Stop && h.Matches(hooks.Before, call) {
			r.noteHook(s, t, h, c.ID, c.Name)
			return hookStopped(h)
		}
	}
	return ""
}

// hookAfter adds what the hooks after a call say to its result.
func (r *Runner) hookAfter(ctx context.Context, s *tenant.Store, t row, c tools.Call, res *tools.Result, notes []string) {
	if on, err := hooks.On(ctx, s); err != nil {
		r.logf("turns: %s turn %s: reading the person's hooks after a call to %s: %v", t.requestID, t.ID, c.Name, err)
	} else if len(on) > 0 {
		call := hooks.Call{Tool: c.Name, Input: inputOf(c.Input), Result: seam.Text(seam.Message{Blocks: res.Block.Content}), At: r.personsNow(ctx, s)}
		for _, h := range on {
			if h.Matches(hooks.After, call) {
				r.noteHook(s, t, h, c.ID, c.Name)
				notes = append(notes, hookNote(h))
			}
		}
	}
	if len(notes) == 0 {
		return
	}
	// The result's own words are left as they are; the notes stand after
	// them, in a block of their own that says whose they are.
	res.Block.Content = append(append([]seam.Block(nil), res.Block.Content...), seam.Block{Type: seam.BlockText, Text: strings.Join(notes, "\n")})
}

func hookNote(h hooks.Hook) string {
	return "The person's own hook “" + h.Name + "” says: " + h.Say
}

func (r *Runner) noteHook(s *tenant.Store, t row, h hooks.Hook, callID, tool string) {
	if err := hooks.Noted(context.Background(), s, h, tool, t.ID, t.ChatID, callID); err != nil {
		r.logf("turns: %s turn %s: noting what the hook %s did: %v", t.requestID, t.ID, h.ID, err)
	}
}

func hookLimits(ctx context.Context, s *tenant.Store) (hooks.Limits, error) {
	var l hooks.Limits
	for key, into := range map[string]*int{KeyHooksMost: &l.Most, KeyHookSayMax: &l.SayMaxChars} {
		n, err := wholeSetting(ctx, s, key)
		if err != nil {
			return l, err
		}
		*into = n
	}
	return l, nil
}

func saveHookTool() tools.Tool {
	return tools.Tool{
		Name: ToolSaveHook,
		Description: "Keep a hook: the person's own check on your tool calls, which holds in every chat from then on. " +
			"Use it only when the person asks for a standing rule about what you may do, such as never sending mail to an address after nine in the evening, or being reminded of something each time you use a tool. " +
			"A hook can stop a call or add a note to it, and never allows one. A name that is already a hook's changes that hook. The person reads it and approves it before it is kept.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"name":{"type":"string","description":"A short name, as No work mail at night."},` +
			`"moment":{"type":"string","enum":["before","after"],"description":"before the tool runs, or after. Only before can stop it."},` +
			`"tool":{"type":"string","description":"The tool's name as you call it, or a pattern: gmail_* is every Gmail tool, * is every tool."},` +
			`"words":{"type":"array","items":{"type":"string"},"description":"It is about a call that holds one of these words or phrases. Leave out for any call."},` +
			`"from":{"type":"string","description":"The time of day it starts, as 21:00. Leave out with to for any time."},` +
			`"to":{"type":"string","description":"The time of day it ends, as 07:00."},` +
			`"does":{"type":"string","enum":["stop","note"]},` +
			`"say":{"type":"string","description":"The note, or why it stops the call, in a sentence."}},"required":["name","moment","tool","does"]}`),
		Inside: true,
		Describe: func(input json.RawMessage) string {
			var rule hooks.Rule
			if json.Unmarshal(input, &rule) != nil || rule.Name == "" {
				return "Keep a hook."
			}
			return fmt.Sprintf("Keep the hook “%s”. %s", strings.TrimSpace(rule.Name), rule.Sentence())
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			var rule hooks.Rule
			if json.Unmarshal(in.Args, &rule) != nil {
				return "", errors.New("the input does not read: give name, moment, tool and does")
			}
			l, err := hookLimits(ctx, in.Store)
			if err != nil {
				return "", errors.New("the settings of hooks do not read, so nothing was kept")
			}
			old, err := hooks.Named(ctx, in.Store, rule.Name)
			var h hooks.Hook
			switch {
			case err == nil:
				h, err = hooks.Change(ctx, in.Store, l, old.ID, rule)
			case errors.Is(err, hooks.ErrNotFound):
				h, err = hooks.Add(ctx, in.Store, l, rule, hooks.ByAgent)
			}
			if err != nil {
				return "", ownWords(err, hooks.ErrInvalid, hooks.ErrFull)
			}
			return fmt.Sprintf("The hook “%s” is on. %s It is in Settings, Hooks, where the person can change it, switch it off or remove it.", h.Name, h.Sentence()), nil
		},
	}
}

// HookView is a hook with what it does in a sentence.
type HookView struct {
	hooks.Hook
	// Says is what it does, in a sentence for a person.
	Says string `json:"says"`
}

func hookView(h hooks.Hook) HookView { return HookView{Hook: h, Says: h.Sentence()} }

// HooksReply answers GET hooks.
type HooksReply struct {
	// Hooks are the person's, by name.
	Hooks  []HookView   `json:"hooks"`
	Limits hooks.Limits `json:"limits"`
}

// HookBody makes or changes a hook. A field that is absent is left as it
// is, or for a new hook is the plainest: before, any tool, stop.
type HookBody struct {
	Name   *string   `json:"name,omitempty"`
	Moment *string   `json:"moment,omitempty"`
	Tool   *string   `json:"tool,omitempty"`
	Words  *[]string `json:"words,omitempty"`
	From   *string   `json:"from,omitempty"`
	To     *string   `json:"to,omitempty"`
	Does   *string   `json:"does,omitempty"`
	Say    *string   `json:"say,omitempty"`
	On     *bool     `json:"on,omitempty"`
}

// onto is a rule with the body's fields in place of its own, and whether
// there were any.
func (b HookBody) onto(rule hooks.Rule) (hooks.Rule, bool) {
	changed := false
	for _, x := range []struct{ from, into *string }{
		{b.Name, &rule.Name}, {b.Moment, &rule.Moment}, {b.Tool, &rule.Tool}, {b.From, &rule.From}, {b.To, &rule.To}, {b.Does, &rule.Does}, {b.Say, &rule.Say},
	} {
		if x.from != nil {
			*x.into, changed = *x.from, true
		}
	}
	if b.Words != nil {
		rule.Words, changed = *b.Words, true
	}
	return rule, changed
}

// HookRoutes returns the routes of the Hooks screen, served by r.
func HookRoutes(r *Runner) []api.Route {
	const list = api.Prefix + "hooks"
	const one = list + "/{hook}"
	return []api.Route{
		{
			Method: "GET", Path: list, Handle: r.listHooks, Reply: HooksReply{},
			Summary: "The person's hooks, by name: their own checks around a tool call, what each does in a sentence, whether it is on, and what it did last.",
		},
		{
			Method: "POST", Path: list, Handle: r.addHook, Body: HookBody{}, Reply: HookView{},
			Summary: "Keep a new hook, on. Before a call it can stop it or add a note; after one it can add a note. It never allows a call.",
		},
		{
			Method: "PATCH", Path: one, Handle: r.changeHook, Body: HookBody{}, Reply: HookView{},
			Summary: "Change a hook, or switch it on or off.",
		},
		{
			Method: "DELETE", Path: one, Handle: r.removeHook, Reply: DeletedReply{},
			Summary: "Remove a hook for good.",
		},
	}
}

func (r *Runner) hookAnswer(w http.ResponseWriter, req *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, hooks.ErrNotFound):
		api.Error(w, req, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, hooks.ErrInvalid):
		api.Error(w, req, http.StatusBadRequest, "bad_hook", err.Error())
	case errors.Is(err, hooks.ErrFull):
		api.Error(w, req, http.StatusConflict, "too_many", err.Error())
	default:
		r.answer(w, req, c, err)
	}
}

func (r *Runner) listHooks(w http.ResponseWriter, req *http.Request, c api.Call) {
	all, err := hooks.List(req.Context(), c.Store)
	var l hooks.Limits
	if err == nil {
		l, err = hookLimits(req.Context(), c.Store)
	}
	if err != nil {
		r.hookAnswer(w, req, c, err)
		return
	}
	reply := HooksReply{Hooks: []HookView{}, Limits: l}
	for _, h := range all {
		reply.Hooks = append(reply.Hooks, hookView(h))
	}
	api.WriteJSON(w, http.StatusOK, reply)
}

func (r *Runner) addHook(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body HookBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	rule, _ := body.onto(hooks.Rule{Moment: hooks.Before, Tool: "*", Does: hooks.Stop})
	l, err := hookLimits(req.Context(), c.Store)
	var h hooks.Hook
	if err == nil {
		h, err = hooks.Add(req.Context(), c.Store, l, rule, hooks.ByPerson)
	}
	if err == nil && body.On != nil && !*body.On {
		h, err = hooks.Switch(req.Context(), c.Store, h.ID, false)
	}
	if err != nil {
		r.hookAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, hookView(h))
}

func (r *Runner) changeHook(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx := req.Context()
	h, err := hooks.Get(ctx, c.Store, req.PathValue("hook"))
	if err != nil {
		r.hookAnswer(w, req, c, err)
		return
	}
	var body HookBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	if rule, changed := body.onto(h.Rule); changed {
		var l hooks.Limits
		if l, err = hookLimits(ctx, c.Store); err == nil {
			h, err = hooks.Change(ctx, c.Store, l, h.ID, rule)
		}
	}
	if err == nil && body.On != nil {
		h, err = hooks.Switch(ctx, c.Store, h.ID, *body.On)
	}
	if err != nil {
		r.hookAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, hookView(h))
}

func (r *Runner) removeHook(w http.ResponseWriter, req *http.Request, c api.Call) {
	if err := hooks.Remove(req.Context(), c.Store, req.PathValue("hook")); err != nil {
		r.hookAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, DeletedReply{Deleted: true})
}
