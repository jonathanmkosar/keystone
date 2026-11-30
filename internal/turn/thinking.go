package turn

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Thinking levels (P10-17). Each chat keeps how hard its model is asked to
// think: auto, off, or one of the levels the registry knows (models.
// ThinkingLevels). The models a person may pick carry the levels each
// takes, its entry's own or its adapter's default from the settings
// models.thinking_levels_*, so a screen shows only those. What a call asks
// for:
//
//   - auto, the default: the router's effort on Auto, moved to the nearest
//     level the model takes, and on a picked model the call as it was
//     before levels existed (chats.turn_thinking_tokens).
//   - a level: the request's effort, moved to the nearest level the
//     model takes. It wins over the router's effort, and router.max_effort,
//     which is Auto's own ceiling, does not lower it: the person chose it.
//   - off: no effort and no thinking tokens, and NoThinking, which an
//     adapter whose entry lists off sends as the provider's word for none.
//
// A model whose levels are not known (a Chat Completions entry that lists
// none) is sent what it was before. docs/architecture/turns.md, "Thinking
// levels", is the whole of it.

// ThinkingAuto is the choice of a chat with none of its own.
const ThinkingAuto = "auto"

// ChatThinkingReply says what a chat's thinking is set to.
type ChatThinkingReply struct {
	ChatID string `json:"chat_id"`
	// Thinking is auto, off, low, medium, high, xhigh or max. A model that
	// does not take the level is asked for the nearest one it does, which
	// the model route's thinking_levels let a screen work out.
	Thinking string `json:"thinking"`
	// Choices are every value Thinking may be set to, auto first.
	Choices []string `json:"choices"`
}

// ChatThinkingBody sets a chat's thinking.
type ChatThinkingBody struct {
	// Thinking is auto, off, low, medium, high, xhigh or max.
	Thinking string `json:"thinking"`
}

// ThinkingRoutes returns the thinking routes (P10-17), served by r.
func ThinkingRoutes(r *Runner) []api.Route {
	const mine = api.Prefix + "chats/{id}/thinking"
	return []api.Route{
		{Method: "GET", Path: mine, Handle: r.chatThinking, Reply: ChatThinkingReply{},
			Summary: "How hard the chat's model is asked to think: auto (the default), off, or a level. Each model in the chat's model route lists the levels it takes as thinking_levels; a level it does not take is sent as the nearest one it does."},
		{Method: "PUT", Path: mine, Handle: r.chatThinkingPut, Body: ChatThinkingBody{}, Reply: ChatThinkingReply{},
			Summary: "Set how hard the chat's model is asked to think, from its next call: auto, off, low, medium, high, xhigh or max. A level wins over Auto's own effort and is not lowered by router.max_effort; off asks for no thinking. Anything else is refused (400)."},
	}
}

// thinkingChoices are the values a chat's thinking may take, auto first.
func thinkingChoices() []string {
	return append([]string{ThinkingAuto}, models.ThinkingLevels()...)
}

// chatThinkingOf reads a chat's choice: auto when it has none.
func chatThinkingOf(ctx context.Context, s *tenant.Store, chatID string) (string, error) {
	var level string
	err := s.DB().QueryRowContext(ctx, "SELECT level FROM chat_thinking WHERE chat_id = ?", chatID).Scan(&level)
	if errors.Is(err, sql.ErrNoRows) {
		return ThinkingAuto, nil
	}
	if err != nil {
		return "", err
	}
	if !slices.Contains(models.ThinkingLevels(), level) {
		return ThinkingAuto, nil // a row written by hand that is not a level
	}
	return level, nil
}

// setChatThinking stores a chat's choice; auto removes its row.
func setChatThinking(ctx context.Context, s *tenant.Store, chatID, level string) error {
	if level == ThinkingAuto {
		_, err := s.DB().ExecContext(ctx, "DELETE FROM chat_thinking WHERE chat_id = ?", chatID)
		return err
	}
	_, err := s.DB().ExecContext(ctx, `INSERT INTO chat_thinking(chat_id, level, chosen_at) VALUES(?, ?, ?)
		ON CONFLICT(chat_id) DO UPDATE SET level = excluded.level, chosen_at = excluded.chosen_at`, chatID, level, stamp())
	return err
}

func (r *Runner) chatThinkingAnswer(w http.ResponseWriter, req *http.Request, c api.Call, chatID string) {
	level, err := chatThinkingOf(req.Context(), c.Store, chatID)
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, ChatThinkingReply{ChatID: chatID, Thinking: level, Choices: thinkingChoices()})
}

func (r *Runner) chatThinking(w http.ResponseWriter, req *http.Request, c api.Call) {
	if err := r.setup(); err != nil {
		r.answer(w, req, c, err)
		return
	}
	id := req.PathValue("id")
	if _, err := chat.Get(c.Store, id); err != nil {
		r.answer(w, req, c, err) // another tenant's chat is not in this store: not found
		return
	}
	r.chatThinkingAnswer(w, req, c, id)
}

func (r *Runner) chatThinkingPut(w http.ResponseWriter, req *http.Request, c api.Call) {
	if err := r.setup(); err != nil {
		r.answer(w, req, c, err)
		return
	}
	id := req.PathValue("id")
	if _, err := chat.Get(c.Store, id); err != nil {
		r.answer(w, req, c, err)
		return
	}
	var body ChatThinkingBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	level := strings.TrimSpace(body.Thinking)
	if !slices.Contains(thinkingChoices(), level) {
		refused(w, req, "thinking is one of "+strings.Join(thinkingChoices(), ", "))
		return
	}
	if err := setChatThinking(req.Context(), c.Store, id, level); err != nil {
		r.answer(w, req, c, err)
		return
	}
	r.chatThinkingAnswer(w, req, c, id)
}

// levelDefaults reads the default levels by adapter from the settings.
// Settings that do not read give no defaults, with a line in the log: an
// entry's own list and the fake provider's still hold.
func (r *Runner) levelDefaults(ctx context.Context, s *tenant.Store) models.LevelDefaults {
	d, err := models.DefaultsFrom(func(key string) string { return r.setting(ctx, s, key) })
	if err != nil {
		r.logf("turns: tenant %s: %v", s.TenantID(), err)
	}
	return d
}

// thinkingFor returns what one call of a turn asks of model m's thinking:
// the effort, or off. See the top of this file.
func (r *Runner) thinkingFor(ctx context.Context, s *tenant.Store, t row, m models.Model) (seam.Effort, bool) {
	routed := t.route.effort() // P14-04: the router's, on Auto (auto.go)
	if !m.Has(models.CapThinking) {
		return routed, false
	}
	levels := models.LevelsFor(m, r.levelDefaults(ctx, s))
	if len(levels) == 0 {
		return routed, false // levels not known: as before
	}
	choice, err := chatThinkingOf(ctx, s, t.ChatID)
	if err != nil {
		r.logf("turns: %s turn %s: reading the chat's thinking, so it is on auto: %v", t.requestID, t.ID, err)
		choice = ThinkingAuto
	}
	if choice == ThinkingAuto {
		if routed == "" {
			return "", false
		}
		choice = string(routed)
	}
	switch l := models.NearestLevel(levels, choice); l {
	case models.LevelOff:
		return "", true
	case "":
		return routed, false
	default:
		return seam.Effort(l), false
	}
}

// autoLevels are every level the ladder's models take, lowest first: what
// a screen offers while the chat is on Auto, where each message's model is
// chosen afresh and asked for the nearest level it takes.
func autoLevels(ladder []models.Model, d models.LevelDefaults) []string {
	var all []string
	for _, m := range ladder {
		all = append(all, models.LevelsFor(m, d)...)
	}
	var out []string
	for _, l := range models.ThinkingLevels() {
		if slices.Contains(all, l) {
			out = append(out, l)
		}
	}
	return out
}
