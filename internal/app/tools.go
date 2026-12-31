package app

import (
	"context"

	"keystone/internal/api"
	"keystone/internal/artifacts"
	"keystone/internal/jobs"
	"keystone/internal/sandbox"
	"keystone/internal/schedules"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/builtin"
	"keystone/internal/tools/leave"
	"keystone/internal/tools/web"
	"keystone/internal/turn"
)

// Tools returns the registry of the tools this server's turns may use,
// with the built-in tools in it. This is where the server's tools are put
// together: an item that brings tools adds them here, by a plain call on
// the registry, as builtin.Add does.
func Tools(c Config) (*tools.Registry, error) {
	r := tools.New()
	if err := builtin.Add(r, builtin.Options{Limits: c.Turns.Limits, ReadChatMessages: c.Turns.ToolLoop.ReadChatMessages}); err != nil {
		return nil, err
	}
	// Web search and fetch (P7-03): both only read, and both bring outside
	// content into a turn.
	// A search tries the person's own providers, then the install's, kept
	// in the data folder's admin/ (P7-06).
	c.Web.Install = c.Install
	if err := web.Add(r, c.Web); err != nil {
		return nil, err
	}
	if err := web.AddSaveKey(r, c.Web); err != nil { // P10-24: a search key the agent fetched
		return nil, err
	}
	if err := leave.Add(r, c.Leave); err != nil { // P10-23: one card for a task
		return nil, err
	}
	// Background tasks (P8-01): a model may start one. Starting one
	// changes something, so it asks unless the person sets it to always.
	// A caller with no task runner, such as a check that makes its own
	// registry from Defaults, gets no such tool.
	if c.jobs != nil {
		if err := c.jobs.AddTool(r); err != nil {
			return nil, err
		}
	}
	// Scheduled tasks a model makes (decision 1084): create_schedule
	// changes something, so it asks unless the person sets it to always;
	// list_schedules only reads. A caller with no scheduler, such as a
	// check that makes its own registry from Defaults, gets neither.
	if c.schedules != nil {
		if err := c.schedules.AddTools(r); err != nil {
			return nil, err
		}
	}
	// Artifacts (P9-03): a model makes, changes and reads the artifacts of
	// its chat. They change nothing outside Keystone, so they run without
	// asking unless the person sets them to (decision 0420).
	// A background task's chat, and a scheduled run's, also read the
	// artifacts of the chat they came from (decision 1084, artifactSource).
	ao := c.Artifacts
	ao.From = artifactSource
	if err := artifacts.Add(r, ao); err != nil {
		return nil, err
	}
	// Code a model wrote, sealed off (P25-01): it reaches the files and the
	// tools its call names, and only tools that read.
	if err := sandbox.Add(r, c.Code, c.Artifacts); err != nil {
		return nil, err
	}
	// Sub-agents (P8-02): a model starts several at once and waits for their
	// results. A caller with no sub-agent runner gets no such tool.
	if c.subagents != nil {
		if err := c.subagents.AddTool(r); err != nil {
			return nil, err
		}
	}
	// Location when the agent needs it (P10-08): get_location reads the
	// person's approximate position from their open page, and asks first
	// until they allow it for their account (approval.DefaultFor).
	if err := turn.AddLocationTool(r); err != nil {
		return nil, err
	}
	// Skills and hooks (P26): load_skill only reads; save_skill and
	// save_hook ask each time, whatever the person's policy.
	if err := turn.AddSkillTools(r); err != nil {
		return nil, err
	}
	// Research proposed in the middle of a reply (P8-08): propose_research
	// always asks, with the research card, and starts nothing itself. A
	// caller with no research runner gets no such tool.
	if c.research != nil {
		if err := turn.AddProposeResearchTool(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// toolsOrNone is Tools for a caller that cannot fail: a registry that
// could not be filled is logged and the server runs with no tools.
func (c Config) toolsOrNone(log *api.Log) *tools.Registry {
	r, err := Tools(c)
	if err != nil {
		log.Printf("tools: the built-in tools could not be registered, so no tool is offered: %v", err)
		return tools.New()
	}
	return r
}

// artifactSource is read_artifact's other chat (artifacts.Options.From,
// decision 1084): for a background task's chat, the chat the task was
// started from; for a scheduled run's chat, the chat its schedule was made
// in by create_schedule. Both are read from the person's own store, so the
// other chat is always the same person's. Its artifacts may not be read
// while it has read outside content and the reading chat has not: the
// task's first round carried the marks it had then, and anything it read
// since would reach the task unmarked.
func artifactSource(ctx context.Context, s *tenant.Store, chatID string) (from, refused string) {
	if from = jobs.StartedFrom(ctx, s, chatID); from == "" {
		from = schedules.MadeIn(ctx, s, chatID)
	}
	if from == "" || from == chatID {
		return "", ""
	}
	if turn.ChatReadOutside(ctx, s, from) && !turn.ChatReadOutside(ctx, s, chatID) {
		return from, "that chat has read outside content since this task began, and this chat has not"
	}
	return from, ""
}
