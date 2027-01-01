package turn

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
)

// The tool loop's part of a turn (P7-01). The tools themselves, and the
// one place a tool is run, are in internal/tools. What is here is the
// turn's side: which tools a call offers, what happens to the calls a
// model makes, and how a turn ends at its step limit.
// docs/architecture/tool-loop.md is the whole of it.

// KeyToolsEnabled is the setting a person may switch off to have no tools
// offered in their turns.
const KeyToolsEnabled = "agents.tools_enabled"

// StopStepLimit is the stop reason of the note a turn writes when it
// reaches chats.turn_max_steps while the model still asks for tools, and
// of the turn that wrote it. Such a turn ends as done.
const StopStepLimit = "step_limit"

// What a model reads in place of a result when a call was not run.
const (
	toolsOff    = "No tool was run. Tools are switched off for this person."
	toolAtLimit = "This tool was not run. The turn reached the most steps it may take."
)

// ToolLoop is the values of the install's settings that the tool loop runs
// with, all in settings/agents.json.
type ToolLoop struct {
	Timeout          time.Duration // agents.tool_timeout
	ResultMaxChars   int           // agents.tool_result_max_chars
	StepLimitNote    string        // agents.step_limit_note
	ReadChatMessages int           // agents.read_chat_max_messages
	Breakers         Breakers      // agents.breaker_* (breaker.go)
}

func readToolLoop(get func(key string) (string, bool)) (ToolLoop, error) {
	var c ToolLoop
	text := map[string]string{}
	for _, key := range []string{"agents.tool_timeout", "agents.tool_result_max_chars", "agents.step_limit_note", "agents.read_chat_max_messages",
		"agents.breaker_same_result", "agents.breaker_same_error", "agents.breaker_refusals", "agents.breaker_note"} {
		v, ok := get(key)
		if !ok {
			return ToolLoop{}, fmt.Errorf("the %s setting is missing", key)
		}
		text[key] = v
	}
	var err error
	if c.Timeout, err = time.ParseDuration(text["agents.tool_timeout"]); err != nil {
		return ToolLoop{}, fmt.Errorf("agents.tool_timeout: %w", err)
	}
	if c.ResultMaxChars, err = strconv.Atoi(text["agents.tool_result_max_chars"]); err != nil {
		return ToolLoop{}, fmt.Errorf("agents.tool_result_max_chars: %w", err)
	}
	if c.ReadChatMessages, err = strconv.Atoi(text["agents.read_chat_max_messages"]); err != nil {
		return ToolLoop{}, fmt.Errorf("agents.read_chat_max_messages: %w", err)
	}
	c.StepLimitNote = strings.TrimSpace(text["agents.step_limit_note"])
	for key, into := range map[string]*int{"agents.breaker_same_result": &c.Breakers.SameResult, "agents.breaker_same_error": &c.Breakers.SameError, "agents.breaker_refusals": &c.Breakers.Refusals} {
		if *into, err = strconv.Atoi(text[key]); err != nil {
			return ToolLoop{}, fmt.Errorf("%s: %w", key, err)
		}
		if *into < 0 || *into == 1 {
			return ToolLoop{}, fmt.Errorf("%s must be 0, for off, or 2 or more", key)
		}
	}
	c.Breakers.Note = strings.TrimSpace(text["agents.breaker_note"])
	switch {
	case c.Timeout <= 0:
		return ToolLoop{}, errors.New("agents.tool_timeout must be longer than nothing")
	case c.ResultMaxChars < 0:
		return ToolLoop{}, errors.New("agents.tool_result_max_chars cannot be negative")
	case c.StepLimitNote == "":
		return ToolLoop{}, errors.New("agents.step_limit_note cannot be empty: it is what the person reads when a turn is ended at its step limit")
	case c.Breakers.Note == "":
		return ToolLoop{}, errors.New("agents.breaker_note cannot be empty: it is what the person reads when a turn that went round in circles is ended")
	case c.ReadChatMessages < 1:
		return ToolLoop{}, errors.New("agents.read_chat_max_messages must be 1 or more")
	}
	return c, nil
}

// toolsOn reports whether this person's turns offer tools.
func (r *Runner) toolsOn(ctx context.Context, s *tenant.Store) bool {
	on, err := strconv.ParseBool(r.setting(ctx, s, KeyToolsEnabled))
	return err == nil && on
}

// offered returns the tools one model call offers: every tool in the
// registry, by name, for a model that can use tools, unless the person
// has switched tools off.
func (r *Runner) offered(ctx context.Context, s *tenant.Store, m models.Model) []seam.Tool {
	if r.o.Tools == nil || !m.Has(models.CapTools) || !r.toolsOn(ctx, s) {
		return nil
	}
	return r.withoutNever(ctx, s, r.o.Tools.Definitions()) // a tool set never is not offered (P7-02)
}

// toolStep is what a turn does when a model call stops for tools. Every
// call is answered, in order, and the answers are stored under tail as one
// message. It returns the id of the last message it stored, and whether
// the model is to be called again.
//
//   - A call is run through the registry, which records it in the audit
//     log, runs a tool that changes something only with an approval for
//     that call, and turns a tool that fails, panics or runs too long into
//     an error result. Each result is streamed as it comes.
//   - Before any call runs, the approval policy decides each one, and the
//     turn waits for the person's answer to those that ask (approvals.go).
//   - When the person sends a message meanwhile, the call that runs is
//     finished, and one after it that changes something is held back until
//     the model has read the message (steer.go).
//   - When the person stops the turn, the tool's context ends. The calls
//     that had not finished are stored as stopped, and the turn stops.
//   - At the step limit no tool is run. Each call is answered with a
//     refusal, and the turn writes a note the person can read as its last
//     message, with the stop reason step_limit. The turn then ends as done.
//   - A run that goes round in circles is told so with a result, and ended
//     in the same way when it calls a tool after that (breaker.go).
//
// When the runner is closing nothing more is written, and the turn is
// left for Recover.
func (r *Runner) toolStep(ctx context.Context, s *tenant.Store, t row, step int, tail int64, calls []seam.Block, say func(string, any)) (newTail int64, again bool, failure *TurnError, stopped bool) {
	broke := func(what string, err error) (int64, bool, *TurnError, bool) {
		r.logf("turns: %s turn %s: %s: %v", t.requestID, t.ID, what, err)
		return tail, false, &TurnError{Code: CodeFailed, Message: "The turn failed inside Keystone. The reason is in the server's log."}, false
	}
	atLimit := step >= r.maxSteps(ctx, s, t.ChatID)
	circles := !atLimit && t.breaker != nil && t.breaker.over // breaker.go
	on := r.toolsOn(ctx, s)
	// The approval policy (P7-02, approvals.go): every call is decided, and
	// those that ask are answered by the person, before any of them runs.
	var plans []planned
	if !atLimit && !circles && on {
		var closing bool
		if plans, closing = r.approveStep(ctx, s, t, step, tail, calls, say); closing {
			return tail, false, nil, false
		}
	}

	var proposed string // P8-08: the research card a propose_research call made (proposeresearch.go)
	// P15-04: the tools of a view the person does not have (withheld.go).
	withheld := r.withholder(ctx, s, t)
	var results []seam.Block
	var problems []ToolProblem
	for i, c := range calls {
		call := tools.Call{
			Store: s, RequestID: t.requestID, Actor: t.actor, ChatID: t.ChatID,
			ID: c.ID, Name: c.Name, Input: c.Input,
			Timeout: r.o.Config.ToolLoop.Timeout, MaxResultChars: r.o.Config.ToolLoop.ResultMaxChars,
		}
		call.Keep = r.pictureKeeper(s, t, c.Name) // P7-13: a picture the tool returns is kept with the chat (pictures.go)
		call.Withheld = withheld(c.Name)          // P15-04: the registry refuses a tool of a view the person does not have (withheld.go)
		var res tools.Result
		switch {
		case atLimit:
			res = r.o.Tools.Decline(call, toolAtLimit)
		case circles:
			res = r.o.Tools.Decline(call, afterBreaker)
		case !on:
			res = r.o.Tools.Decline(call, toolsOff)
		case plans[i].proposal:
			res = r.proposeCall(ctx, s, t, call, &proposed) // P8-08: the research card is its asking
		case plans[i].heldFor() && r.steered(s, t):
			res = r.held(call) // the person said something before it started (steer.go)
		default:
			// After a stop this returns at once for each call that is left.
			res = r.runPlanned(ctx, s, t, call, plans[i])
			r.noticeTool(ctx, s, t, call, res) // P27-01 (fixes.go)
			r.watch(ctx, s, t, step, call, &res)
		}
		if r.isClosing() {
			return tail, false, nil, false
		}
		if res.Log != "" {
			r.logf("turns: %s turn %s: %s", t.requestID, t.ID, res.Log)
		}
		results = append(results, res.Block)
		// Why it failed, where the tool could say, rides on the event and
		// never in the block a model reads (decision 1014, toolproblems.go).
		say(EventToolResult, ToolResultEvent{ID: res.Block.ID, IsError: res.Block.IsError, Content: res.Block.Content, Code: res.Problem.Code, Connector: res.Problem.Connector})
		if res.Block.IsError && res.Problem.Code != "" {
			problems = append(problems, ToolProblem{ID: res.Block.ID, Code: res.Problem.Code, Connector: res.Problem.Connector})
		}
	}
	msg, err := r.store(s, t, tail, seam.RoleUser, results, meta{})
	if err != nil {
		return broke("storing the tool results", err)
	}
	t.media.took(results)
	msg.ToolProblems = problems
	tail = msg.ID
	say(EventMessage, msg)
	if ctx.Err() != nil {
		return tail, false, nil, true
	}
	if proposed != "" {
		return r.endWithCard(s, t, tail, say) // P8-08: the step ends with the research card
	}
	if !atLimit && !circles {
		return tail, true, nil, false
	}
	words := r.o.Config.ToolLoop.StepLimitNote
	if circles {
		words = r.o.Config.ToolLoop.Breakers.Note
	}

	note, err := r.store(s, t, tail, seam.RoleAssistant, []seam.Block{{Type: seam.BlockText, Text: words}}, meta{stopReason: StopStepLimit})
	if err != nil {
		return broke("storing the note at the step limit", err)
	}
	say(EventMessage, note)
	if _, err := s.DB().Exec("UPDATE turns SET stop_reason = ? WHERE id = ?", StopStepLimit, t.ID); err != nil {
		return broke("noting the step limit", err)
	}
	return note.ID, false, nil, false
}
