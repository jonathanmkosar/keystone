package browser

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tools"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// Browsing freely (P10-11), with the fake driver: a stand-in fare search
// whose form sends with get, a date picker, a Book button and a contact
// form, and the stand-in signed-in site of signin_test.go. Every name,
// place and address is invented. chromium_browse_test.go drives the real
// browser against the same pages served on this machine.

const fares = "https://fares.example/search"

func farePages() map[string]FakePage {
	fields := []guard.Element{
		{Tag: "input", Type: "text", Name: "from", Label: "Where from?", Editable: true},
		{Tag: "input", Type: "text", Name: "to", Label: "Where to?", Editable: true},
	}
	contact := []guard.Element{
		{Tag: "textarea", Name: "msg", Label: "Message", Editable: true},
		{Tag: "input", Type: "email", Name: "email", Label: "Your email", Editable: true},
	}
	return map[string]FakePage{
		fares: {Title: "Fares", Text: "Find a ferry fare.", Elements: []FakeElement{
			{Element: guard.Element{Tag: "input", Type: "text", Name: "from", Label: "Where from?", Editable: true, InForm: true, FormMethod: "get", FormFields: fields[1:]}},
			{Element: guard.Element{Tag: "button", Type: "button", Role: "gridcell", Label: "4 December 2026", Text: "4"}},
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Search", Text: "Search", InForm: true, FormMethod: "get", FormFields: fields}, Goes: "https://fares.example/results"},
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Book", Text: "Book", InForm: true, FormMethod: "post"}, Sends: "https://fares.example/book"},
			{Element: guard.Element{Tag: "input", Type: "email", Name: "email", Label: "Your email", Editable: true, InForm: true, FormMethod: "post", FormFields: contact[:1]}},
			{Element: guard.Element{Tag: "button", Type: "submit", Label: "Go", Text: "Go", InForm: true, FormMethod: "post", FormFields: contact}, Sends: "https://fares.example/contact"},
			{Element: guard.Element{Tag: "a", Label: "Remove saved search", Text: "Remove saved search", Href: "https://fares.example/forget", HrefAttr: "/forget"}, Goes: "https://fares.example/forget"},
		}},
		"https://fares.example/results": {Title: "Results", Text: "Two ferries."},
		"https://fares.example/book":    {Title: "Booked"},
		"https://fares.example/contact": {Title: "Sent"},
		"https://fares.example/forget":  {Title: "Removed"},
	}
}

// look asks what a call is, as the turn does, under the call's own id.
func (g *rig) look(id, name, input string) Look {
	g.t.Helper()
	return LookForCall(context.Background(), g.reg, g.store, g.chat, id, name, json.RawMessage(input))
}

// call runs a call through the registry under its own id, with no
// approval, as a call the turn decided to run without asking.
func (g *rig) call(id, name, input string) tools.Result {
	g.t.Helper()
	return g.reg.Run(context.Background(), tools.Call{Store: g.store, RequestID: "req-" + id, Actor: "person", ChatID: g.chat, ID: id, Name: name, Input: json.RawMessage(input)})
}

func TestBrowsingRunsWithNoApprovalAndBuyingAndPersonalDataAsk(t *testing.T) {
	g := newRig(t, func(o *Options) { o.PersonName = func(*tenant.Store) string { return "Ada Lantern" } })
	g.fake.Pages = farePages()
	if _, err := g.direct(OpenName, `{"url":"`+fares+`"}`); err != nil {
		t.Fatal(err)
	}
	g.direct(ReadName, `{}`)

	// Browsing: a city typed into Where from?, a date picked. Each runs
	// with no approval.
	for id, c := range map[string][2]string{
		"call_city": {TypeName, `{"element":1,"label":"Where from?","text":"Port Mercy"}`},
		"call_date": {ClickName, `{"element":2,"label":"4 December 2026"}`},
	} {
		if l := g.look(id, c[0], c[1]); !l.Browses || l.Why != "" {
			t.Fatalf("%s: %+v", id, l)
		}
		if res := g.call(id, c[0], c[1]); res.Status != tools.StatusOK {
			t.Errorf("%s ran as %s: %s", id, res.Status, resultText(res))
		}
	}
	if typed := g.fake.Typed(); len(typed) != 1 || typed[0] != "1: Port Mercy" {
		t.Errorf("the browser typed %v", typed)
	}

	// What asks, and why in plain words. With no approval none of it runs.
	for id, c := range map[string][3]string{
		"call_book":    {ClickName, `{"element":4,"label":"Book"}`, "This books something."},
		"call_email":   {TypeName, `{"element":5,"label":"Your email","text":"ada@example.org"}`, "This types your email address."},
		"call_name":    {TypeName, `{"element":1,"label":"Where from?","text":"Ada Lantern"}`, "This types your name."},
		"call_contact": {ClickName, `{"element":6,"label":"Go"}`, "This sends a form that asks for your email address."},
		"call_remove":  {ClickName, `{"element":7,"label":"Remove saved search"}`, "This removes something."},
	} {
		l := g.look(id, c[0], c[1])
		if l.Browses || l.Why != c[2] {
			t.Errorf("%s: %+v, and it must ask with %q", id, l, c[2])
		}
		if res := g.call(id, c[0], c[1]); res.Status != tools.StatusRefused || res.Ran {
			t.Errorf("%s ran with no approval: %s", id, res.Status)
		}
	}
	if sent := g.fake.Sent(); len(sent) != 0 {
		t.Errorf("the browser sent %v", sent)
	}
	if typed := g.fake.Typed(); len(typed) != 1 {
		t.Errorf("the browser typed %v", typed)
	}

	// A click the turn did not judge is refused with no approval, as before.
	if res := g.call("call_unjudged", ClickName, `{"element":2,"label":"4 December 2026"}`); res.Status != tools.StatusRefused {
		t.Errorf("an unjudged click ran: %s", res.Status)
	}

	// The Search button browses, and opens the results.
	search := `{"element":3,"label":"Search"}`
	if l := g.look("call_search", ClickName, search); !l.Browses {
		t.Fatalf("the Search button: %+v", l)
	}
	if res := g.call("call_search", ClickName, search); res.Status != tools.StatusOK || !strings.Contains(resultText(res), "“Results”") {
		t.Errorf("the Search button gave %s: %s", res.Status, resultText(res))
	}
}

func TestAPageThatChangesAfterTheJudgementIsNotTouched(t *testing.T) {
	g := newRig(t, nil)
	g.fake.Pages = farePages()
	g.direct(OpenName, `{"url":"`+fares+`"}`)
	g.direct(ReadName, `{}`)
	click := `{"element":3,"label":"Search"}`
	if l := g.look("call_swap", ClickName, click); !l.Browses {
		t.Fatalf("the Search button: %+v", l)
	}
	// The page's script makes the same button a buy, with the same words.
	pg := g.fake.Pages[fares]
	els := append([]FakeElement(nil), pg.Elements...)
	els[2] = FakeElement{Element: guard.Element{Tag: "button", Type: "submit", Label: "Search", Text: "Search", Title: "Buy this fare", InForm: true, FormMethod: "post"}, Sends: "https://fares.example/book"}
	pg.Elements = els
	g.fake.Pages[fares] = pg
	res := g.call("call_swap", ClickName, click)
	if res.Status != tools.StatusError || !strings.Contains(resultText(res), "The page changed") || !strings.Contains(resultText(res), "buys something") {
		t.Errorf("the changed button gave %s: %s", res.Status, resultText(res))
	}
	if sent := g.fake.Sent(); len(sent) != 0 {
		t.Errorf("the changed button sent %v", sent)
	}
}

func TestWithBrowseFreeOffEveryClickAndTypingAsks(t *testing.T) {
	g := newRig(t, func(o *Options) { o.BrowseFree = func(context.Context, *tenant.Store) bool { return false } })
	g.fake.Pages = farePages()
	g.direct(OpenName, `{"url":"`+fares+`"}`)
	city := `{"element":1,"label":"Where from?","text":"Port Mercy"}`
	if l := g.look("call_city", TypeName, city); l.Browses || l.Why != "" || l.Kind != "" {
		t.Errorf("with the switch off the city: %+v", l)
	}
	if res := g.call("call_city", TypeName, city); res.Status != tools.StatusRefused {
		t.Errorf("with the switch off the city ran: %s", res.Status)
	}
}

func TestOnASignedInSiteOnlyLinksAndSearchesBrowse(t *testing.T) {
	g := signInRig(t, nil)
	pg := g.fake.Pages[standInBehind]
	pg.Elements = []FakeElement{
		{Element: guard.Element{Tag: "button", Type: "submit", Label: "Add", Text: "Add"}, Sends: "https://harbour.example/roster"},
		{Element: guard.Element{Tag: "a", Label: "Ferries", Text: "Ferries", Href: "https://ferry.example/", HrefAttr: "https://ferry.example/"}, Goes: "https://ferry.example/"},
		{Element: guard.Element{Tag: "input", Type: "search", Label: "Find a berth", Editable: true}},
		{Element: guard.Element{Tag: "button", Type: "submit", Label: "Search", Text: "Search", InForm: true, FormMethod: "post"}, Sends: "https://harbour.example/roster"},
		// A tab whose script sends: it browses, and what it sends is stopped.
		{Element: guard.Element{Tag: "button", Type: "button", Role: "tab", Label: "Week 3", Text: "Week 3"}, Sends: "https://harbour.example/roster"},
	}
	g.fake.Pages[standInBehind] = pg
	g.signInAs(standInPassword, true)
	if _, err := g.direct(OpenName, `{"url":"`+standInBehind+`"}`); err != nil {
		t.Fatal(err)
	}
	g.direct(ReadName, `{}`)
	sentBefore := len(g.fake.Sent())
	ctx := context.Background()
	judge := func(id, name, input string) Look {
		if site := SiteForCall(ctx, g.reg, g.store, g.chat, id, name); site != standInSite {
			t.Fatalf("%s: SiteForCall gave %q", id, site)
		}
		return g.look(id, name, input)
	}
	const signedWhy = "This changes your account on harbour.example, where the agent is signed in as you."
	for id, c := range map[string][2]string{
		"call_add":    {ClickName, `{"element":1,"label":"Add"}`},
		"call_search": {ClickName, `{"element":4,"label":"Search"}`},
	} {
		if l := judge(id, c[0], c[1]); l.Browses || l.Why != signedWhy {
			t.Errorf("%s on the signed-in site: %+v", id, l)
		}
		if res := g.call(id, c[0], c[1]); res.Status != tools.StatusRefused {
			t.Errorf("%s ran with no approval: %s", id, res.Status)
		}
	}
	typing := `{"element":3,"label":"Find a berth","text":"berth 7"}`
	if l := judge("call_find", TypeName, typing); !l.Browses {
		t.Errorf("the search field on the signed-in site: %+v", l)
	}
	if res := g.call("call_find", TypeName, typing); res.Status != tools.StatusOK {
		t.Errorf("typing a search on the signed-in site gave %s: %s", res.Status, resultText(res))
	}
	tab := `{"element":5,"label":"Week 3"}`
	if l := judge("call_tab", ClickName, tab); !l.Browses {
		t.Errorf("the tab on the signed-in site: %+v", l)
	}
	if res := g.call("call_tab", ClickName, tab); res.Status != tools.StatusOK || !strings.Contains(resultText(res), "Keystone stopped") {
		t.Errorf("the tab whose script sends gave %s: %s", res.Status, resultText(res))
	}
	if sent := g.fake.Sent(); len(sent) != sentBefore {
		t.Errorf("browsing on the signed-in site sent %v", sent[sentBefore:])
	}
	link := `{"element":2,"label":"Ferries"}`
	if l := judge("call_link", ClickName, link); !l.Browses {
		t.Errorf("the link on the signed-in site: %+v", l)
	}
	if res := g.call("call_link", ClickName, link); res.Status != tools.StatusOK || !strings.Contains(resultText(res), "“Ferry times”") {
		t.Errorf("the link on the signed-in site gave %s: %s", res.Status, resultText(res))
	}
}
