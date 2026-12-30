package turn

import (
	"context"
	"strings"
	"time"

	"keystone/internal/chat"
	"keystone/internal/knowledge/memory"
	"keystone/internal/state"
	"keystone/internal/tenant"
)

// This file keeps the goals and promises the memory pass heard in an
// exchange (P22-07). They are asked for in the pass's own call, so listening
// costs no call of its own, and internal/state reads and keeps them. The
// facts of the same answer stand by themselves: a promise that cannot be
// kept is in the log and changes nothing of the pass.

// The settings of listening for goals and promises, in settings/brief.json.
const (
	SettingFromChats   = "brief.from_chats"
	SettingStatePrompt = "brief.state_prompt"

	settingTimeZone = "agents.time_zone"
)

// heard keeps the goals and promises of a memory pass's answer.
func (r *Runner) heard(ctx context.Context, s *tenant.Store, t row, x memory.Exchange, answer string, sensitive bool) {
	if _, err := chat.Get(s, t.ChatID); err != nil {
		return // the chat was deleted while its pass ran, and leaves nothing behind it
	}
	zone := time.Local
	if name := strings.TrimSpace(r.setting(ctx, s, settingTimeZone)); name != "" {
		if z, err := time.LoadLocation(name); err == nil {
			zone = z
		}
	}
	list := state.Heard(answer, state.Where{Source: state.FromChat, ID: t.ChatID + "/" + t.ID, Said: x.At.In(zone), Sensitive: sensitive})
	if _, err := state.Keep(ctx, s, list, time.Now()); err != nil {
		r.logf("turns: %s turn %s: the goals and promises of the exchange were not kept: %v", t.requestID, t.ID, err)
	}
}
