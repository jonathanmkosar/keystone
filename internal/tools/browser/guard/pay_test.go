package guard

import (
	"strings"
	"testing"
)

// Paying with a saved card (decision 1022): which field of a card form an
// element is, and where a card's value may be typed.
func TestACardFormsFieldsAreKnownByTheirNamesAndWords(t *testing.T) {
	in := func(typ, name, ac, label string) Element {
		return Element{Tag: "input", Type: typ, Name: name, Autocomplete: ac, Label: label, Editable: true}
	}
	cases := []struct {
		e    Element
		want CardField
		ok   bool
	}{
		{in("text", "x", "cc-number", ""), CardNumber, true},
		{in("tel", "cardnumber", "", "Card number"), CardNumber, true},
		{in("tel", "cvc", "", "Security code"), CardCVC, true},
		{in("password", "cvv", "", "CVV"), CardCVC, true},
		{in("text", "exp", "", "Expiry date (MM/YY)"), CardExpiry, true},
		{Element{Tag: "select", Name: "exp_month", Label: "Expiry month"}, CardExpMonth, true},
		{Element{Tag: "select", Name: "exp_year", Label: "Expiry year"}, CardExpYear, true},
		{in("text", "ccname", "", "Name on card"), CardName, true},
		{in("text", "zip", "", "Billing ZIP"), CardPostal, true},
		{in("password", "password", "", "Card number"), "", false},              // a hidden field that is not a code
		{in("hidden", "cardnumber", "", "Card number"), "", false},              // not a field one types into
		{Element{Tag: "select", Name: "card", Label: "Card number"}, "", false}, // a list is only a month or a year
		{Element{Tag: "input", Type: "text", Label: "Card number", Editable: true, InPasswordForm: true}, "", false},
		{in("text", "q", "", "Search"), "", false},
	}
	for _, c := range cases {
		got, ok := CardFieldOf(c.e)
		if got != c.want || ok != c.ok {
			t.Errorf("%+v reads as %q %v", c.e, got, ok)
		}
	}
}

func TestACardIsTypedOnlyOnTheApprovedSitesOwnPage(t *testing.T) {
	number := Element{Tag: "input", Type: "text", Autocomplete: "cc-number", Editable: true}
	if err := CheckPayFill("https://tickets.aquarium.example/checkout", "aquarium.example", number, CardNumber); err != nil {
		t.Errorf("the site's own checkout gave %v", err)
	}
	for _, c := range []struct{ address, says string }{
		{"https://aquarium-tickets.example/checkout", "not on aquarium.example"},
		{"http://tickets.aquarium.example/checkout", "not over https"},
	} {
		if err := CheckPayFill(c.address, "aquarium.example", number, CardNumber); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s gave %v", c.address, err)
		}
	}
	if err := CheckPayFill("https://tickets.aquarium.example/checkout", "aquarium.example", number, CardCVC); err == nil {
		t.Error("the code went into the number field")
	}
}
