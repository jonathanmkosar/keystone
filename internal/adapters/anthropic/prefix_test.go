package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"keystone/internal/seam"
)

// boundMessage is the refusal as the API's documentation gives it.
const boundMessage = "messages.1.content.0: Invalid `signature` in `thinking` block. The block is bound to a different conversation. Remove the block, or set `thinking.block_binding.prefix_mismatch_behavior` to \"drop_block\"."

type sent struct {
	path, beta string
	body       map[string]any
}

// binding answers as a model that refuses changed beginnings does: a
// request that does not ask for the block to be dropped is refused with
// message. With always, every request is.
func binding(t *testing.T, message string, always bool) (*Provider, *[]sent) {
	t.Helper()
	var asks []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		s := sent{path: r.URL.Path, beta: r.Header.Get("Anthropic-Beta")}
		if err := json.Unmarshal(raw, &s.body); err != nil {
			t.Error(err)
		}
		asks = append(asks, s)
		if always || s.beta == "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]string{"type": "invalid_request_error", "message": message}})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/count_tokens") {
			io.WriteString(w, `{"input_tokens": 7}`)
			return
		}
		writeEvents(w, []json.RawMessage{
			json.RawMessage(`{"type":"message_start","message":{"usage":{"input_tokens":7,"output_tokens":1}}}`),
			json.RawMessage(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`),
			json.RawMessage(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello again."}}`),
			json.RawMessage(`{"type":"content_block_stop","index":0}`),
			json.RawMessage(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":3}}`),
			json.RawMessage(`{"type":"message_stop"}`),
		}, false)
	}))
	t.Cleanup(srv.Close)
	p, err := New(testEntry(srv.URL), testKey, testOptions())
	if err != nil {
		t.Fatal(err)
	}
	return p, &asks
}

// thoughtRequest carries an earlier reply's thinking back.
func thoughtRequest() seam.Request {
	req := textRequest("A test question.")
	req.Messages = append(req.Messages,
		seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{
			{Type: seam.BlockThinking, Text: "A test thought.", Signature: "sig-test-1"},
			{Type: seam.BlockText, Text: "A test answer."},
		}},
		seam.Message{Role: seam.RoleUser, Blocks: []seam.Block{{Type: seam.BlockText, Text: "Another test question."}}})
	return req
}

func TestThinkingThatNoLongerFitsIsDroppedAndTheReplyArrives(t *testing.T) {
	for name, thinking := range map[string]int{"thinking asked for": 4096, "nothing said about thinking": 0} {
		t.Run(name, func(t *testing.T) {
			p, asks := binding(t, boundMessage, false)
			waits := quiet(p)
			req := thoughtRequest()
			req.ThinkingTokens = thinking
			var text string
			err := p.Stream(context.Background(), req, func(e seam.Event) error {
				if e.Type == seam.EventError {
					t.Errorf("the refusal reached the chat: %v", e.Error)
				}
				text += e.Text
				return nil
			})
			if err != nil || text != "Hello again." {
				t.Fatalf("Stream gave %q, %v", text, err)
			}
			if len(*asks) != 2 || len(*waits) != 0 {
				t.Fatalf("%d requests and %d waits, not two requests at once", len(*asks), len(*waits))
			}
			first, second := (*asks)[0], (*asks)[1]
			if th, _ := first.body["thinking"].(map[string]any); first.beta != "" || th["block_binding"] != nil {
				t.Errorf("the first request already asked for a drop: %q %v", first.beta, th)
			}
			th, _ := second.body["thinking"].(map[string]any)
			how, _ := th["block_binding"].(map[string]any)
			if second.beta != bindingBeta || th["type"] != "adaptive" || how["prefix_mismatch_behavior"] != "drop_block" {
				t.Errorf("the second request asked %q %v", second.beta, th)
			}
			// Nothing else changes: what is dropped is the API's to choose.
			delete(first.body, "thinking")
			delete(second.body, "thinking")
			a, _ := json.Marshal(first.body)
			b, _ := json.Marshal(second.body)
			if !sameJSON(t, a, b) {
				t.Errorf("the second request changed more than thinking:\n%s\n%s", a, b)
			}
		})
	}
}

func TestACountIsAskedAgainTheSameWay(t *testing.T) {
	p, asks := binding(t, boundMessage, false)
	quiet(p)
	n, err := p.CountTokens(context.Background(), thoughtRequest())
	if err != nil || n != 7 || len(*asks) != 2 || (*asks)[1].beta != bindingBeta {
		t.Fatalf("CountTokens gave %d, %v after %d requests", n, err, len(*asks))
	}
}

func TestADropIsAskedForOnceAndOnlyForThatRefusal(t *testing.T) {
	for name, c := range map[string]struct {
		message string
		want    int
	}{
		"refused again":   {boundMessage, 2},
		"another refusal": {"messages.1.content.0: Invalid `signature` in `thinking` block", 1},
	} {
		t.Run(name, func(t *testing.T) {
			p, asks := binding(t, c.message, true)
			quiet(p)
			err := p.Stream(context.Background(), thoughtRequest(), func(seam.Event) error { return nil })
			var se *seam.Error
			if !errors.As(err, &se) || se.Kind != seam.ErrInvalid || len(*asks) != c.want {
				t.Errorf("Stream gave %v after %d requests, not %d", err, len(*asks), c.want)
			}
		})
	}
}
