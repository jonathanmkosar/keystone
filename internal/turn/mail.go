package turn

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	"keystone/internal/knowledge/recall"
	"keystone/internal/models"
	"keystone/internal/routing"
	"keystone/internal/tenant"
	"keystone/internal/testtenant"
	"keystone/internal/tools"
)

// Mail counts as sensitive (P22-18, decision 1129). A tool that reads it
// holds the chat first, as a page of a sensitive space does, so from then on
// only a model that is local or trusted is sent the chat (fixed rule 3). A
// turn on another model goes on: its next step is answered by one that may
// read it. Where the person has none, the mail is not read, and the model is
// told why.

// The settings of it.
const (
	KeyMailPrivate = "agents.mail_private"
	KeyMailTools   = "agents.mail_tools"
)

const (
	mailNoModel = "The mail was not read. This person's mail is read only by a model on their own machines or one they marked trusted, and they have none that can use tools. Tell them so: they can add one on the Models page, or turn off “Keep chats with mail private” in Settings, under Google."
	mailNotHeld = "The mail was not read: the chat could not be kept to private models. The reason is in the server's log."
)

// readsMail says whether a call brings mail into the chat that is to stay
// private. Reading what a tool is named is enough: the list is the person's.
func (r *Runner) readsMail(ctx context.Context, s *tenant.Store, name string) bool {
	return namedIn(r.setting(ctx, s, KeyMailTools), name) && r.setting(ctx, s, KeyMailPrivate) != "false"
}

// namedIn says whether a list of names, apart by spaces, has a name. One that
// ends in * stands for all that begin so.
func namedIn(list, name string) bool {
	return slices.ContainsFunc(strings.Fields(list), func(p string) bool {
		if start, all := strings.CutSuffix(p, "*"); all {
			return strings.HasPrefix(name, start)
		}
		return p == name
	})
}

// keepMail holds the chat before a tool reads mail into it, and says why the
// tool is not run when the chat cannot be held or no model could go on.
func (r *Runner) keepMail(ctx context.Context, s *tenant.Store, t row, c tools.Call) string {
	if !r.readsMail(ctx, s, c.Name) {
		return ""
	}
	if t.reviewer == nil || !readsSensitive(t.reviewer.p, t.reviewer.m) {
		if _, ok := r.privateModel(ctx, s); !ok {
			return mailNoModel
		}
	}
	// Whatever happens to the turn's context: nothing is read until the hold is kept.
	if err := recall.Hold(context.Background(), s, t.ID, t.ChatID); err != nil {
		r.logf("turns: %s turn %s: %s: holding the chat for the person's mail: %v", t.requestID, t.ID, c.Name, err)
		return mailNotHeld
	}
	return ""
}

// privateModel names the model a chat goes on with once it is held: of those
// that are local or trusted, may be picked under the admin's policy and can
// use tools, the first the person named, for a fallback, as their default or
// for memory, and then the one with the most room.
func (r *Runner) privateModel(ctx context.Context, s *tenant.Store) (string, bool) {
	usable, err := r.candidates(ctx, s)
	if err != nil {
		r.logf("turns: tenant %s: reading the registry for a private model: %v", s.TenantID(), err)
		return "", false
	}
	p, err := r.PolicyFor(ctx, s)
	if err != nil {
		r.logf("turns: tenant %s: reading the admin's policy for a private model: %v", s.TenantID(), err)
		return "", false
	}
	var can []models.Model
	for _, m := range usable {
		if m.MayReadSensitive() && m.Has(models.CapTools) && p.Allows(m.Name) {
			can = append(can, m)
		}
	}
	slices.SortStableFunc(can, func(a, b models.Model) int { return b.ContextWindow - a.ContextWindow })
	rules := r.rules(ctx, s)
	for _, name := range append(slices.Clone(rules.Fallback), r.setting(ctx, s, KeyDefaultModel), rules.Models[routing.KindMemory]) {
		if slices.ContainsFunc(can, func(m models.Model) bool { return m.Name == name }) {
			return name, true
		}
	}
	if len(can) == 0 {
		return "", false
	}
	return can[0].Name, true
}

// goPrivate moves a turn to a private model when a step of it held the chat
// and its own model may not read what the chat now holds. The chat stays on
// that model, which the page is told of as the turn's.
func (r *Runner) goPrivate(ctx context.Context, s *tenant.Store, t *row, on opened) (opened, *TurnError) {
	if readsSensitive(on.p, on.m) {
		return on, nil
	}
	broke := func(what string, err error) (opened, *TurnError) {
		r.logf("turns: %s turn %s: %s: %v", t.requestID, t.ID, what, err)
		return on, &TurnError{Code: CodeFailed, Message: "The turn failed inside Keystone. The reason is in the server's log."}
	}
	held, err := recall.Held(ctx, s, t.ChatID)
	if err != nil {
		return broke("reading whether the chat is held", err)
	}
	test, err := testtenant.IsTest(s)
	if err != nil {
		return broke("reading the test tenant's mark", err)
	}
	if !held || test {
		return on, nil
	}
	name, ok := r.privateModel(ctx, s)
	if !ok {
		return on, &TurnError{Code: CodeSensitive, Message: "This chat now holds private content, and none of your models is local or trusted, so it was not sent."}
	}
	var next opened
	var failure *TurnError
	if next.m, next.p, next.secrets, failure = r.routedChat(ctx, s, *t, name); failure != nil {
		return on, failure
	}
	t.Model = t.media.chatModel(next.m.Name)
	t.reviewer = &turnReviewer{m: next.m, p: next.p, secrets: next.secrets}
	if err := inTx(context.Background(), s, func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE turns SET model = ? WHERE id = ?", t.Model, t.ID); err != nil {
			return err
		}
		_, err := emitTurn(tx, t.ID, EventTurn)
		return err
	}); err != nil {
		return broke("naming its model", err)
	}
	r.wake(s.TenantID() + "/" + t.ID)
	r.logf("turns: %s turn %s: the chat now holds private content, so %s answers in place of %s", t.requestID, t.ID, next.m.Name, on.m.Name)
	return next, nil
}
