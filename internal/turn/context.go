package turn

import (
	"context"
	"encoding/json"
	"fmt"

	"keystone/internal/contextbuild"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
)

// build makes the request of one model call of a turn: the context builder
// packs the branch under the model's window, with the person's own values
// of its settings, and the record of what it packed is stored beside the
// turn. A record that cannot be stored does not stop the call: the audit
// log still holds what was sent.
func (r *Runner) build(ctx context.Context, s *tenant.Store, t row, step int, m models.Model, p seam.Provider, messages []seam.Message, maxOutput, thinking int) (seam.Request, error) {
	opts, err := contextbuild.FromSettings(r.reg, func(key string) (string, bool) {
		v, err := tenantsettings.Get(ctx, s, r.reg, key)
		return v, err == nil
	})
	if err != nil {
		return seam.Request{}, err
	}
	mayRead := readsSensitive(p, m) // for the least of the route's models (P6-05)
	profile, personMap := r.person(ctx, s, t, mayRead)
	recalled, rule := r.recallFor(ctx, s, t, step, mayRead)
	opts.SystemText = r.withVisuals(ctx, s, opts.SystemText) // how to write a chart or a diagram in a reply (P9-04, visuals.go)
	opts.SystemText = withRule(opts.SystemText, rule)
	offered := r.offered(ctx, s, m)                                                   // the tool loop's (P7-01)
	offered = append(offered, r.lookupTools(ctx, s, t, p, m, offered)...)             // the knowledge lookups (P6-05)
	offered = r.withConnectors(ctx, s, t, m, messages, offered)                       // the person's connectors (P7-04)
	older := r.olderHistory(ctx, s, t, m, messages, mayRead)                          // the summary and the pinned messages (P5-02)
	recalled, older.pins = r.leaveOut(s, t, step, recalled, older.pins)               // what the person took out of this turn (P5-04)
	offered = r.withAttached(ctx, s, t, p, m, offered)                                // open_attached_chat, while the chat carries attached chats (P5-06, attach.go)
	offered, opts.SystemText = r.withMoney(ctx, s, t, p, m, offered, opts.SystemText) // read_money, for a person who has accounts (P30, money.go)
	attached := r.attachedItems(ctx, s, t, step, p, m)                                // the attached chats, the one it continues from first (P5-06, attach.go)
	attached = append(attached, r.reportItems(ctx, s, t, p, m)...)                    // the chat's finished research report (P8-09, followups.go)
	offered = r.withoutProposal(ctx, s, t, offered)                                   // propose_research only where someone can answer its card (P8-08, proposeresearch.go)
	// The tools of a view the person does not have are not offered (P15-04, withheld.go).
	offered = r.withoutWithheld(ctx, s, t, offered)
	// The person's skills (P26, skills.go): load_skill only when one is on, and
	// the paragraph that names them.
	skillsOn := r.skillsOn(ctx, s)
	offered = r.skillTools(ctx, s, t, m.ContextWindow, offered, skillsOn)
	opts.SystemText = r.withSkills(ctx, s, opts.SystemText, offered, skillsOn)
	// That the agent acts for the person, in a call that offers tools
	// (P10-22, acting.go).
	opts.SystemText = r.withActing(ctx, s, opts.SystemText, offered)
	// What the agent does when a step fails twice or it cannot tell what the
	// person wants, in a call that offers tools (P10-11, acting.go).
	opts.SystemText = r.withAsking(ctx, s, opts.SystemText, offered)
	// When to propose research, right after it, in a call that offers
	// propose_research (P8-08, proposeresearch.go).
	opts.SystemText = r.withProposing(ctx, s, opts.SystemText, offered)
	// Images and files, as every model of the route can take them, and the
	// files' text after the attached chats (P9-02, uploads.go).
	messages, uploaded := r.withUploads(ctx, s, t, step, m, p, messages)
	attached = append(attached, uploaded...)
	// The project's instructions in the standing start, and its knowledge files after the attached chats (P9-01, projects.go).
	project, files := r.projectParts(ctx, s, t, p, m)
	attached = append(attached, files...)
	// The chat's style in the standing start, after the project's instructions (P9-05, styles.go).
	style := r.styleFor(ctx, s, t)
	req, rec, err := contextbuild.Build(ctx, contextbuild.Input{
		Tools: offered,
		Model: m, Budget: r.o.Config.Budget, Options: opts,
		MaxOutputTokens: maxOutput, ThinkingTokens: thinking,
		Provider: p, Messages: messages,
		Profile: profile, PersonMap: personMap, Recall: recalled,
		Summary: older.text, SummaryCovers: older.covers, Pinned: older.pins,
		SummaryRef:   summaryRef(older.summary), // the inspector's name for it (P5-04)
		Attached:     attached,
		WholeResults: []string{ToolLoadSkill}, // a skill's words hold for the whole chat
		Project:      project,
		Style:        style,
	})
	if err != nil {
		return seam.Request{}, err
	}
	// P14-04: the router's effort, on every call of a turn on Auto (auto.go),
	// or the chat's own thinking level, or off (P10-17, thinking.go).
	req.Effort, req.NoThinking = r.thinkingFor(ctx, s, t, m)
	if req.NoThinking {
		req.ThinkingTokens = 0
	}
	if err := saveContext(s, t.ID, step, rec); err != nil {
		r.logf("turns: %s turn %s: storing what call %d was built from: %v", t.requestID, t.ID, step, err)
	}
	r.compactLater(s, t, m, messages, rec, older) // beside the turn, when the chat has outgrown its room (P5-02)
	return req, nil
}

func saveContext(s *tenant.Store, turnID string, step int, rec contextbuild.Record) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = s.DB().Exec("INSERT OR REPLACE INTO turn_contexts (turn_id, step, record) VALUES (?, ?, ?)", turnID, step, string(raw))
	return err
}

// CallContext is what one model call of a turn was built from.
type CallContext struct {
	// Step counts the turn's model calls from 1.
	Step   int                 `json:"step"`
	Record contextbuild.Record `json:"record"`
}

// Contexts returns what each model call of a turn was built from, in the
// order the calls were made. The turn inspector (P5-04) reads it. A turn
// that made no call, or is not in this tenant's record, has none.
func Contexts(ctx context.Context, s *tenant.Store, turnID string) ([]CallContext, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT step, record FROM turn_contexts WHERE turn_id = ? ORDER BY step", turnID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CallContext
	for rows.Next() {
		var c CallContext
		var raw string
		if err := rows.Scan(&c.Step, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &c.Record); err != nil {
			return nil, fmt.Errorf("turn %s, call %d: its stored context does not read: %w", turnID, c.Step, err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
