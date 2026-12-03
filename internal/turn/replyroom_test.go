package turn

import (
	"context"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tenant"
)

func TestATurnsReplyRoomIsTheSmallerOfTheTwo(t *testing.T) {
	room := func(n int) *Runner {
		return &Runner{o: Options{ReplyRoom: func(context.Context, *tenant.Store, string) int { return n }}}
	}
	for _, c := range []struct {
		name                     string
		r                        *Runner
		maxOutput, thinking      int
		wantOutput, wantThinking int
	}{
		{"no hook keeps the person's limit", &Runner{}, 0, 0, 0, 0},
		{"a run's room under the model's own limit", room(16000), 0, 0, 16000, 0},
		{"a person's smaller limit stands", room(16000), 4000, 0, 4000, 0},
		{"a run's room under a person's larger limit", room(16000), 64000, 0, 16000, 0},
		{"no room of its own", room(0), 64000, 1000, 64000, 1000},
		{"thinking is kept under the room", room(16000), 0, 32000, 16000, 8000},
	} {
		if o, th := c.r.replyRoom(context.Background(), nil, "turn-1", c.maxOutput, c.thinking); o != c.wantOutput || th != c.wantThinking {
			t.Errorf("%s: %d and %d, want %d and %d", c.name, o, th, c.wantOutput, c.wantThinking)
		}
	}
}
