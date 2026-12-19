package browser

import (
	"context"
	"regexp"
	"strings"

	"keystone/internal/chat"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tools"
	"keystone/internal/tools/browser/guard"
)

// Signing in with what the person wrote in the chat (P10-27, decision
// 1046). The owner gave his agent a user name and a password and asked it
// to sign in. browser_sign_in took neither: it could only raise a card for
// him to type them into again.
//
// The tool now takes a user name and a password. Keystone types them, by
// the rules it types a saved sign-in by: only on the named site's own
// pages, only into fields of the right kind. It takes them only when
//
//   - the chat's model is local or trusted, since the password passes
//     through it (decision 1042's rule for a key);
//   - the person themselves wrote that password in this chat, word for
//     word, and named the site: its domain, or its name as a word.
//
// The second is what approves the sign-in. A page can tell the agent to
// sign in somewhere; it cannot put the password and the site's name into
// the person's own messages. Anything short of both falls back to the
// sign-in card, which names the site and asks the person.
//
// A sign-in made this way is saved in the person's vault, as the card's
// Remember does, so that the next one needs nothing from the chat.

// minGiven is the shortest password taken from the chat. A shorter one
// stands in too many sentences to say the person wrote it as a password.
const minGiven = 6

// What the tool says when it does not take a password from the chat.
const (
	givenNotLocal = "This chat's model is not local or trusted, so Keystone took no password from it, and the person is asked on the sign-in card."
	givenNotSaid  = "The person did not themselves write that password and this site's name in this chat, so Keystone did not type it, and they are asked on the sign-in card."
	givenNotRead  = "What was given does not read as a user name and a password, so the person is asked on the sign-in card."
)

// localModel says whether the chat's latest turn runs on a model the
// person's registry marks local or trusted. A chat with no turn, a model
// that is not in the registry and anything that does not read are no.
func localModel(ctx context.Context, in tools.Input) bool {
	if in.Store == nil || in.ChatID == "" {
		return false
	}
	var name string
	if err := in.Store.DB().QueryRowContext(ctx, "SELECT model FROM turns WHERE chat_id = ? ORDER BY seq DESC LIMIT 1", in.ChatID).Scan(&name); err != nil || name == "" {
		return false
	}
	m, err := models.Get(ctx, in.Store, name)
	return err == nil && m.MayReadSensitive()
}

// siteWord is the word a person names a site by: the part of its main
// domain before the ending, when it is four letters or more. "google" for
// google.com and for accounts.google.com; "" for a name too short to tell
// from an ordinary word.
func siteWord(site string) string {
	main := guard.MainDomain(site)
	if main == "" {
		return ""
	}
	word, _, _ := strings.Cut(main, ".")
	if len(word) < 4 {
		return ""
	}
	return word
}

// personSaid says whether the person themselves wrote, in this chat, the
// password word for word and the site: its domain, or its word as a whole
// word, in any case. Only what they wrote is read: never a tool's result
// and never the model's own text, or a page could plant both.
func personSaid(s *tenant.Store, chatID, site, password string) bool {
	if s == nil || chatID == "" || password == "" {
		return false
	}
	path, err := chat.Path(s, chatID)
	if err != nil {
		return false
	}
	var word *regexp.Regexp
	if w := siteWord(site); w != "" {
		word = regexp.MustCompile(`(?i)(^|[^a-z0-9])` + regexp.QuoteMeta(w) + `([^a-z0-9]|$)`)
	}
	domain := strings.ToLower(site)
	gavePassword, namedSite := false, false
	for _, m := range path {
		if m.Role != seam.RoleUser || !wrote(m.Blocks) {
			continue
		}
		text := seam.Text(seam.Message{Role: m.Role, Blocks: m.Blocks})
		gavePassword = gavePassword || strings.Contains(text, password)
		namedSite = namedSite || strings.Contains(strings.ToLower(text), domain) || (word != nil && word.MatchString(text))
	}
	return gavePassword && namedSite
}

// take reads a user name and a password the call carries. With both, and
// the rules above met, they are what Keystone types. Otherwise the user
// name fills the card, and note says why the password was not taken.
func (sg *signing) take(ctx context.Context, username, password string) {
	username = strings.TrimSpace(username)
	if username == "" && password == "" {
		return
	}
	switch {
	case password == "":
		// A user name alone: it fills the card.
	case checkSignIn(username, password) != nil || len(password) < minGiven:
		sg.note = givenNotRead
	case !localModel(ctx, sg.in):
		sg.note = givenNotLocal
	case !personSaid(sg.in.Store, sg.in.ChatID, sg.site, password):
		sg.note = givenNotSaid
	default:
		sg.username, sg.password, sg.have, sg.remembered, sg.given = username, password, true, false, true
		return
	}
	if !sg.have && username != "" {
		sg.username = username
	}
}
