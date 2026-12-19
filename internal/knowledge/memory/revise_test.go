package memory

import (
	"errors"
	"strings"
	"testing"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/seam"
)

// Every person, place and fact in these tests is invented.

func answered(text string) seam.Response {
	return seam.Response{Message: seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockText, Text: text}}}}
}

func TestAModelsPageIsReadByItsThreeMarks(t *testing.T) {
	was := Draft{Title: "Bee Keeping", Summary: "Two hives at the allotment", Body: "- Keeps two hives"}
	for _, c := range []struct {
		name, answer string
		want         Draft
	}{
		{"as asked", "TITLE: Bee Keeping\nSUMMARY: Three hives at the allotment\nBODY:\n- Keeps three hives\n- Feeds syrup in October",
			Draft{"Bee Keeping", "Three hives at the allotment", "- Keeps three hives\n- Feeds syrup in October"}},
		{"in a fence, with words before", "Here is the page.\n\n```\nTITLE: Bees\nSUMMARY: The hives\nBODY:\n- Keeps three hives\n```",
			Draft{"Bees", "The hives", "- Keeps three hives"}},
		{"marks in bold and small letters", "**Title:** Bees\n**Summary:** The hives\n**Body:**\n## Hives\n\n- Three",
			Draft{"Bees", "The hives", "## Hives\n\n- Three"}},
		{"words on the mark's own line", "TITLE: Bees\nSUMMARY: The hives\nBODY: - Keeps three hives",
			Draft{"Bees", "The hives", "- Keeps three hives"}},
		{"no title and no opening line keeps them", "BODY:\n- Keeps three hives",
			Draft{"Bee Keeping", "Two hives at the allotment", "- Keeps three hives"}},
		{"an empty title keeps the old one", "TITLE:\nSUMMARY: The hives\nBODY:\n- Three",
			Draft{"Bee Keeping", "The hives", "- Three"}},
		{"a later line that says title is the page's own", "TITLE: Bees\nSUMMARY: The hives\nBODY:\n- Three\nTITLE: not a mark here",
			Draft{"Bees", "The hives", "- Three\nTITLE: not a mark here"}},
	} {
		got, err := Revised(answered(c.answer), was)
		if err != nil || got != c.want {
			t.Errorf("%s: read %+v, %v; want %+v", c.name, got, err, c.want)
		}
	}
	for name, answer := range map[string]string{
		"a poem":             "Two hives beside the allotment wall.",
		"nothing":            "",
		"marks and no words": "TITLE: Bees\nSUMMARY:\nBODY:\n",
	} {
		got, err := Revised(answered(answer), was)
		if !errors.Is(err, ErrRevised) || got != was {
			t.Errorf("%s: read %+v, %v; want the page as it was and ErrRevised", name, got, err)
		}
	}
}

func TestTheRequestShowsThePageAndTheAsk(t *testing.T) {
	o, problems := ReadReviseOptions(func(key string) string {
		return map[string]string{
			SettingRevisePrompt: "Write the page again.", SettingReviseMaxOutputTokens: "900",
			SettingReviseAskMaxChars: "40", SettingReviseTimeout: "30s",
		}[key]
	})
	if len(problems) != 0 || o.MaxOutputTokens != 900 || o.AskMaxChars != 40 || o.Timeout != 30*time.Second {
		t.Fatalf("the options read as %+v with %v", o, problems)
	}
	req := ReviseRequest(o, Draft{Title: "Bee Keeping", Summary: "Two hives", Body: "- Keeps two hives"}, "There are three now.")
	text := seam.Text(req.Messages[0])
	if len(req.Tools) != 0 || req.MaxOutputTokens != 900 || req.System[0].Text != "Write the page again." ||
		!strings.Contains(text, "TITLE: Bee Keeping\nSUMMARY: Two hives\nBODY:\n- Keeps two hives") || !strings.HasSuffix(text, "There are three now.") {
		t.Errorf("the request is %+v", req)
	}

	if ask, err := o.Ask("  There are three now.\r\n"); err != nil || ask != "There are three now." {
		t.Errorf("the ask read as %q, %v", ask, err)
	}
	if _, err := o.Ask(" \n "); !errors.Is(err, knowledge.ErrInvalid) {
		t.Errorf("an empty ask gave %v", err)
	}
	if _, err := o.Ask(strings.Repeat("x", 41)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a long ask gave %v", err)
	}

	// Settings that do not read take their fallbacks and are named.
	o, problems = ReadReviseOptions(func(string) string { return "" })
	if len(problems) != 4 || o.Prompt != "" || o.MaxOutputTokens != 4000 || o.AskMaxChars != 2000 || o.Timeout != 2*time.Minute {
		t.Errorf("empty settings read as %+v with %d problems", o, len(problems))
	}
}
