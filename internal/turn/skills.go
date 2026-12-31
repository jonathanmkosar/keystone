package turn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"keystone/internal/api"
	"keystone/internal/sandbox"
	"keystone/internal/seam"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/undo"
	"keystone/settings"
)

// Skills in a turn (phase 26, decision 1096). internal/skills keeps them.
// What is here is the turn's side: the paragraph that names them in a call
// that offers tools, load_skill and save_skill, the note that a turn loaded
// one, and the routes of the Skills screen. docs/architecture/skills.md is
// the whole of it.

// The two tools of skills.
const (
	ToolLoadSkill = "load_skill"
	ToolSaveSkill = "save_skill"
)

// The settings of skills, in settings/agents.json.
const (
	KeySkillsText         = "agents.skills_text"
	KeySkillsMost         = "agents.skills_most"
	KeySkillNameMax       = "agents.skill_name_max_chars"
	KeySkillWhenMax       = "agents.skill_when_max_chars"
	KeySkillInstructions  = "agents.skill_instructions_max_chars"
	KeySkillToolsWindow   = "agents.skill_tools_min_window"
	skillsReviewedAtATime = 5 // the most loaded skills a review is given
)

// asksEveryTime says a tool asks for each call, whatever the person's
// policy or their leave for a task: it writes words that later calls carry
// into every chat, so the person reads each one. Never is still theirs to
// set.
func asksEveryTime(name string) bool { return name == ToolSaveSkill || name == ToolSaveHook }

// skillLimits reads a person's limits. It is a function of its own, as the
// tools that need it are made before the runner is.
func skillLimits(ctx context.Context, s *tenant.Store) (skills.Limits, error) {
	var l skills.Limits
	for key, into := range map[string]*int{
		KeySkillsMost: &l.Most, KeySkillNameMax: &l.NameMaxChars, KeySkillWhenMax: &l.WhenMaxChars, KeySkillInstructions: &l.InstructionsMaxChars,
	} {
		n, err := wholeSetting(ctx, s, key)
		if err != nil {
			return l, err
		}
		*into = n
	}
	return l, l.Check()
}

func wholeSetting(ctx context.Context, s *tenant.Store, key string) (int, error) {
	reg, err := settings.Registry()
	if err != nil {
		return 0, err
	}
	v, err := tenantsettings.Get(ctx, s, reg, key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s is not a whole number", key)
	}
	return n, nil
}

// withSkills adds the paragraph that names the person's skills to the
// standing instructions of a call that offers load_skill. The list is by
// name, so it is the same in every call until the person changes it.
func (r *Runner) withSkills(ctx context.Context, s *tenant.Store, system string, offered []seam.Tool, on []skills.Skill) string {
	if len(on) == 0 || !offersTool(offered, ToolLoadSkill) {
		return system
	}
	var b strings.Builder
	b.WriteString(strings.TrimSpace(r.setting(ctx, s, KeySkillsText)))
	for _, k := range on {
		fmt.Fprintf(&b, "\n- %s: %s", k.Name, k.When)
	}
	return withRule(system, strings.TrimSpace(b.String()))
}

// skillsOn is the person's skills that are on. One that cannot be read
// stops no turn.
func (r *Runner) skillsOn(ctx context.Context, s *tenant.Store) []skills.Skill {
	all, err := skills.List(ctx, s)
	if err != nil {
		r.logf("turns: reading the skills of tenant %s, so none is offered: %v", s.TenantID(), err)
		return nil
	}
	var on []skills.Skill
	for _, k := range all {
		if k.On {
			on = append(on, k)
		}
	}
	return on
}

// skillTools leaves load_skill out of a call when no skill is on, and
// save_skill and save_hook out of a turn nobody watches, where no one would
// be there to answer their card, and out of a call to a model with a window
// so small that every tool's words cost it room to answer. The screens of
// both still keep them. Such a model is not offered run_code either (P25-01).
func (r *Runner) skillTools(ctx context.Context, s *tenant.Store, t row, window int, offered []seam.Tool, on []skills.Skill) []seam.Tool {
	roomy := window >= r.number(ctx, s, KeySkillToolsWindow)
	watched := roomy
	if watched && (offersTool(offered, ToolSaveSkill) || offersTool(offered, ToolSaveHook)) {
		var by string
		watched = s.DB().QueryRowContext(ctx, "SELECT sent_by FROM turns WHERE id = ?", t.ID).Scan(&by) == nil && by == sentByPerson
	}
	out := make([]seam.Tool, 0, len(offered))
	for _, d := range offered {
		if (d.Name == ToolLoadSkill && len(on) == 0) || (asksEveryTime(d.Name) && !watched) || (d.Name == sandbox.ToolName && !roomy) {
			continue
		}
		out = append(out, d)
	}
	return out
}

// noteSkill keeps that a call loaded a skill, for the inspector, the
// Skills screen and the review of a later step.
func (r *Runner) noteSkill(ctx context.Context, s *tenant.Store, t row, c tools.Call, res tools.Result) {
	if c.Name != ToolLoadSkill || res.Status != tools.StatusOK {
		return
	}
	var args struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(c.Input, &args) != nil {
		return
	}
	k, err := skills.Named(ctx, s, args.Name)
	if err == nil {
		err = skills.NoteLoad(ctx, s, k, t.ID, t.ChatID)
	}
	if err != nil {
		r.logf("turns: %s turn %s: noting that a skill was loaded: %v", t.requestID, t.ID, err)
	}
}

// saidInSkills is what the skills a chat loaded say, for the review of a
// step: the person wrote each, or approved it word for word on its card,
// so what one says to do is what they asked for when its work comes up.
func (r *Runner) saidInSkills(ctx context.Context, s *tenant.Store, t row) []string {
	loaded, err := skills.LoadedIn(ctx, s, t.ChatID, "")
	if err != nil {
		r.logf("turns: %s turn %s: reading the skills the chat loaded, so a review is not given them: %v", t.requestID, t.ID, err)
		return nil
	}
	if n := len(loaded); n > skillsReviewedAtATime {
		loaded = loaded[n-skillsReviewedAtATime:]
	}
	var out []string
	for _, l := range loaded {
		out = append(out, "My standing instructions for “"+l.Name+"”, which I approved:\n"+l.Instructions)
	}
	return out
}

// AddSkillTools adds load_skill, save_skill and save_hook to a registry.
func AddSkillTools(reg *tools.Registry) error {
	for _, tool := range []tools.Tool{loadSkillTool(), saveSkillTool(), saveHookTool()} {
		if err := reg.Add(tool); err != nil {
			return err
		}
	}
	return nil
}

func loadSkillTool() tools.Tool {
	return tools.Tool{
		Name:        ToolLoadSkill,
		Description: "Read one of the person's skills, before you start on the work it is for.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`),
		ReadOnly:    true, Inside: true,
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			var args struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(in.Args, &args) != nil || strings.TrimSpace(args.Name) == "" {
				return "", errors.New("give the name of a skill")
			}
			k, err := skills.Named(ctx, in.Store, args.Name)
			switch {
			case errors.Is(err, skills.ErrNotFound) || (err == nil && !k.On):
				return "", errors.New("there is no skill of that name")
			case err != nil:
				return "", errors.New("the skill could not be read")
			}
			return "The skill “" + k.Name + "”:\n\n" + k.Instructions, nil
		},
	}
}

func saveSkillTool() tools.Tool {
	type given struct {
		Name         string `json:"name"`
		When         string `json:"when"`
		Instructions string `json:"instructions"`
	}
	return tools.Tool{
		Name: ToolSaveSkill,
		// Every call carries these words, so they are few.
		Description: "Keep how a kind of work is done, to do it the same way next time. " +
			"Use it when the person asks you to remember how, corrects how you did work that will come again, or you did an errand as you did before. " +
			"Facts about the person are memory, not this. A name in use changes that skill: load it first. The person approves it.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"name":{"type":"string"},` +
			`"when":{"type":"string","description":"One line: what work it is for."},` +
			`"instructions":{"type":"string","description":"The steps, whole. No passwords."}},` +
			`"required":["name","when","instructions"]}`),
		Inside: true,
		Describe: func(input json.RawMessage) string {
			var a given
			json.Unmarshal(input, &a)
			if strings.TrimSpace(a.Name) == "" {
				return "Keep a skill."
			}
			return fmt.Sprintf("Keep the skill “%s”: %s", strings.TrimSpace(a.Name), strings.TrimSpace(a.When))
		},
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			var a given
			if json.Unmarshal(in.Args, &a) != nil {
				return "", errors.New("give name, when and instructions")
			}
			l, err := skillLimits(ctx, in.Store)
			if err != nil {
				return "", errors.New("the settings of skills do not read, so nothing was kept")
			}
			d := skills.Draft{Name: a.Name, When: a.When, Instructions: a.Instructions}
			old, err := skills.Named(ctx, in.Store, a.Name)
			did := "is changed"
			var k skills.Skill
			switch {
			case err == nil:
				k, err = skills.Change(ctx, in.Store, l, old.ID, d)
			case errors.Is(err, skills.ErrNotFound):
				did = "is kept"
				k, err = skills.Add(ctx, in.Store, l, d, skills.ByAgent)
			}
			if err != nil {
				return "", ownWords(err, skills.ErrInvalid, skills.ErrFull)
			}
			undo.Can(ctx, "Kept the skill “"+k.Name+"”", undoSkill, map[bool]string{true: "Puts the skill back as it was.", false: "Removes the skill."}[did == "is changed"],
				keptSkill{ID: k.ID, Changed: did == "is changed", At: k.Changed})
			return fmt.Sprintf("The skill “%s” %s. It is on the Skills screen, where the person can change it, switch it off or remove it.", k.Name, did), nil
		},
	}
}

// ownWords is an error a model may read: one of the kinds whose words are
// written for a person, or a plain failure.
func ownWords(err error, kinds ...error) error {
	for _, k := range kinds {
		if errors.Is(err, k) {
			return err
		}
	}
	return errors.New("it could not be saved. The reason is in the server's log")
}

// SkillsReply answers GET skills.
type SkillsReply struct {
	// Skills are the person's, by name.
	Skills []skills.Skill `json:"skills"`
	// Offers are those written from a job the person asked for more than
	// once, newest first. Each waits for their yes.
	Offers []skills.Offer `json:"offers"`
	Limits skills.Limits  `json:"limits"`
}

// SkillBody makes or changes a skill. A field that is absent is left as it
// is.
type SkillBody struct {
	Name         *string `json:"name,omitempty"`
	When         *string `json:"when,omitempty"`
	Instructions *string `json:"instructions,omitempty"`
	// Markdown is a whole SKILL.md, in place of the three.
	Markdown *string `json:"markdown,omitempty"`
	On       *bool   `json:"on,omitempty"`
	// Model is the registry name of the model its work is done on. Empty is
	// the chat's own.
	Model *string `json:"model,omitempty"`
}

func (b SkillBody) draft(d skills.Draft) (skills.Draft, error) {
	if b.Markdown != nil {
		return skills.FromMarkdown(*b.Markdown)
	}
	for from, into := range map[*string]*string{b.Name: &d.Name, b.When: &d.When, b.Instructions: &d.Instructions} {
		if from != nil {
			*into = *from
		}
	}
	return d, nil
}

// SkillRoutes returns the routes of the Skills screen, served by r.
func SkillRoutes(r *Runner) []api.Route {
	const list = api.Prefix + "skills"
	const one = list + "/{skill}"
	const offer = api.Prefix + "skill-offers/{offer}"
	return []api.Route{
		{
			Method: "GET", Path: list, Handle: r.listSkills, Reply: SkillsReply{},
			Summary: "The person's skills, by name: what each is for, its instructions, whether it is on, and how often it was used.",
		},
		{
			Method: "POST", Path: list, Handle: r.addSkill, Body: SkillBody{}, Reply: skills.Skill{},
			Summary: "Keep a new skill, on: name, when and instructions, or a whole SKILL.md as markdown, and the model its work is done on.",
		},
		{
			Method: "PATCH", Path: one, Handle: r.changeSkill, Body: SkillBody{}, Reply: skills.Skill{},
			Summary: "Change a skill's words or its model, or switch it on or off. The words it had are kept, and can be put back.",
		},
		{
			Method: "POST", Path: one + "/back", Handle: r.skillBack, Reply: skills.Skill{},
			Summary: "Put back the words a skill had before its last change. It takes no body.",
		},
		{
			Method: "DELETE", Path: one, Handle: r.removeSkill, Reply: DeletedReply{},
			Summary: "Remove a skill for good, with its earlier versions.",
		},
		{
			Method: "POST", Path: offer + "/save", Handle: r.saveOffer, Body: SkillBody{}, Reply: skills.Skill{},
			Summary: "Say yes to a skill written from a job you asked for more than once. A name, when or instructions given take the place of what was written.",
		},
		{
			Method: "POST", Path: offer + "/decline", Handle: r.declineOffer, Reply: DeletedReply{},
			Summary: "Say no to it. It takes no body, and the same job is not offered again.",
		},
	}
}

func (r *Runner) skillAnswer(w http.ResponseWriter, req *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, skills.ErrNotFound):
		api.Error(w, req, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, skills.ErrInvalid):
		api.Error(w, req, http.StatusBadRequest, "bad_skill", err.Error())
	case errors.Is(err, skills.ErrFull):
		api.Error(w, req, http.StatusConflict, "too_many", err.Error())
	case errors.Is(err, skills.ErrAnswered):
		api.Error(w, req, http.StatusConflict, "answered", err.Error())
	default:
		r.answer(w, req, c, err)
	}
}

func (r *Runner) listSkills(w http.ResponseWriter, req *http.Request, c api.Call) {
	all, err := skills.List(req.Context(), c.Store)
	var l skills.Limits
	if err == nil {
		l, err = skillLimits(req.Context(), c.Store)
	}
	var offers []skills.Offer
	if err == nil {
		offers, err = skills.Offers(req.Context(), c.Store, skills.OfferWaits)
	}
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, SkillsReply{Skills: all, Offers: offers, Limits: l})
}

func (r *Runner) addSkill(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body SkillBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	d, err := body.draft(skills.Draft{})
	var l skills.Limits
	if err == nil { // before anything is kept
		err = r.skillModelNamed(req.Context(), c.Store, body.Model, "")
	}
	if err == nil {
		l, err = skillLimits(req.Context(), c.Store)
	}
	var k skills.Skill
	if err == nil {
		k, err = skills.Add(req.Context(), c.Store, l, d, skills.ByPerson)
	}
	if err == nil && body.On != nil && !*body.On {
		k, err = skills.Switch(req.Context(), c.Store, k.ID, false)
	}
	if err == nil && body.Model != nil {
		k, err = skills.SetModel(req.Context(), c.Store, k.ID, *body.Model)
	}
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, k)
}

func (r *Runner) changeSkill(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx := req.Context()
	k, err := skills.Get(ctx, c.Store, req.PathValue("skill"))
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	var body SkillBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	if err = r.skillModelNamed(ctx, c.Store, body.Model, k.Model); err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	if body.Name != nil || body.When != nil || body.Instructions != nil || body.Markdown != nil {
		var d skills.Draft
		var l skills.Limits
		if d, err = body.draft(skills.Draft{Name: k.Name, When: k.When, Instructions: k.Instructions}); err == nil {
			l, err = skillLimits(ctx, c.Store)
		}
		if err == nil {
			k, err = skills.Change(ctx, c.Store, l, k.ID, d)
		}
	}
	if err == nil && body.On != nil {
		k, err = skills.Switch(ctx, c.Store, k.ID, *body.On)
	}
	if err == nil && body.Model != nil {
		k, err = skills.SetModel(ctx, c.Store, k.ID, *body.Model)
	}
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, k)
}

func (r *Runner) skillBack(w http.ResponseWriter, req *http.Request, c api.Call) {
	k, err := skills.Back(req.Context(), c.Store, req.PathValue("skill"))
	if err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, k)
}

func (r *Runner) removeSkill(w http.ResponseWriter, req *http.Request, c api.Call) {
	if err := skills.Remove(req.Context(), c.Store, req.PathValue("skill")); err != nil {
		r.skillAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, DeletedReply{Deleted: true})
}
