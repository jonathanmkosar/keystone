package turn

import (
	"context"
	"errors"
	"time"

	"keystone/internal/knowledge/recall"
	"keystone/internal/models"
	"keystone/internal/money"
	"keystone/internal/moneyapi"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
)

// read_money in a turn (phase 30, decision 1105). A person's accounts are
// kept as content from a sensitive space is (fixed rule 3): unless they let
// hosted models read them (money.hosted_models), the tool is made only for
// a call whose whole route is local or trusted, and a chat that has read
// them is held to such models before the model sees a word. So, like the
// knowledge lookups, it is made for each call and is not in the server's
// registry. A person with no account is offered nothing.

// moneyKept is what a model that may not read the person's money is told,
// so that it says why instead of guessing.
const moneyKept = "This person's bank and card accounts are in Keystone, and this chat's model may not read them. If they ask about their money, say that a chat on a local model can answer, or that “Hosted models may read your money” in Settings lets this one."

// withMoney adds read_money to what one model call offers, or the words
// that say why it is not there.
func (r *Runner) withMoney(ctx context.Context, s *tenant.Store, t row, p seam.Provider, m models.Model, offered []seam.Tool, system string) ([]seam.Tool, string) {
	made, kept := r.moneyTool(ctx, s, t, p, m)
	switch {
	case kept:
		return offered, withRule(system, moneyKept)
	case !made:
		return offered, system
	}
	for _, d := range offered {
		if d.Name == moneyapi.ToolName {
			return offered, system
		}
	}
	return append(offered, seam.Tool{Name: moneyapi.ToolName, Description: moneyapi.ToolDescription, InputSchema: moneyapi.ToolSchema}), system
}

// moneyTool makes read_money for one call and keeps it on the turn. made
// says it is offered, and kept that the person has accounts this call's
// route may not read.
func (r *Runner) moneyTool(ctx context.Context, s *tenant.Store, t row, p seam.Provider, m models.Model) (made, kept bool) {
	tr := t.recalled
	if tr == nil || r.o.Tools == nil || !m.Has(models.CapTools) || !r.toolsOn(ctx, s) {
		return false, false
	}
	has, err := money.Has(ctx, s)
	if err != nil {
		r.logf("turns: %s turn %s: reading whether there are accounts, so %s is not offered: %v", t.requestID, t.ID, moneyapi.ToolName, err)
	}
	if err != nil || !has || r.withholder(ctx, s, t)(moneyapi.ToolName) != "" {
		return false, false
	}
	mine, err := moneyapi.ReadPerson(ctx, s)
	if err != nil {
		r.logf("turns: %s turn %s: reading the money settings, so %s is not offered: %v", t.requestID, t.ID, moneyapi.ToolName, err)
		return false, false
	}
	if !mine.Hosted && !readsSensitive(p, m) {
		return false, true
	}
	if tr.chats == nil {
		tr.chats = map[string]tools.Tool{}
	}
	tr.chats[moneyapi.ToolName] = r.readMoney(t, !mine.Hosted)
	pols, _ := r.toolPolicies(ctx, s)
	return pols[moneyapi.ToolName] != approval.Never, false // kept, so a call made anyway is refused by its policy
}

// clock is the time, on the clock the runner was made with.
func (r *Runner) clock() time.Time {
	if r.o.Clock != nil {
		return r.o.Clock()
	}
	return time.Now()
}

func (r *Runner) readMoney(t row, hold bool) tools.Tool {
	return tools.Tool{
		Name: moneyapi.ToolName, Description: moneyapi.ToolDescription, InputSchema: moneyapi.ToolSchema,
		ReadOnly: true, // and not Inside: payees and notes are other people's words
		Run: func(ctx context.Context, in tools.Input) (string, error) {
			text, err := moneyapi.Tell(ctx, in.Store, in.Args, r.clock())
			if errors.Is(err, moneyapi.ErrAsk) {
				return "", err
			}
			if err != nil {
				if ctx.Err() == nil {
					r.logf("turns: %s turn %s: %s: %v", t.requestID, t.ID, moneyapi.ToolName, err)
				}
				return "", errors.New("the person's accounts could not be read")
			}
			if hold {
				if err := recall.Hold(context.Background(), in.Store, t.ID, t.ChatID); err != nil {
					r.logf("turns: %s turn %s: holding the chat for the person's money: %v", t.requestID, t.ID, err)
					return "", errors.New("the chat could not be kept to local models, so nothing of the person's money was given")
				}
			}
			return text, nil
		},
	}
}
