package guard

import (
	"errors"
	"testing"
)

// The words as agents.browser_ask_words ships them, for the tests.
var testAskWords = []string{"buy", "purchase", "pay", "checkout", "place order", "book", "reserve", "subscribe", "sign up", "register", "apply", "send", "post", "publish", "submit", "delete", "remove", "drop", "cancel", "unsubscribe", "trade", "transfer", "confirm"}

// A stand-in flight search: a form that sends with get, a place field, a
// date in a picker and a Search button. Every name and place is invented.
var (
	searchFields = []Element{
		{Tag: "input", Type: "text", Name: "from", Label: "Where from?", Editable: true},
		{Tag: "input", Type: "text", Name: "to", Label: "Where to?", Editable: true},
		{Tag: "input", Type: "date", Name: "depart", Label: "Departing", Editable: true},
	}
	whereFrom  = Element{Tag: "input", Type: "text", Name: "from", Label: "Where from?", Editable: true, InForm: true, FormMethod: "get", FormFields: searchFields[1:]}
	dateCell   = Element{Tag: "button", Type: "button", Role: "gridcell", Label: "4 December 2026", Text: "4"}
	searchGo   = Element{Tag: "button", Type: "submit", Label: "Search", Text: "Search", InForm: true, FormMethod: "get", FormFields: searchFields}
	travellers = Element{Tag: "select", Name: "adults", Label: "Travellers"}
)

func move(a Action, e Element, text, site string) Move {
	return Move{Action: a, Element: e, Readable: true, Text: text, SignedIn: site, AskWords: testAskWords, Names: []string{"Rowan Testperson"}}
}

func TestBrowsingRunsOnASiteNotSignedIn(t *testing.T) {
	for name, m := range map[string]Move{
		"a city typed into Where from?": move(Type, whereFrom, "Port Mercy", ""),
		"a date typed":                  move(Type, whereFrom, "2026-12-04", ""),
		"a number of travellers typed":  move(Type, whereFrom, "2 adults, 10:30", ""),
		"a date in the picker":          move(Click, dateCell, "", ""),
		"the Search button":             move(Click, searchGo, "", ""),
		"a list of travellers":          move(Click, travellers, "", ""),
		"a link":                        move(Click, Element{Tag: "a", Label: "Fares", Text: "Fares", Href: "https://harbour.example/fares", HrefAttr: "/fares"}, "", ""),
		"show more":                     move(Click, Element{Tag: "button", Type: "button", Text: "Show more"}, "", ""),
		"a sort":                        move(Click, Element{Tag: "button", Type: "button", Text: "Cheapest first", HasPopup: "listbox"}, "", ""),
		"an element with no words":      move(Click, Element{Tag: "div", Role: "button"}, "", ""),
		"a page that says it is a buy":  move(Click, Element{Tag: "button", Type: "button", Text: "Next"}, "", ""),
		"an unread element, not signed": {Action: Click, AskWords: testAskWords},
		"a booking site's search box":   move(Type, Element{Tag: "input", Type: "search", Label: "Search bookings", Editable: true}, "Port Mercy", ""),
	} {
		if j := Judge(m); !j.Browsing() {
			t.Errorf("%s asks: %+v", name, j)
		}
	}
}

func TestBuyingBookingSendingAndDeletingAsk(t *testing.T) {
	for name, c := range map[string]struct {
		e    Element
		word string
	}{
		"Book":               {Element{Tag: "button", Type: "submit", Text: "Book", InForm: true, FormMethod: "post"}, "book"},
		"Complete booking":   {Element{Tag: "button", Text: "Complete booking"}, "book"},
		"Buy now":            {Element{Tag: "button", Text: "Buy now"}, "buy"},
		"Proceed to payment": {Element{Tag: "a", Text: "Proceed to payment", Href: "https://harbour.example/pay", HrefAttr: "/pay"}, "pay"},
		"Check out":          {Element{Tag: "button", Text: "Check out"}, "checkout"},
		"Delete":             {Element{Tag: "button", Label: "Delete"}, "delete"},
		"Send":               {Element{Tag: "input", Type: "submit", Value: "Send"}, "send"},
		"a link Remove":      {Element{Tag: "a", Text: "Remove", Href: "https://harbour.example/x", HrefAttr: "/x"}, "remove"},
		"a titled icon":      {Element{Tag: "button", Title: "Sign up for fares"}, "sign up"},
		"Signup":             {Element{Tag: "button", Text: "Signup"}, "sign up"},
		"Place order":        {Element{Tag: "button", Text: "Place  Order"}, "place order"},
		"Unsubscribe":        {Element{Tag: "button", Text: "Unsubscribe"}, "unsubscribe"},
	} {
		j := Judge(move(Click, c.e, "", ""))
		if j.Kind != AskWords || j.Word != c.word {
			t.Errorf("%s: %+v, and it must ask with the word %q", name, j, c.word)
		}
	}
	// Whole words only.
	for _, words := range []string{"Facebook page", "Bookmark", "Postcode lookup", "Payload", "Sendai fares"} {
		if w := AskWord(words, testAskWords); w != "" {
			t.Errorf("%q matched %q", words, w)
		}
	}
}

func TestPersonalDataAsks(t *testing.T) {
	field := Element{Tag: "input", Type: "text", Label: "Notes", Editable: true}
	for text, want := range map[string]string{
		"rowan.testperson@example.org": DataEmail,
		"+1 555 010 0142":              DataPhone,
		"(555) 010-0142":               DataPhone,
		"4000 1234 5678 9010":          DataNumber,
		"12 Lantern Lane":              DataAddress,
		"Rowan Testperson":             DataName,
		"for Testperson please":        DataName,
	} {
		if j := Judge(move(Type, field, text, "")); j.Kind != AskPersonal || j.What != want {
			t.Errorf("typing %q: %+v, and it must ask for a %s", text, j, want)
		}
	}
	for name, e := range map[string]Element{
		DataEmail:   {Tag: "input", Type: "email", Editable: true},
		DataPhone:   {Tag: "input", Type: "tel", Editable: true},
		DataBirth:   {Tag: "input", Type: "text", Label: "Date of birth", Editable: true},
		DataAddress: {Tag: "input", Autocomplete: "street-address", Editable: true},
		DataNumber:  {Tag: "input", Name: "passport_no", Label: "Passport number", Editable: true},
		DataName:    {Tag: "input", Name: "first_name", Editable: true},
	} {
		if j := Judge(move(Type, e, "Port Mercy", "")); j.Kind != AskPersonal || j.What != name {
			t.Errorf("typing into a field for a %s: %+v", name, j)
		}
	}
	// Sending a form that holds an email field asks, whatever its button says.
	contact := Element{Tag: "button", Text: "Go", InForm: true, FormMethod: "post", FormFields: []Element{
		{Tag: "textarea", Label: "Message", Editable: true}, {Tag: "input", Type: "email", Label: "Your email", Editable: true},
	}}
	if j := Judge(move(Click, contact, "", "")); j.Kind != AskPersonalForm || j.What != DataEmail {
		t.Errorf("sending a contact form: %+v", j)
	}
	// Dates, times, flight numbers and short numbers are not personal.
	for _, text := range []string{"2026-12-04", "04/12/2026", "10:30", "BA 0123", "2", "Gate 12", "1 250"} {
		if what := PersonalText(text, []string{"Rowan Testperson"}); what != "" {
			t.Errorf("%q reads as a %s", text, what)
		}
	}
}

func TestOnASignedInSiteOnlyLinksTabsAndSearchesBrowse(t *testing.T) {
	const site = "harbour.example"
	browse := map[string]Move{
		"a plain link":     move(Click, Element{Tag: "a", Text: "Berths", Href: "https://harbour.example/berths", HrefAttr: "/berths"}, "", site),
		"a tab":            move(Click, Element{Tag: "button", Type: "button", Role: "tab", Text: "Schedule"}, "", site),
		"a menu":           move(Click, Element{Tag: "button", Type: "button", HasPopup: "menu", Text: "More"}, "", site),
		"a search field":   move(Type, Element{Tag: "input", Type: "search", Editable: true}, "berth 7", site),
		"a searchbox":      move(Type, Element{Tag: "div", Role: "searchbox", Editable: true}, "berth 7", site),
		"a GET form field": move(Type, Element{Tag: "input", Type: "text", Editable: true, InForm: true, FormMethod: "get"}, "berth 7", site),
	}
	for name, m := range browse {
		if j := Judge(m); !j.Browsing() {
			t.Errorf("%s asks on a signed-in site: %+v", name, j)
		}
	}
	ask := map[string]Move{
		"a Search button of a POST form": move(Click, Element{Tag: "button", Type: "submit", Text: "Search", InForm: true, FormMethod: "post"}, "", site),
		"a Search button of a GET form":  move(Click, Element{Tag: "button", Type: "submit", Text: "Search", InForm: true, FormMethod: "get"}, "", site),
		"an Add button":                  move(Click, Element{Tag: "button", Type: "button", Text: "Add"}, "", site),
		"a script's link":                move(Click, Element{Tag: "a", Text: "Swap", Href: "https://harbour.example/#", HrefAttr: "#"}, "", site),
		"a link dressed as a button":     move(Click, Element{Tag: "a", Role: "button", Text: "Move", Href: "https://harbour.example/m", HrefAttr: "/m"}, "", site),
		"a tab that sends its form":      move(Click, Element{Tag: "button", Role: "tab", Text: "Week 3", InForm: true}, "", site),
		"a checkbox":                     move(Click, Element{Tag: "input", Type: "checkbox", Label: "Starter"}, "", site),
		"typing into a POST form":        move(Type, Element{Tag: "input", Type: "text", Editable: true, InForm: true, FormMethod: "post"}, "berth 7", site),
		"typing into a lone field":       move(Type, Element{Tag: "input", Type: "text", Editable: true}, "berth 7", site),
		"an unread element":              {Action: Click, SignedIn: site, AskWords: testAskWords},
	}
	for name, m := range ask {
		j := Judge(m)
		if j.Browsing() || (j.Kind != AskSignedIn && j.Kind != AskUnread) || j.Site != site {
			t.Errorf("%s browses or asks the wrong way on a signed-in site: %+v", name, j)
		}
	}
	// Words still ask first there, and a link's words are its own.
	if j := Judge(move(Click, Element{Tag: "a", Text: "Drop player", Href: "https://harbour.example/drop", HrefAttr: "/drop"}, "", site)); j.Kind != AskWords {
		t.Errorf("a link that says Drop on a signed-in site: %+v", j)
	}
}

func TestBrowsingSendsNothingToASignedInSite(t *testing.T) {
	keep := []string{"harbour.example"}
	if err := CheckRequest(Request{URL: "https://www.harbour.example/roster", Method: "POST", Sending: true, Keep: keep}, nil); !errors.Is(err, ErrBrowseSends) {
		t.Errorf("a browsing click sent a form to a signed-in site: %v", err)
	}
	if err := CheckRequest(Request{URL: "https://fares.example/search", Method: "POST", Sending: true, Keep: keep}, nil); err != nil {
		t.Errorf("a browsing click could not send a search to a site not signed in: %v", err)
	}
	if err := CheckRequest(Request{URL: "https://harbour.example/berths", Method: "GET", Sending: true, Keep: keep}, nil); err != nil {
		t.Errorf("a browsing click could not open a signed-in site's page: %v", err)
	}
	if err := CheckRequest(Request{URL: "https://harbour.example/roster", Method: "POST", Sending: true}, nil); err != nil {
		t.Errorf("an approved click could not send: %v", err)
	}
}

func TestOnlyClicksAndTypingAreJudged(t *testing.T) {
	for _, a := range []Action{Open, Read, Screenshot, Back, "drag"} {
		if j := Judge(Move{Action: a, Readable: true}); j.Browsing() {
			t.Errorf("%s was judged as browsing", a)
		}
	}
}
