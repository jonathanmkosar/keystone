package anthropic

import (
	"strings"

	"keystone/internal/seam"
)

// The current models tie each thinking block to everything that came
// before it: the system blocks, the tools and the earlier messages. When
// any of that has changed, they refuse the request. Keystone changes it as
// a matter of course: a tool is loaded, a memory is recalled, an old turn
// no longer fits the window. So a request refused for that reason is sent
// once more, asking the API to leave out the blocks that no longer fit and
// keep the rest (decision 1086).

// bindingBeta is the anthropic-beta value that lets a request say what
// happens to such a block.
const bindingBeta = "thinking-binding-controls-2026-08-01"

// unbound reports whether a refusal is about a thinking block whose
// beginning has changed. The API gives it no type or code of its own, and
// says to match this sentence and nothing else of the message.
func unbound(fault *seam.Error) bool {
	return fault.Kind == seam.ErrInvalid && strings.Contains(fault.Message, "The block is bound to a different conversation")
}

// dropping adds the ask to a request's thinking. The API takes it only
// beside adaptive thinking, which is what the models that refuse this way
// do when a request says nothing, so a request that said nothing says that.
func dropping(t *wireThinking) *wireThinking {
	if t == nil {
		t = &wireThinking{Type: "adaptive"}
	}
	t.BlockBinding = &wireBinding{PrefixMismatch: "drop_block"}
	return t
}
