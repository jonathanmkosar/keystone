package turn

import (
	"context"
	"encoding/json"

	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Why a tool failed, for the chat screen (decision 1014).
//
// A tool's error is written for the model. Where the tool's own code also
// knows why in a word a screen can act on (tools.Problem: today only a
// connector whose sign-in is refused), the turn says so on the tool_result
// event, as code and connector, and on the message event that holds the
// results, as tool_problems. The chat screen writes the reason beside the
// step and offers Reconnect under the reply.
//
// Nothing new is kept for it. The block a model is sent is the seam's, and
// is as it was. A turn's events are already kept (turn_events), so a chat
// that is read again gets each problem back from the tool_result event
// that carried it. That is read only for a turn with a tool result that is
// an error, so a chat with none costs nothing more.

// ToolProblem says why one tool result of a message failed.
type ToolProblem struct {
	// ID is the tool call's id, as the result's block has it.
	ID string `json:"id"`
	// Code is the kind of failure: sign_in_gone, a connector whose
	// sign-in is refused.
	Code string `json:"code"`
	// Connector is the connector it is about, by the name the person
	// knows it by: Google for Gmail and Calendar.
	Connector string `json:"connector,omitempty"`
}

// withToolProblems gives each message that holds a failed tool result what
// its turn's events kept about why. A problem that cannot be read is left
// out: the result's words are still there, and the chat is still read.
func (r *Runner) withToolProblems(ctx context.Context, s *tenant.Store, messages []Message) {
	failedIn := func(m Message) bool {
		if m.TurnID == "" || m.Role != seam.RoleUser {
			return false
		}
		for _, b := range m.Blocks {
			if b.Type == seam.BlockToolResult && b.IsError {
				return true
			}
		}
		return false
	}
	known := map[string]map[string]ToolProblem{} // by turn, then by call
	for _, m := range messages {
		if !failedIn(m) {
			continue
		}
		if _, read := known[m.TurnID]; read {
			continue
		}
		problems, err := toolProblemsOf(ctx, s, m.TurnID)
		if err != nil {
			r.logf("turns: reading why the tools of turn %s failed: %v", m.TurnID, err)
		}
		known[m.TurnID] = problems
	}
	for i, m := range messages {
		if !failedIn(m) {
			continue
		}
		for _, b := range m.Blocks {
			if p, ok := known[m.TurnID][b.ID]; ok && b.Type == seam.BlockToolResult && b.IsError {
				messages[i].ToolProblems = append(messages[i].ToolProblems, p)
			}
		}
	}
}

// toolProblemsOf returns the problems a turn's tool_result events carry,
// by the id of the call.
func toolProblemsOf(ctx context.Context, s *tenant.Store, turnID string) (map[string]ToolProblem, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT data FROM turn_events WHERE turn_id = ? AND name = ? ORDER BY seq", turnID, EventToolResult)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ToolProblem{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return out, err
		}
		var e ToolResultEvent
		if json.Unmarshal([]byte(data), &e) != nil || !e.IsError || e.Code == "" || e.ID == "" {
			continue
		}
		out[e.ID] = ToolProblem{ID: e.ID, Code: e.Code, Connector: e.Connector}
	}
	return out, rows.Err()
}
