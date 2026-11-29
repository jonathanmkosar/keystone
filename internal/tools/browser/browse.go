package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
	"github.com/jonathanmkosar/keystone/settings"
)

// Browsing freely (P10-11). A click or a typing that only browses is
// reading, not a side effect: the turn asks LookForCall what a call of
// browser_click or browser_type is, from the element as the person's
// browser describes it for the chat's page at that moment, and gives
// approval.Decide such a call as one that reads. guard.Judge is the rule.
// The answer is noted for the call; the tool's ReadsOnly hook lets tools.Run
// pass only a call noted as browsing, and the tool judges the element again
// just before it acts and refuses a noted call that no longer browses. While
// a browsing call runs, the page may send nothing to a signed-in site.
// agents.browser_browse_free off brings back P10-03's rule: every click and
// typing asks once the chat has read a page.

// The settings.
const (
	// KeyBrowseFree is the person's switch, on as shipped.
	KeyBrowseFree = "agents.browser_browse_free"
	// KeyAskWords are the words that make a click ask, for the install.
	KeyAskWords = "agents.browser_ask_words"
)

// Look is what the turn is told of one call of browser_click or
// browser_type.
type Look struct {
	// Browses says the call only browses: it goes to approval.Decide as one
	// that reads.
	Browses bool
	// Why says in plain words why a call that does not browse asks, for
	// the approval card. Empty with agents.browser_browse_free off, and for
	// a call that browses.
	Why string
	// Kind is guard.Judge's kind, or empty when nothing was judged.
	Kind string
}

// browseNote is a call as the turn judged it: whether it browses, and what
// the tool judges it with again before it acts.
type browseNote struct {
	browses bool
	words   []string
	names   []string
}

// LookForCall says what one call of browser_click or browser_type is, from
// the page the person's browser shows for the chat now, and notes it for
// the call. Any other tool, and a person whose agents.browser_browse_free is
// off, get the zero Look: the call is what its tool's flag says. r is the
// registry the browser's tools were added to.
func LookForCall(ctx context.Context, r *tools.Registry, s *tenant.Store, chatID, callID, tool string, input json.RawMessage) Look {
	if (tool != ClickName && tool != TypeName) || s == nil {
		return Look{}
	}
	p := poolOf(r)
	if p == nil {
		return Look{}
	}
	return p.LookForCall(ctx, s, chatID, callID, tool, input)
}

// LookForCall is the package's LookForCall for this pool's browsers.
func (p *Pool) LookForCall(ctx context.Context, s *tenant.Store, chatID, callID, tool string, input json.RawMessage) Look {
	key := decidedKey(s.TenantID(), chatID, callID)
	p.mu.Lock()
	delete(p.browsed, key)
	p.mu.Unlock()
	if (tool != ClickName && tool != TypeName) || !p.browseFree(ctx, s) {
		return Look{}
	}
	var x args
	if json.Unmarshal(input, &x) != nil {
		return Look{} // a call that does not read is decided as its tool's flag says
	}
	note := browseNote{words: p.askWords(), names: p.names(s)}
	m := guard.Move{Action: guard.Click, Text: x.Text, AskWords: note.words, Names: note.names}
	if tool == TypeName {
		m.Action = guard.Type
	}
	if sess := p.existing(s.TenantID()); sess != nil {
		sess.mu.Lock()
		if sess.b != nil && sess.view == nil && sess.owner == chatID {
			pctx, cancel := context.WithTimeout(ctx, p.o.PageTimeout)
			site, serr := pageSite(pctx, sess)
			m.SignedIn = site
			if serr == nil && x.Element >= 1 {
				if e, err := sess.b.Element(pctx, x.Element); err == nil {
					m.Element, m.Readable = e, true
				}
			}
			cancel()
		}
		sess.mu.Unlock()
	}
	j := guard.Judge(m)
	note.browses = j.Browsing()
	p.mu.Lock()
	if len(p.browsed) > 4096 {
		p.browsed = map[string]browseNote{}
	}
	p.browsed[key] = note
	p.mu.Unlock()
	return Look{Browses: j.Browsing(), Why: WhyAsks(j), Kind: j.Kind}
}

// browsesNoted is browser_click's and browser_type's ReadsOnly: true only
// for a call the turn noted as browsing.
func (p *Pool) browsesNoted(in tools.Input) bool {
	if in.Store == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	n, ok := p.browsed[decidedKey(in.Store.TenantID(), in.ChatID, in.CallID)]
	return ok && n.browses
}

// takeBrowse returns how the turn judged a call, and forgets it.
func (p *Pool) takeBrowse(tenantID, chatID, callID string) (browseNote, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	k := decidedKey(tenantID, chatID, callID)
	n, ok := p.browsed[k]
	delete(p.browsed, k)
	return n, ok
}

// stillBrowses judges a call noted as browsing again, from the element as
// the browser describes it now, just before the tool acts. A call that no
// longer browses is refused: the person was not asked about it.
func (p *Pool) stillBrowses(ctx context.Context, c *call, a guard.Action, n browseNote) error {
	m := guard.Move{Action: a, Text: c.args.Text, SignedIn: c.site, AskWords: n.words, Names: n.names}
	if c.args.Element >= 1 {
		if e, err := c.b.Element(ctx, c.args.Element); err == nil {
			m.Element, m.Readable = e, true
		}
	}
	c.note = n
	return judgedAgain(guard.Judge(m))
}

// stillBrowsingAt judges a browsing typing once more, with the field as it
// has the focus: a page that changes a field as it is focused is caught.
// A call that was not judged to browse is not judged here.
func (c *call) stillBrowsingAt(focused guard.Element) error {
	if !c.browsing {
		return nil
	}
	m := guard.Move{Action: guard.Type, Element: focused, Readable: true, Text: c.args.Text, SignedIn: c.site, AskWords: c.note.words, Names: c.note.names}
	return judgedAgain(guard.Judge(m))
}

// judgedAgain refuses a call noted as browsing that no longer does.
func judgedAgain(j guard.Judgement) error {
	if j.Browsing() {
		return nil
	}
	return fmt.Errorf("the page changed after this call was judged to only browse, and now it does not (%s), so it was not made. Read the page again with browser_read; the next call asks the person", strings.TrimSuffix(lowerFirst(WhyAsks(j)), "."))
}

// WhyAsks says in plain words why a call that does not browse asks: the
// approval card's reason. Empty for a call that browses.
func WhyAsks(j guard.Judgement) string {
	switch j.Kind {
	case guard.Browses, "":
		return ""
	case guard.AskWords:
		return wordWhy(j.Word)
	case guard.AskPersonal:
		if j.What == guard.DataNumber {
			return "This types a card, account or identity number."
		}
		return "This types your " + j.What + "."
	case guard.AskPersonalForm:
		if j.What == guard.DataNumber {
			return "This sends a form that asks for a card, account or identity number."
		}
		return "This sends a form that asks for your " + j.What + "."
	case guard.AskSignedIn, guard.AskUnread:
		return fmt.Sprintf("This changes your account on %s, where the agent is signed in as you.", j.Site)
	}
	return "This may change something outside Keystone."
}

// wordWhy is the sentence for an ask word: the shipped words have their
// own, and a word the install added says it is on the list.
func wordWhy(w string) string {
	switch w {
	case "buy", "purchase", "checkout", "place order":
		return "This buys something."
	case "pay":
		return "This pays for something."
	case "book", "reserve":
		return "This books something."
	case "subscribe", "sign up", "register":
		return "This signs you up for something."
	case "apply":
		return "This sends an application."
	case "send", "submit":
		return "This sends something."
	case "post", "publish":
		return "This posts something."
	case "delete":
		return "This deletes something."
	case "remove":
		return "This removes something."
	case "drop":
		return "This drops something."
	case "cancel":
		return "This cancels something."
	case "unsubscribe":
		return "This unsubscribes you from something."
	case "trade":
		return "This makes a trade."
	case "transfer":
		return "This transfers something."
	case "confirm":
		return "This confirms something."
	}
	return fmt.Sprintf("This presses something that says “%s”, a word that asks first.", w)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// ParseWords reads a list of words as agents.browser_ask_words holds it:
// separated by commas, semicolons or new lines, each a word or a few, in
// lower case, with spaces made single. Empty entries are dropped.
func ParseWords(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\r' }) {
		if w := strings.ToLower(strings.Join(strings.Fields(f), " ")); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// askWords are the pool's ask words, or the setting's shipped value when
// the options give none.
func (p *Pool) askWords() []string {
	if len(p.o.AskWords) > 0 {
		return p.o.AskWords
	}
	regOnce.Do(func() { reg, regErr = settings.Registry() })
	if regErr == nil {
		if st, ok := settings.Lookup(reg, KeyAskWords); ok {
			return ParseWords(st.Default)
		}
	}
	return nil
}

// names are the person's own name, as their profile in the install holds
// it.
func (p *Pool) names(s *tenant.Store) []string {
	var n string
	switch {
	case p.o.PersonName != nil:
		n = p.o.PersonName(s)
	case p.o.Install != nil:
		for _, t := range p.o.Install.Tenants() {
			if t.ID == s.TenantID() {
				n = t.Name
			}
		}
	}
	if strings.TrimSpace(n) == "" {
		return nil
	}
	return []string{n}
}

// browseFree reads the person's switch. A switch that cannot be read is
// off: every click and typing then asks after outside content, as before.
func (p *Pool) browseFree(ctx context.Context, s *tenant.Store) bool {
	if p.o.BrowseFree != nil {
		return p.o.BrowseFree(ctx, s)
	}
	regOnce.Do(func() { reg, regErr = settings.Registry() })
	if regErr != nil {
		return false
	}
	v, err := tenantsettings.Get(ctx, s, reg, KeyBrowseFree)
	if err != nil {
		return false
	}
	on, err := strconv.ParseBool(strings.TrimSpace(v))
	return err == nil && on
}
