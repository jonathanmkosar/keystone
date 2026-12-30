package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"keystone/internal/api"
	"keystone/internal/audit"
	"keystone/internal/brief"
	"keystone/internal/chat"
	"keystone/internal/google"
	"keystone/internal/routing"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/turn"
)

// letterMost is the most of one message put into a chat about it.
const letterMost = 20000

// newBrief is what writes each person's morning brief (P22-09, P22-13):
// their own calendar and mail through the connectors they signed in, a
// model that is local or trusted, the chats and the notifier.
func (c Config) newBrief(log *api.Log) *brief.Keeper {
	o := c.Connectors
	o.Install = c.Install
	b := brief.Options{Install: c.Install, Config: c.Brief, Logf: log.Printf, Now: c.Clock,
		Agenda: o.Agenda, Notify: c.notifier.Func(), Off: c.viewOff()}
	b.Letter = func(ctx context.Context, s *tenant.Store, id string) (string, error) {
		a, clean, connected, err := o.GoogleReader(ctx, s, google.Gmail)
		if err != nil || !connected {
			return "", errors.Join(err, errors.New("Gmail is not connected"))
		}
		text, _, err := google.MailText(ctx, a, id, letterMost)
		sent, _ := json.Marshal(map[string]string{"id": id})
		e := audit.Entry{Kind: audit.KindTool, RequestID: audit.NewRequestID(), Actor: "brief", Action: "gmail_read_message", Outcome: audit.OutcomeOK,
			Sent: string(sent), Received: fmt.Sprintf(`{"characters":%d}`, len([]rune(text)))}
		if err != nil {
			err = clean(err)
			e.Outcome, e.Received = audit.OutcomeError, err.Error()
		}
		if _, aerr := audit.Append(ctx, s, e); aerr != nil {
			return "", fmt.Errorf("the read of a message could not be recorded: %w", aerr)
		}
		return text, err
	}
	return brief.New(b)
}

// bindBrief gives the brief what the runner does: a model call with no
// chat, and a chat about one line of it.
func (c Config) bindBrief() {
	ask := func(ctx context.Context, s *tenant.Store, req seam.Request) (seam.Response, error) {
		resp, _, err := c.runner.Aside(ctx, s, "brief", routing.KindBrief, req)
		return resp, err
	}
	open := func(ctx context.Context, s *tenant.Store, title, words, outside string, sensitive bool) (string, error) {
		ch, err := chat.Create(s)
		if err != nil {
			return "", err
		}
		if _, err = chat.Rename(s, c.Turns.Limits, ch.ID, title); err == nil {
			var raw [8]byte
			rand.Read(raw[:])
			blocks := []seam.Block{{Type: seam.BlockText, Text: words}}
			_, err = c.runner.Note(ctx, s.TenantID(), ch.ID, hex.EncodeToString(raw[:]), audit.NewRequestID(), "brief", blocks, turn.Carry{Outside: outside, Sensitive: sensitive})
		}
		if err != nil {
			_ = chat.Delete(s, ch.ID) // one refusal, and not an empty chat beside it
			return "", err
		}
		return ch.ID, nil
	}
	c.brief.Bind(ask, open)
}
