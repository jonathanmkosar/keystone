package research

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/models"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/turn"
	"github.com/jonathanmkosar/keystone/internal/unattended"
)

// Asking at the budget (decision 1007).
//
// A research task that reached its budget went on with a smaller or local
// model, or stopped, and said so afterwards. The person had no say at the
// moment it mattered. Now the call the budget would refuse waits, the
// task's card asks, and the person answers:
//
//   - Add more and continue: the task's budget is raised by
//     agents.research_budget_add_usd, shared between the runs that were
//     waiting, and their calls are asked of the budget again.
//   - Finish with what it has: the calls are refused as before, so the
//     task goes on with a smaller model or writes its report from what it
//     has, and it does not ask again.
//
// No answer within agents.research_budget_ask_wait is taken as the second,
// so a task nobody is watching still ends. The budget's own gate is
// untouched: a call is sent only when the gate lets it through, before the
// ask or after the budget was raised. The monthly cap is asked first and
// is never asked about here.

// The settings of the ask, each a person's own, in settings/agents.json.
const (
	KeyBudgetAsk     = "agents.research_budget_ask"
	KeyBudgetAdd     = "agents.research_budget_add_usd"
	KeyBudgetAskWait = "agents.research_budget_ask_wait"
)

// The states of a task's ask, as its row keeps them.
const (
	askNone     = ""
	askWaiting  = "waiting"
	askDeclined = "declined"
)

// askPoll is how often a waiting call looks for the answer. It is a
// variable so a test does not wait.
var askPoll = 500 * time.Millisecond

// BudgetAsk is the question a task's card shows while it waits at its
// budget.
type BudgetAsk struct {
	// AddMicros is what "Add more and continue" would add to the budget, in
	// millionths of a US dollar.
	AddMicros int64 `json:"add_micros"`
	// Why is the budget's refusal, in Keystone's words.
	Why string `json:"why"`
}

// BudgetAnswerBody is the body of POST chats/{id}/research/{research}/budget.
type BudgetAnswerBody struct {
	// Answer is "add", to raise the budget and go on, or "finish", to go on
	// without the calls the budget refuses.
	Answer string `json:"answer"`
}

// BudgetGate wraps the turn's gate. A call the budget of a research task's
// run refuses is held while the person is asked, and asked of inner again
// when they add to the budget. Every other call, and every other refusal,
// is inner's answer.
func BudgetGate(inner turn.Gate) turn.Gate {
	if inner == nil {
		return nil
	}
	return func(ctx context.Context, s *tenant.Store, turnID string, m models.Model, mostMicros int64) *seam.Error {
		for {
			refused := inner(ctx, s, turnID, m, mostMicros)
			if refused == nil || refused.Kind != seam.ErrSpendCap || s == nil {
				return refused
			}
			if !askAndWait(ctx, s, turnID, refused.Message) {
				return refused
			}
			// The budget was raised: the gate is asked again, and asks the
			// person again if this call still does not fit.
		}
	}
}

// askAndWait holds a refused call of a research task while its person is
// asked, and reports whether they added to the budget. It is false, at
// once, for a turn that is no research task's, a person who is not asked,
// and a task whose person already chose to finish.
func askAndWait(ctx context.Context, s *tenant.Store, turnID, why string) bool {
	id, requestID, ok := taskOfTurn(ctx, s, turnID)
	if !ok {
		return false
	}
	on, wait := askSettings(ctx, s)
	if !on {
		return false
	}
	asked := false
	err := inTx(ctx, s, func(tx *sql.Tx) error {
		state, waiting, err := readAsk(ctx, tx, id)
		if err != nil || state == askDeclined {
			return err
		}
		if !slices.Contains(waiting, requestID) {
			waiting = append(waiting, requestID)
		}
		asked = true
		return writeAsk(ctx, tx, id, askWaiting, waiting, why)
	})
	if err != nil || !asked {
		return false
	}
	deadline := time.Now().Add(wait)
	tick := time.NewTicker(askPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			leaveAsk(s, id, requestID, false)
			return false
		case <-tick.C:
		}
		state, waiting, err := readAsk(ctx, s.DB(), id)
		switch {
		case err != nil:
			if ctx.Err() == nil {
				leaveAsk(s, id, requestID, false)
			}
			return false
		case state == askDeclined:
			return false
		case !slices.Contains(waiting, requestID):
			return true // answered with more: this run's budget was raised
		case time.Now().After(deadline):
			leaveAsk(s, id, requestID, true)
			return false
		}
	}
}

// leaveAsk takes a call out of its task's ask. With decline, nobody
// answered in time, so the task finishes with what it has and does not ask
// again. Otherwise the ask ends only when no call is left waiting.
func leaveAsk(s *tenant.Store, id, requestID string, decline bool) {
	ctx := context.Background()
	_ = inTx(ctx, s, func(tx *sql.Tx) error {
		state, waiting, err := readAsk(ctx, tx, id)
		if err != nil || state != askWaiting {
			return err
		}
		waiting = slices.DeleteFunc(waiting, func(r string) bool { return r == requestID })
		switch {
		case decline:
			return writeAsk(ctx, tx, id, askDeclined, nil, "")
		case len(waiting) == 0:
			return writeAsk(ctx, tx, id, askNone, nil, "")
		}
		return writeAsk(ctx, tx, id, askWaiting, waiting, "")
	})
}

// taskOfTurn finds the research task a turn works for, and the request id
// of the run the turn was sent under: the task's own run, for its plan and
// its report, or a part's.
func taskOfTurn(ctx context.Context, s *tenant.Store, turnID string) (id, requestID string, ok bool) {
	err := s.DB().QueryRowContext(ctx, `SELECT r.id, t.request_id FROM turns t JOIN research r ON r.request_id = t.request_id WHERE t.id = ?1
		UNION ALL
		SELECT r.id, t.request_id FROM turns t JOIN subagents a ON a.request_id = t.request_id
			JOIN research r ON r.call_id = a.call_id AND r.work_chat_id = a.chat_id WHERE t.id = ?1
		LIMIT 1`, turnID).Scan(&id, &requestID)
	return id, requestID, err == nil
}

// askSettings reads whether the person is asked and how long a call waits.
// A setting that cannot be read asks nobody: the budget holds as it did.
func askSettings(ctx context.Context, s *tenant.Store) (bool, time.Duration) {
	reg, err := registry()
	if err != nil {
		return false, 0
	}
	on, err := tenantsettings.Get(ctx, s, reg, KeyBudgetAsk)
	if err != nil || strings.TrimSpace(on) != "true" {
		return false, 0
	}
	v, err := tenantsettings.Get(ctx, s, reg, KeyBudgetAskWait)
	if err != nil {
		return false, 0
	}
	wait, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil || wait <= 0 {
		return false, 0
	}
	return true, wait
}

// budgetAdd is what one answer adds to a task's budget, in millionths of a
// US dollar.
func budgetAdd(ctx context.Context, s *tenant.Store) (int64, error) {
	reg, err := registry()
	if err != nil {
		return 0, err
	}
	v, err := tenantsettings.Get(ctx, s, reg, KeyBudgetAdd)
	if err != nil {
		return 0, err
	}
	usd, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", KeyBudgetAdd, err)
	}
	n, err := unattended.Micros(usd)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be more than 0", KeyBudgetAdd)
	}
	return n, nil
}

type askQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type askExecer interface {
	askQueryer
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// readAsk reads a task's ask: its state and the request ids of the runs
// whose calls wait.
func readAsk(ctx context.Context, q askQueryer, id string) (string, []string, error) {
	var state, raw string
	if err := q.QueryRowContext(ctx, "SELECT budget_ask, budget_ask_waiting FROM research WHERE id = ?", id).Scan(&state, &raw); err != nil {
		return "", nil, err
	}
	var waiting []string
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &waiting); err != nil {
			return "", nil, fmt.Errorf("research task %s: its stored ask does not read: %w", id, err)
		}
	}
	return state, waiting, nil
}

// writeAsk keeps a task's ask. An empty why keeps the one it has.
func writeAsk(ctx context.Context, q askExecer, id, state string, waiting []string, why string) error {
	raw := ""
	if len(waiting) > 0 {
		b, err := json.Marshal(waiting)
		if err != nil {
			return err
		}
		raw = string(b)
	}
	_, err := q.ExecContext(ctx, `UPDATE research SET budget_ask = ?, budget_ask_waiting = ?,
		budget_ask_why = CASE WHEN ? = '' THEN budget_ask_why ELSE ? END WHERE id = ?`, state, raw, why, why, id)
	return err
}

// AnswerBudget answers a task's ask. With add, the task's budget is raised
// by agents.research_budget_add_usd, each run that waits gets an even share
// of it, and their calls go on. Without, the calls are refused and the task
// does not ask again. A task that is not asking is refused.
func (r *Runner) AnswerBudget(ctx context.Context, s *tenant.Store, chatID, id string, add bool) (Research, error) {
	j, err := getInChat(ctx, s, chatID, id)
	if err != nil {
		return Research{}, err
	}
	var more int64
	if add {
		if more, err = budgetAdd(ctx, s); err != nil {
			return Research{}, err
		}
	}
	err = inTx(ctx, s, func(tx *sql.Tx) error {
		state, waiting, err := readAsk(ctx, tx, j.ID)
		if err != nil {
			return err
		}
		if state != askWaiting || len(waiting) == 0 {
			return fmt.Errorf("%w: this research task is not waiting for an answer about its budget", errAnswered)
		}
		if !add {
			return writeAsk(ctx, tx, j.ID, askDeclined, nil, "")
		}
		each := more / int64(len(waiting))
		for _, requestID := range waiting {
			run, ok, err := unattended.ForRequest(ctx, tx, requestID)
			if err != nil {
				return err
			}
			if !ok {
				continue // a run that is gone has no call left to send
			}
			if err := unattended.SetBudget(ctx, tx, requestID, run.BudgetMicros+each); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE research SET budget_micros = budget_micros + ?, budget_added_micros = budget_added_micros + ? WHERE id = ?", more, more, j.ID); err != nil {
			return err
		}
		return writeAsk(ctx, tx, j.ID, askNone, nil, "")
	})
	if err != nil {
		return Research{}, err
	}
	if j, err = get(ctx, s.DB(), j.ID); err != nil {
		return Research{}, err
	}
	return r.show(ctx, s, j), nil
}

// withBudgetAsk puts a task's ask into what the API shows of it.
func (r *Runner) withBudgetAsk(ctx context.Context, s *tenant.Store, j row, out *Research) {
	if ended(j.stored) || j.budgetAsk != askWaiting {
		return
	}
	more, err := budgetAdd(ctx, s)
	if err != nil {
		return
	}
	out.BudgetAsk = &BudgetAsk{AddMicros: more, Why: j.budgetAskWhy}
	out.Waiting = true
	out.Progress = "At its budget: waiting for you"
}

func (r *Runner) answerBudget(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body BudgetAnswerBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	if body.Answer != "add" && body.Answer != "finish" {
		r.answer(w, req, c, fmt.Errorf("%w: the answer is add or finish", errInvalid))
		return
	}
	j, err := r.AnswerBudget(req.Context(), c.Store, req.PathValue("id"), req.PathValue("research"), body.Answer == "add")
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = errNoResearch
		}
		r.answer(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, j)
}
