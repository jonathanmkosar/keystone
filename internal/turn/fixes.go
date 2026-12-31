package turn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/fixes"
	"keystone/internal/knowledge/memory"
	"keystone/internal/problems"
	"keystone/internal/routing"
	"keystone/internal/sandbox"
	"keystone/internal/seam"
	"keystone/internal/skills"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/unattended"
	"keystone/internal/undo"
	"keystone/settings"
)

// The turn's side of internal/fixes (P27-01, decision 1122): what is noticed,
// the look at it, and what a yes does. A look's model calls go through Aside,
// so only to a model that is local or trusted.

// The settings of it.
const (
	KeyFixes          = "fixes.on"
	KeyFixesEvery     = "fixes.every"
	KeyFixesRest      = "fixes.rest"
	KeyFixesToolFails = "fixes.tool_fails"
	KeyFixesPrompt    = "fixes.prompt"
	KeyFixesSettings  = "fixes.settings"
	KeyFixesMaxOutput = "fixes.max_output"
	KeyFixesTimeout   = "fixes.model_timeout"
)

const (
	undoFact     = "fact_corrected"
	fixesProblem = "fixes"
	fixesShown   = 100
	fixTries     = 3  // looks that fail before a thing is left
	fixesARound  = 3  // things looked at in one round for a person
	fixFacts     = 20 // facts of the person's memory one look is given
	fixSaid      = 12 // of their messages
	fixMaxText   = 6000
)

const (
	notLooked    = "No private model could look at this. It needs one that is local or trusted."
	nothingHeld  = "It looks like how the work is done, and no change I tried held up."
	nothingToFix = "I found nothing to change."
)

// notice puts a thing on the person's list, unless they switched it off or
// the chat is incognito.
func (r *Runner) notice(ctx context.Context, s *tenant.Store, n fixes.Noticed) bool {
	ctx = context.WithoutCancel(ctx)
	if r.setting(ctx, s, KeyFixes) != "true" {
		return false
	}
	if hidden, err := memory.Incognito(ctx, s, n.ChatID); err != nil || hidden {
		return false
	}
	if err := fixes.Notice(ctx, s, n, time.Now()); err != nil {
		r.logf("turns: turn %s: noting what went wrong: %v", n.TurnID, err)
		return false
	}
	return true
}

// noticeTool counts a call that failed, and forgets a tool's failures once it
// works. A call that was refused or stopped is neither.
func (r *Runner) noticeTool(ctx context.Context, s *tenant.Store, t row, c tools.Call, res tools.Result) {
	if c.Name == sandbox.ToolName {
		return // code that fails is the model's own mistake, and it reads why (P25-01)
	}
	switch res.Status {
	case tools.StatusOK:
		if err := fixes.Worked(context.WithoutCancel(ctx), s, c.Name); err != nil {
			r.logf("turns: %s turn %s: noting that %s works: %v", t.requestID, t.ID, c.Name, err)
		}
	case tools.StatusError:
		r.notice(ctx, s, fixes.Noticed{Key: fixes.ToolKey(c.Name), How: fixes.Tool, ChatID: t.ChatID, TurnID: t.ID, Tool: c.Name,
			What: toolSaid(c.Name) + " keeps failing."})
	}
}

// toolSaid is a tool's name as a person reads it.
func toolSaid(name string) string {
	name = strings.ReplaceAll(name, "_", " ")
	if name == "" {
		return "A tool"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// StartFixes looks, every fixes.every, at what waits for each person. The
// server calls it once, when it starts.
func (r *Runner) StartFixes() {
	if r.o.Install == nil || r.setup() != nil {
		return
	}
	every := 10 * time.Minute
	if st, ok := settings.Lookup(r.reg, KeyFixesEvery); ok {
		if d, err := time.ParseDuration(settings.DefaultFor(st)); err == nil && d > 0 {
			every = max(d, 10*time.Second)
		} else {
			return // zero: only when a person asks
		}
	}
	r.Go(func(ctx context.Context) {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			r.o.Install.Each(ctx, tenant.Walk{What: "fixes", Held: unattended.Paused, Logf: r.o.Log.Printf}, func(ctx context.Context, t tenant.Tenant, s *tenant.Store) error {
				return errors.Join(r.fixRound(ctx, s, time.Now()), r.offerRound(ctx, s, time.Now()))
			})
		}
	})
}

// fixRound looks at what rested, for one person, while nobody waits for a
// reply; then tries the cases of skills that changed.
func (r *Runner) fixRound(ctx context.Context, s *tenant.Store, now time.Time) error {
	if r.setting(ctx, s, KeyFixes) != "true" {
		return nil
	}
	rest, err := time.ParseDuration(r.setting(ctx, s, KeyFixesRest))
	if err != nil {
		return fmt.Errorf("%s: %w", KeyFixesRest, err)
	}
	list, err := fixes.Waiting(ctx, s, now.Add(-rest), r.toolFails(ctx, s), fixesARound)
	if err != nil {
		return err
	}
	for _, th := range list {
		if r.Busy() || ctx.Err() != nil {
			return ctx.Err()
		}
		if err := r.look(ctx, s, th); err != nil {
			return err
		}
	}
	if r.Busy() {
		return nil
	}
	return r.runCases(ctx, s, false)
}

func (r *Runner) toolFails(ctx context.Context, s *tenant.Store) int {
	return max(1, r.number(ctx, s, KeyFixesToolFails))
}

// askFix makes one of a look's calls.
func (r *Runner) askFix(ctx context.Context, s *tenant.Store, req seam.Request) (seam.Message, error) {
	return r.askPrivate(ctx, s, "fixes", req)
}

// askPrivate asks a model that is local or trusted. actor is what the audit
// log says asked.
func (r *Runner) askPrivate(ctx context.Context, s *tenant.Store, actor string, req seam.Request) (seam.Message, error) {
	d, err := time.ParseDuration(r.setting(ctx, s, KeyFixesTimeout))
	if err != nil || d <= 0 {
		d = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	if r.fixesAsk != nil { // a test's
		return r.fixesAsk(ctx, req)
	}
	resp, _, err := r.Aside(ctx, s, actor, routing.KindMemory, req)
	return resp.Message, err
}

// look finds where the fault of one thing was, and what would stop it. What
// it found is kept, and an error is one of the store's.
func (r *Runner) look(ctx context.Context, s *tenant.Store, th fixes.Thing) error {
	r.fixing.Lock() // one at a time: it is work nobody waits for
	defer r.fixing.Unlock()
	th, err := fixes.Get(ctx, s, th.ID)
	if errors.Is(err, fixes.ErrNotFound) || (err == nil && th.State != fixes.New) {
		return nil
	}
	if err != nil {
		return err
	}
	if th.How == fixes.Tool { // code can say
		state, cause, says, fix := r.toolFault(th)
		return fixes.Found(ctx, s, th, state, cause, says, fix)
	}
	seen, skillsNow, err := r.seen(ctx, s, th)
	if err != nil {
		r.logf("turns: looking at %s: %v", th.ID, err)
		return fixes.Tried(ctx, s, th, fixTries, notLooked)
	}
	req, err := fixes.Request(r.setting(ctx, s, KeyFixesPrompt), r.number(ctx, s, KeyFixesMaxOutput), seen)
	if err != nil {
		return err
	}
	var a fixes.Answer
	msg, err := r.askFix(ctx, s, req)
	if err == nil {
		a, err = fixes.Read(seam.Text(msg))
	}
	if ctx.Err() != nil {
		return ctx.Err() // Keystone is closing: it is looked at again
	}
	if err != nil {
		r.logf("turns: looking at %s: %v", th.ID, err)
		return fixes.Tried(ctx, s, th, fixTries, notLooked)
	}
	state, cause, says, fix, err := r.weigh(ctx, s, th, seen, skillsNow, a)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		r.logf("turns: trying a fix of %s: %v", th.ID, err)
		return fixes.Tried(ctx, s, th, fixTries, notLooked)
	}
	if err := fixes.Found(ctx, s, th, state, cause, says, fix); err != nil {
		return err
	}
	return r.fixesWait(ctx, s)
}

// toolFault says whose fault a tool's failures are: outside for one that
// reaches out of Keystone, and Keystone's own for one that does not.
func (r *Runner) toolFault(th fixes.Thing) (state, cause, says string, fix fixes.Fix) {
	if tool, ok := r.o.Tools.Get(th.Tool); ok && tool.Inside {
		return fixes.Looked, fixes.Bug, fmt.Sprintf("%s failed %d times. That is Keystone's own fault.", toolSaid(th.Tool), th.Times),
			fixes.Fix{WriteUp: fixes.WriteUp(th.How, th.Tool, "", th.Times, buildName())}
	}
	return fixes.Looked, fixes.Outside, fmt.Sprintf("%s failed %d times. The fault is outside Keystone: see that its connector is signed in.", toolSaid(th.Tool), th.Times), fixes.Fix{}
}

// seen gathers what a look is given, and the skills as they are now.
func (r *Runner) seen(ctx context.Context, s *tenant.Store, th fixes.Thing) (fixes.Seen, []skills.Skill, error) {
	seen := fixes.Seen{Noticed: th.What, Note: th.Note, Tool: th.Tool, Input: th.Input}
	t, err := getTurn(ctx, s, th.ChatID, th.TurnID)
	if err != nil {
		return seen, nil, err
	}
	if seen.Said, err = personWroteIn(ctx, s, th.ChatID, ""); err != nil {
		return seen, nil, err
	}
	if n := len(seen.Said); n > fixSaid {
		seen.Said = seen.Said[n-fixSaid:]
	}
	x, err := r.exchange(s, t)
	if err != nil {
		return seen, nil, err
	}
	seen.Reply = cutTo(x.Reply, fixMaxText)
	loaded, err := skills.LoadedIn(ctx, s, th.ChatID, th.TurnID)
	if err != nil {
		return seen, nil, err
	}
	var now []skills.Skill
	for _, l := range loaded {
		if k, err := skills.Named(ctx, s, l.Name); err == nil {
			now = append(now, k)
			seen.Skills = append(seen.Skills, wordsOf(k))
		}
	}
	passes, _, err := memory.Remembered(ctx, s, 0)
	if err != nil {
		return seen, nil, err
	}
	var facts []fixes.Known
	for _, p := range passes {
		for _, f := range p.Facts {
			facts = append(facts, fixes.Known{SourceID: p.SourceID, Text: f})
		}
	}
	seen.Facts = fixes.Bearing(facts, append(slices.Clone(seen.Said), th.Note, seen.Reply), fixFacts)
	list := r.setting(ctx, s, KeyFixesSettings)
	for _, key := range strings.Fields(list) {
		if st, ok := settings.Lookup(r.reg, key); ok && fixes.MayPropose(key, list) && tenantsettings.MayChange(st, tenantsettings.Person) == nil {
			seen.Settings = append(seen.Settings, fixes.Choice{Key: key, Title: st.Title, Summary: st.Summary, Value: r.setting(ctx, s, key), Options: st.Options})
		}
	}
	return seen, now, nil
}

func cutTo(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "…"
	}
	return s
}

func wordsOf(k skills.Skill) fixes.Words {
	return fixes.Words{Name: k.Name, When: k.When, Instructions: k.Instructions}
}

// weigh holds a look's answer to what can be checked, and says what comes of
// it. An error is a call that failed.
func (r *Runner) weigh(ctx context.Context, s *tenant.Store, th fixes.Thing, seen fixes.Seen, now []skills.Skill, a fixes.Answer) (state, cause, says string, fix fixes.Fix, err error) {
	none := func(why string) (string, string, string, fixes.Fix, error) {
		return fixes.Looked, fixes.None, why, fixes.Fix{}, nil
	}
	switch a.Cause {
	case fixes.Outside:
		return fixes.Looked, a.Cause, a.Says, fix, nil
	case fixes.Bug:
		fix.WriteUp = fixes.WriteUp(th.How, th.Tool, "", th.Times, buildName())
		return fixes.Looked, a.Cause, a.Says, fix, nil
	case fixes.Memory:
		if a.Fact == nil {
			return none(nothingToFix)
		}
		was, is := strings.Join(strings.Fields(a.Fact.Was), " "), strings.Join(strings.Fields(a.Fact.Is), " ")
		at := slices.IndexFunc(seen.Facts, func(k fixes.Known) bool { return k.Text == was })
		if at < 0 || is == "" || is == was {
			return none(nothingToFix)
		}
		fix.Fact = &fixes.FactFix{SourceID: seen.Facts[at].SourceID, Was: was, Is: is}
		if !fixes.FromPerson(was, is, append(slices.Clone(seen.Said), th.Note)) {
			return fixes.Proposed, a.Cause, a.Says, fix, nil // not in their own words: they are asked
		}
		if err := r.correct(ctx, s, th, fix); err != nil {
			r.logf("turns: correcting a fact for %s: %v", th.ID, err)
			return fixes.Proposed, a.Cause, a.Says, fix, nil
		}
		return fixes.Fixed, a.Cause, "I had it wrong, and corrected what I remember.", fix, nil
	case fixes.Setting:
		if a.Setting == nil {
			return none(nothingToFix)
		}
		key, value := strings.TrimSpace(a.Setting.Key), strings.TrimSpace(fmt.Sprint(a.Setting.Value))
		st, ok := settings.Lookup(r.reg, key)
		was := r.setting(ctx, s, key)
		if !ok || !fixes.MayPropose(key, r.setting(ctx, s, KeyFixesSettings)) || settings.CheckValue(st, value) != nil || value == was {
			return none(nothingToFix)
		}
		fix.Setting = &fixes.SettingFix{Key: key, Title: st.Title, Value: value, Was: was}
		return fixes.Proposed, a.Cause, a.Says, fix, nil
	case fixes.Skill:
		return r.weighSkill(ctx, s, th, seen, now, a)
	}
	return none(a.Says)
}

// weighSkill tries a skill's new words before they are shown: the person's
// request goes wrong without them and comes right with them, and every case
// the skill has still passes.
func (r *Runner) weighSkill(ctx context.Context, s *tenant.Store, th fixes.Thing, seen fixes.Seen, now []skills.Skill, a fixes.Answer) (state, cause, says string, fix fixes.Fix, err error) {
	held := func() (string, string, string, fixes.Fix, error) {
		return fixes.Looked, fixes.None, nothingHeld, fixes.Fix{}, nil
	}
	fail := func(err error) (string, string, string, fixes.Fix, error) { return "", "", "", fixes.Fix{}, err }
	must, said := a.Check.Clean(), r.asked(ctx, s, th)
	if a.Skill == nil || must == nil || said == "" {
		return held()
	}
	for _, name := range []string{must.Calls, must.NeverCalls} {
		if _, ok := r.o.Tools.Get(name); name != "" && !ok {
			return held() // it names a tool there is not
		}
	}
	l, err := skillLimits(ctx, s)
	if err != nil {
		return fail(err)
	}
	d, err := skills.Clean(skills.Draft{Name: a.Skill.Name, When: a.Skill.When, Instructions: a.Skill.Instructions}, l)
	if err != nil {
		return held()
	}
	// The skill the reply worked by is changed, and one it did not load is
	// not: a name the look made up may be that of another.
	if at := slices.IndexFunc(now, func(k skills.Skill) bool { return strings.EqualFold(k.Name, d.Name) }); at >= 0 {
		was := wordsOf(now[at])
		fix.SkillWas, d.Name = &was, was.Name
	} else if _, err := skills.Named(ctx, s, d.Name); err == nil {
		return held()
	} else if !errors.Is(err, skills.ErrNotFound) {
		return fail(err)
	}
	fix.Skill, fix.Said, fix.Must = &fixes.Words{Name: d.Name, When: d.When, Instructions: d.Instructions}, said, must
	fix.Checks = must.Words()
	if fix.SkillWas != nil && *fix.SkillWas == *fix.Skill {
		return held()
	}
	before, err := r.try(ctx, s, said, fix.SkillWas, *must)
	if err != nil {
		return fail(err)
	}
	if before {
		return held() // the check does not see what went wrong
	}
	after, err := r.try(ctx, s, said, fix.Skill, *must)
	if err != nil {
		return fail(err)
	}
	if !after {
		return held()
	}
	if fix.SkillWas != nil {
		cases, err := fixes.Cases(ctx, s, d.Name)
		if err != nil {
			return fail(err)
		}
		for _, k := range cases {
			if !k.OK {
				continue
			}
			ok, err := r.try(ctx, s, k.Said, fix.Skill, k.Must)
			if err != nil {
				return fail(err)
			}
			if !ok {
				return held() // it would undo an earlier fix
			}
		}
	}
	return fixes.Proposed, fixes.Skill, a.Says, fix, nil
}

// asked is what the person asked for in the reply a thing is about. Where
// they wrote nothing in it, as in a scheduled run, there is nothing to try.
func (r *Runner) asked(ctx context.Context, s *tenant.Store, th fixes.Thing) string {
	t, err := getTurn(ctx, s, th.ChatID, th.TurnID)
	if err != nil {
		return ""
	}
	x, err := r.exchange(s, t)
	if err != nil {
		return ""
	}
	return cutTo(strings.TrimSpace(x.Person), fixMaxText)
}

// try makes one call as the check asks and judges the answer. No tool it
// calls is run.
func (r *Runner) try(ctx context.Context, s *tenant.Store, said string, skill *fixes.Words, must fixes.Must) (bool, error) {
	var offered []seam.Tool
	if must.Tools() {
		offered = r.o.Tools.Definitions()
	}
	msg, err := r.askFix(ctx, s, fixes.Try(said, skill, offered, r.number(ctx, s, KeyFixesMaxOutput)))
	return err == nil && must.Holds(msg), err
}

func (r *Runner) correct(ctx context.Context, s *tenant.Store, th fixes.Thing, fix fixes.Fix) error {
	ch, _, err := r.changeFact(ctx, s, memory.Edit{SourceID: fix.Fact.SourceID, Fact: fix.Fact.Was, Text: fix.Fact.Is})
	if err != nil {
		return err
	}
	note := undo.Note{Did: "Corrected what I remember: “" + fix.Fact.Is + "”", Kind: undoFact, Says: "Puts back “" + fix.Fact.Was + "”.",
		Data: memory.Edit{SourceID: ch.NewSourceID, Fact: fix.Fact.Is, Text: fix.Fact.Was}}
	if err := undo.Keep(ctx, s, th.ChatID, th.TurnID, "fix_"+th.ID, "memory", note, time.Now()); err != nil {
		r.logf("turns: noting the correction of %s: %v", th.ID, err)
	}
	return nil
}

func (r *Runner) undoFactCorrected(ctx context.Context, s *tenant.Store, data json.RawMessage) (string, error) {
	var e memory.Edit
	if json.Unmarshal(data, &e) != nil {
		return "", errKept
	}
	_, _, err := r.changeFact(ctx, s, e)
	if errors.Is(err, memory.ErrNotAdded) || errors.Is(err, memory.ErrGone) || errors.Is(err, memory.ErrNoFact) {
		return "", undo.Refused{Why: "What I remember of it changed since, so it was left as it is."}
	}
	return "It is remembered as it was.", err
}

// fixesWait puts one line on the person's problems while a fix waits for
// their yes, and takes it off when none does.
func (r *Runner) fixesWait(ctx context.Context, s *tenant.Store) error {
	n, err := fixes.Proposals(ctx, s)
	if err != nil {
		return err
	}
	if n == 0 {
		_, err = problems.End(ctx, s, fixesProblem, time.Now())
		return err
	}
	return problems.Raise(ctx, s, fixesProblem, "A fix waits for your yes.", "/skills/fixes", time.Now())
}

// runCases tries the cases again: all of them, or those whose skill's words
// changed since. One that fails goes on the list.
func (r *Runner) runCases(ctx context.Context, s *tenant.Store, all bool) error {
	r.fixing.Lock()
	defer r.fixing.Unlock()
	list, err := fixes.Cases(ctx, s, "")
	if err != nil {
		return err
	}
	for _, k := range list {
		skill, err := skills.Named(ctx, s, k.Skill)
		if errors.Is(err, skills.ErrNotFound) || (err == nil && !skill.On) {
			continue // removed, renamed or off: there is nothing to hold it to
		}
		if err != nil {
			return err
		}
		with := wordsKey(skill.Instructions)
		if !all && with == k.RanWith {
			continue
		}
		words := wordsOf(skill)
		ok, err := r.try(ctx, s, k.Said, &words, k.Must)
		if err != nil {
			return err // no model to ask: the next round tries again
		}
		if err := fixes.Ran(ctx, s, k.ID, ok, with, time.Now()); err != nil {
			return err
		}
		if !ok {
			r.notice(ctx, s, fixes.Noticed{Key: "case:" + k.ID, How: fixes.CaseHow, ChatID: k.ChatID, TurnID: k.TurnID,
				What: "“" + skill.Name + "” went back to what you corrected.", Note: "It should hold that " + k.Says + "."})
		}
	}
	return nil
}

// buildName is the build of the binary, for a write-up.
func buildName() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 12 {
				return s.Value[:12]
			}
		}
	}
	return "unknown"
}

func wordsKey(instructions string) string {
	sum := sha256.Sum256([]byte(instructions))
	return hex.EncodeToString(sum[:8])
}

// apply does what a proposal says.
func (r *Runner) apply(ctx context.Context, s *tenant.Store, th fixes.Thing) error {
	switch fix := th.Fix; {
	case fix.Fact != nil:
		return r.correct(ctx, s, th, fix)
	case fix.Setting != nil:
		if !fixes.MayPropose(fix.Setting.Key, r.setting(ctx, s, KeyFixesSettings)) {
			return undo.Refused{Why: "That setting is not one a fix may change."}
		}
		return tenantsettings.Set(ctx, s, r.reg, tenantsettings.Person, fix.Setting.Key, fix.Setting.Value)
	case fix.Skill != nil:
		l, err := skillLimits(ctx, s)
		if err != nil {
			return err
		}
		d := skills.Draft{Name: fix.Skill.Name, When: fix.Skill.When, Instructions: fix.Skill.Instructions}
		var k skills.Skill
		if fix.SkillWas == nil {
			k, err = skills.Add(ctx, s, l, d, skills.ByAgent)
		} else {
			if k, err = skills.Named(ctx, s, fix.SkillWas.Name); errors.Is(err, skills.ErrNotFound) || (err == nil && wordsOf(k) != *fix.SkillWas) {
				return undo.Refused{Why: "The skill changed since, so it was left as it is."}
			}
			if err == nil {
				k, err = skills.Change(ctx, s, l, k.ID, d)
			}
		}
		if err != nil {
			return err
		}
		if fix.Must != nil {
			if err := fixes.Keep(ctx, s, th.ID, k.Name, fix.Said, *fix.Must, wordsKey(k.Instructions), time.Now()); err != nil {
				r.logf("turns: keeping the case of %s: %v", th.ID, err)
			}
		}
		return nil
	}
	return errors.New("it holds no change")
}

// FixesReply answers GET fixes.
type FixesReply struct {
	// On is the person's switch, fixes.on.
	On     bool          `json:"on"`
	Things []fixes.Thing `json:"things"`
	Cases  []fixes.Case  `json:"cases"`
}

// WrongBody says a reply was not right.
type WrongBody struct {
	// Note is what it should have been, in the person's words. It may be
	// empty.
	Note string `json:"note"`
}

// FixRoutes returns the routes of the Fixes screen, served by r.
func FixRoutes(r *Runner) []api.Route {
	const list = api.Prefix + "fixes"
	const one = list + "/{fix}"
	return []api.Route{
		{
			Method: "GET", Path: list, Handle: r.listFixes, Reply: FixesReply{},
			Summary: "What went wrong and what was done about it, newest first, and the cases your fixes keep. A thing in the state proposed waits for your yes.",
		},
		{
			Method: "POST", Path: api.Prefix + "chats/{id}/turns/{turn}/wrong", Handle: r.wrong, Body: WrongBody{}, Reply: fixes.Thing{},
			Summary: "Say a reply was not right, and in note what it should have been. It is looked at now, by a private model.",
		},
		{
			Method: "POST", Path: one + "/look", Handle: r.lookAgain, Reply: fixes.Thing{},
			Summary: "Look at one thing now. It takes no body, and answers before the look is done.",
		},
		{
			Method: "POST", Path: one + "/apply", Handle: r.applyFix, Reply: fixes.Thing{},
			Summary: "Say yes to a proposed fix: the skill, the setting or the fact is changed. It takes no body. One whose skill changed since is left as it is (409 changed).",
		},
		{
			Method: "POST", Path: one + "/decline", Handle: r.declineFix, Reply: DeletedReply{},
			Summary: "Say no to a proposed fix. It takes no body, and nothing is changed.",
		},
		{
			Method: "DELETE", Path: one, Handle: r.removeFix, Reply: DeletedReply{},
			Summary: "Take one thing off the list, and its case with it. What it changed stays.",
		},
		{
			Method: "POST", Path: api.Prefix + "fix-cases/run", Handle: r.runAllCases, Reply: FixesReply{},
			Summary: "Try every case again with the skills as they are. It takes no body, and answers before they are done.",
		},
	}
}

func (r *Runner) fixAnswer(w http.ResponseWriter, req *http.Request, c api.Call, err error) {
	var no undo.Refused
	switch {
	case errors.Is(err, fixes.ErrNotFound):
		api.Error(w, req, http.StatusNotFound, "not_found", "There is no such thing on your list.")
	case errors.Is(err, fixes.ErrNotAsked):
		api.Error(w, req, http.StatusConflict, "answered", "It does not wait for an answer.")
	case errors.As(err, &no):
		api.Error(w, req, http.StatusConflict, "changed", no.Why)
	case errors.Is(err, skills.ErrInvalid), errors.Is(err, skills.ErrFull):
		r.skillAnswer(w, req, c, err)
	default:
		r.answer(w, req, c, err)
	}
}

func (r *Runner) fixesNow(ctx context.Context, s *tenant.Store) (FixesReply, error) {
	out := FixesReply{On: r.setting(ctx, s, KeyFixes) == "true"}
	var err error
	if out.Things, err = fixes.List(ctx, s, r.toolFails(ctx, s), fixesShown); err == nil {
		out.Cases, err = fixes.Cases(ctx, s, "")
	}
	return out, err
}

func (r *Runner) listFixes(w http.ResponseWriter, req *http.Request, c api.Call) {
	err := r.setup()
	var out FixesReply
	if err == nil {
		out, err = r.fixesNow(req.Context(), c.Store)
	}
	if err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, out)
}

// behind does work for a person that their page does not wait for, with a
// store of its own.
func (r *Runner) behind(tenantID, what string, do func(ctx context.Context, s *tenant.Store) error) {
	r.Go(func(ctx context.Context) {
		s, err := r.o.Install.Store(tenantID)
		if err == nil {
			defer s.Close()
			err = do(ctx, s)
		}
		if err != nil && ctx.Err() == nil {
			r.logf("turns: %s for tenant %s: %v", what, tenantID, err)
		}
	})
}

func (r *Runner) wrong(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body WrongBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	ctx, s := req.Context(), c.Store
	t, err := getTurn(ctx, s, req.PathValue("id"), req.PathValue("turn"))
	if err == nil {
		err = r.setup()
	}
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	if !ended(t) {
		api.Error(w, req, http.StatusConflict, "running", "The reply is still being written.")
		return
	}
	key := "wrong:" + t.ID
	if !r.notice(ctx, s, fixes.Noticed{Key: key, How: fixes.Wrong, ChatID: t.ChatID, TurnID: t.ID, What: "You said a reply was not right.", Note: body.Note}) {
		api.Error(w, req, http.StatusConflict, "off", "Nothing is noted in an incognito chat, or while learning from what goes wrong is off.")
		return
	}
	r.startLook(w, req, c, key)
}

// startLook answers with the thing of a key or an id, and looks at it behind
// the answer.
func (r *Runner) startLook(w http.ResponseWriter, req *http.Request, c api.Call, key string) {
	th, err := fixes.Find(req.Context(), c.Store, key)
	if err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	r.behind(c.Store.TenantID(), "looking at what went wrong", func(ctx context.Context, s *tenant.Store) error { return r.look(ctx, s, th) })
	api.WriteJSON(w, http.StatusOK, th)
}

func (r *Runner) lookAgain(w http.ResponseWriter, req *http.Request, c api.Call) {
	id := req.PathValue("fix")
	_, err := fixes.Get(req.Context(), c.Store, id)
	if err == nil {
		err = r.setup()
	}
	if err == nil {
		err = fixes.Again(req.Context(), c.Store, id)
	}
	if err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	r.startLook(w, req, c, id)
}

func (r *Runner) applyFix(w http.ResponseWriter, req *http.Request, c api.Call) {
	ctx, s := req.Context(), c.Store
	th, err := fixes.Get(ctx, s, req.PathValue("fix"))
	if err == nil {
		err = r.setup()
	}
	if err == nil { // first, so that a second press finds it answered
		err = fixes.Answered(ctx, s, th.ID, fixes.Fixed, time.Now())
	}
	if err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	if err := r.apply(ctx, s, th); err != nil {
		if back := fixes.Reopen(context.WithoutCancel(ctx), s, th.ID); back != nil {
			r.logf("turns: %s: a fix that failed could not be put back: %v", c.RequestID, back)
		}
		r.fixAnswer(w, req, c, err)
		return
	}
	if err := r.fixesWait(ctx, s); err != nil {
		r.logf("turns: %s: %v", c.RequestID, err)
	}
	if th, err = fixes.Get(ctx, s, th.ID); err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, th)
}

func (r *Runner) declineFix(w http.ResponseWriter, req *http.Request, c api.Call) {
	r.dropFix(w, req, c, func(id string) error {
		return fixes.Answered(req.Context(), c.Store, id, fixes.No, time.Now())
	})
}

func (r *Runner) removeFix(w http.ResponseWriter, req *http.Request, c api.Call) {
	r.dropFix(w, req, c, func(id string) error { return fixes.Remove(req.Context(), c.Store, id) })
}

func (r *Runner) dropFix(w http.ResponseWriter, req *http.Request, c api.Call, drop func(id string) error) {
	th, err := fixes.Get(req.Context(), c.Store, req.PathValue("fix"))
	if err == nil {
		err = drop(th.ID)
	}
	if err == nil {
		err = r.fixesWait(req.Context(), c.Store)
	}
	if err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, DeletedReply{Deleted: true})
}

func (r *Runner) runAllCases(w http.ResponseWriter, req *http.Request, c api.Call) {
	err := r.setup()
	var out FixesReply
	if err == nil {
		out, err = r.fixesNow(req.Context(), c.Store)
	}
	if err != nil {
		r.fixAnswer(w, req, c, err)
		return
	}
	r.behind(c.Store.TenantID(), "trying the cases", func(ctx context.Context, s *tenant.Store) error { return r.runCases(ctx, s, true) })
	api.WriteJSON(w, http.StatusOK, out)
}
