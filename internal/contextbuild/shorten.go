package contextbuild

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"keystone/internal/seam"
)

// shortenEarlier returns the branch with the long tool results of the turns
// before the current one cut to most characters, each with a line that says
// so (decision 1099). A page read three messages ago is seldom needed whole,
// and a local model reads every token of it again on each call.
//
// The current turn is never touched, so what a running turn has sent stays
// the same bytes from step to step and a provider's cache holds. An earlier
// turn is cut the same way every time, for the same reason. Results of the
// tools in whole are left as they are, and so is anything that is not text.
//
// messages is not changed: the chat keeps every result in full.
func shortenEarlier(messages []seam.Message, most int, whole []string) []seam.Message {
	turns := Turns(messages)
	if most <= 0 || len(turns) < 2 {
		return messages
	}
	names := map[string]string{} // a call's id to its tool
	out := messages
	cloned := false
	for i := range messages[:turns[len(turns)-1][0]] {
		for j, b := range messages[i].Blocks {
			if b.Type == seam.BlockToolCall {
				names[b.ID] = b.Name
			}
			if b.Type != seam.BlockToolResult || slices.Contains(whole, names[b.ID]) {
				continue
			}
			short, cut := shortenResult(b.Content, most)
			if !cut {
				continue
			}
			if !cloned {
				out, cloned = slices.Clone(messages), true
			}
			if &out[i].Blocks[0] == &messages[i].Blocks[0] {
				out[i].Blocks = slices.Clone(messages[i].Blocks)
			}
			out[i].Blocks[j].Content = short
		}
	}
	return out
}

// shortenResult cuts one result's text to most characters in all.
func shortenResult(content []seam.Block, most int) ([]seam.Block, bool) {
	total := 0
	for _, b := range content {
		if b.Type == seam.BlockText {
			total += utf8.RuneCountInString(b.Text)
		}
	}
	if total <= most {
		return content, false
	}
	out := make([]seam.Block, 0, len(content)+1)
	left := most
	for _, b := range content {
		if b.Type == seam.BlockText {
			if left == 0 {
				continue
			}
			if n := utf8.RuneCountInString(b.Text); n > left {
				b.Text = string([]rune(b.Text)[:left])
				left = 0
			} else {
				left -= n
			}
		}
		out = append(out, b)
	}
	return append(out, seam.Block{Type: seam.BlockText, Text: fmt.Sprintf(
		"[Shortened by Keystone: the first %d of %d characters of a result from an earlier message. Call the tool again if you need the rest or how it is now.]", most, total)}), true
}
