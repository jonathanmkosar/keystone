package browser

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/audit"
	"keystone/internal/tools"
	"keystone/internal/tools/browser/guard"
)

// Paying with a saved card (decision 1022) with the fake driver: a
// stand-in checkout with a card form, one whose card form is not readable,
// one that shows another total, and a look-alike checkout on another host.
// The card number is a published test number, never a real card, and every
// name and address is invented.

const (
	testCardNumber = "4242424242424242" // the payment industry's published test Visa number
	testCVC        = "317"
	aquaCheckout   = "https://tickets.aquarium.example/checkout"
	aquaDone       = "https://tickets.aquarium.example/thanks"
	aquaFrame      = "https://tickets.aquarium.example/checkout-frame"
	aquaLook       = "https://aquarium-tickets.example/checkout"
)

func cardForm(total string) []FakeElement {
	return []FakeElement{
		{Element: guard.Element{Tag: "input", Type: "text", Name: "cardnumber", Autocomplete: "cc-number", Label: "Card number", Editable: true, InForm: true}},
		{Element: guard.Element{Tag: "select", Name: "exp_month", Label: "Expiry month", InForm: true}},
		{Element: guard.Element{Tag: "select", Name: "exp_year", Label: "Expiry year", InForm: true}},
		{Element: guard.Element{Tag: "input", Type: "tel", Name: "cvc", Label: "Security code", Editable: true, InForm: true}},
		{Element: guard.Element{Tag: "input", Type: "text", Name: "ccname", Autocomplete: "cc-name", Label: "Name on card", Editable: true, InForm: true}},
		{Element: guard.Element{Tag: "button", Type: "submit", Label: "Pay " + total, InForm: true}},
	}
}

func payPages() map[string]FakePage {
	return map[string]FakePage{
		aquaCheckout: {Title: "Checkout", Text: "3 adult tickets, Sunday 9 AM. Order fee $5.00. Total $135.86", Elements: cardForm("$135.86"),
			Form: &FakeForm{Card: testCardNumber, Next: aquaDone, Wrong: aquaCheckout}},
		aquaDone:  {Title: "Thank you", Text: "Your order is confirmed."},
		aquaFrame: {Title: "Checkout", Text: "Total $135.86. Pay below.", Elements: []FakeElement{{Element: guard.Element{Tag: "button", Type: "submit", Label: "Pay"}}}},
		aquaLook: {Title: "Checkout", Text: "Total $135.86", Elements: cardForm("$135.86"),
			Form: &FakeForm{Card: testCardNumber, Next: aquaDone}},
	}
}

func payRig(t *testing.T) *rig {
	t.Helper()
	g := newRig(t, nil)
	g.fake.Pages = payPages()
	return g
}

func saveTestCard(t *testing.T, g *rig, nickname string) Card {
	t.Helper()
	c, err := SaveCard(reqCtx(), g.store, CardBody{Nickname: nickname, Number: "4242 4242 4242 4242", ExpMonth: "3", ExpYear: "39", CVC: testCVC, Name: "Ada Harbour"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestASavedCardIsListedByItsLabelAndNeverItsNumber(t *testing.T) {
	g := payRig(t)
	c := saveTestCard(t, g, "")
	if c.Label != "Visa ending 4242" || c.Expires != "03/39" || c.Brand != "Visa" {
		t.Errorf("the card is %+v", c)
	}
	raw, _ := json.Marshal(c)
	if strings.Contains(string(raw), testCardNumber) {
		t.Errorf("the listed card holds its number: %s", raw)
	}
	// The code is three digits. The id is random and the time is the
	// clock's, so the three turn up in one or the other by chance about
	// once in a hundred runs, as they did on December 19, 2026. The code is
	// looked for in every other field, which is every field that says
	// something about the card, and the id is held to not being the code.
	said := c
	said.ID, said.Added = "", ""
	rest, _ := json.Marshal(said)
	if strings.Contains(string(rest), testCVC) || c.ID == testCVC {
		t.Errorf("the listed card holds its code: %s", raw)
	}
	for _, bad := range []CardBody{
		{Number: "4242424242424241", ExpMonth: "3", ExpYear: "39", CVC: testCVC},
		{Number: testCardNumber, ExpMonth: "13", ExpYear: "39", CVC: testCVC},
		{Number: testCardNumber, ExpMonth: "1", ExpYear: "20", CVC: testCVC},
		{Number: testCardNumber, ExpMonth: "1", ExpYear: "39", CVC: "1a"},
	} {
		if _, err := SaveCard(reqCtx(), g.store, bad); err == nil || strings.Contains(err.Error(), testCardNumber) {
			t.Errorf("a card that is not one gave %v", err)
		}
	}
	if err := RemoveCard(reqCtx(), g.store, c.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := Cards(g.store); len(list) != 0 {
		t.Errorf("after Remove the cards are %+v", list)
	}
	heldNowhere(t, g, testCardNumber)
}

func (g *rig) pay(input string) (string, error) {
	g.t.Helper()
	tool, ok := g.reg.Get(PayName)
	if !ok {
		g.t.Fatal("no browser_pay")
	}
	return tool.Run(reqCtx(), tools.Input{Store: g.store, Args: json.RawMessage(input), ChatID: g.chat, CallID: "call_pay"})
}

func TestAnApprovedPaymentTypesTheCardOnTheSitesOwnFormAndPaysOnce(t *testing.T) {
	g := payRig(t)
	saveTestCard(t, g, "Everyday")
	if _, err := g.direct(OpenName, `{"url":"`+aquaCheckout+`"}`); err != nil {
		t.Fatal(err)
	}
	out, err := g.pay(`{"site":"aquarium.example","total":"$135.86","what":"3 adult tickets","card":"4242"}`)
	if err != nil {
		t.Fatalf("the payment gave %v", err)
	}
	if !strings.Contains(out, "Keystone typed Everyday (Visa ending 4242) into aquarium.example's payment form") || !strings.Contains(out, "“Thank you”") {
		t.Errorf("the result says %q", out)
	}
	want := []string{"tickets.aquarium.example: payment field", "tickets.aquarium.example: list", "tickets.aquarium.example: list", "tickets.aquarium.example: payment field", "tickets.aquarium.example: payment field"}
	if got := g.fake.Filled(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("Keystone filled %v", got)
	}
	heldNowhere(t, g, testCardNumber, out)
	heldNowhere(t, g, testCVC+`"`, out)
	paid := 0
	entries, _ := audit.List(context.Background(), g.store, audit.Filter{})
	for _, e := range entries {
		if e.Action == ActionCardPaid {
			paid++
			if !strings.Contains(e.Received, `"site":"aquarium.example"`) || !strings.Contains(e.Received, `"total":"$135.86"`) {
				t.Errorf("the payment's entry holds %q", e.Received)
			}
		}
	}
	if paid != 1 {
		t.Errorf("%d audit entries say a card paid", paid)
	}
	// The agent's own typing still refuses a payment field.
	g.direct(OpenName, `{"url":"`+aquaCheckout+`"}`)
	g.direct(ReadName, `{}`)
	if _, err := g.direct(TypeName, `{"element":1,"label":"Card number","text":"4111"}`); err == nil || !strings.Contains(err.Error(), "payment field") {
		t.Errorf("browser_type into the card number gave %v", err)
	}
}

func TestAPaymentTypesNothingWhenThePageIsNotTheApprovedOne(t *testing.T) {
	cases := []struct {
		name, page, input, says string
	}{
		{"another total", aquaCheckout, `{"site":"aquarium.example","total":"$99.00","what":"tickets"}`, "does not show $99.00"},
		{"a look-alike host", aquaLook, `{"site":"aquarium.example","total":"$135.86","what":"tickets"}`, "not on aquarium.example"},
		{"a form in a frame", aquaFrame, `{"site":"aquarium.example","total":"$135.86","what":"tickets"}`, "no card form Keystone can fill"},
		{"no card named", aquaCheckout, `{"site":"aquarium.example","total":"$135.86","what":"tickets","card":"9999"}`, "no single saved card"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := payRig(t)
			saveTestCard(t, g, "")
			if _, err := g.direct(OpenName, `{"url":"`+c.page+`"}`); err != nil {
				t.Fatal(err)
			}
			_, err := g.pay(c.input)
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("the payment gave %v", err)
			}
			if got := g.fake.Filled(); len(got) != 0 {
				t.Errorf("Keystone filled %v", got)
			}
		})
	}
}

func TestAPaymentWithNoSavedCardSaysThePersonPays(t *testing.T) {
	g := payRig(t)
	g.direct(OpenName, `{"url":"`+aquaCheckout+`"}`)
	if _, err := g.pay(`{"site":"aquarium.example","total":"$135.86","what":"tickets"}`); err == nil || !strings.Contains(err.Error(), "no saved card") {
		t.Errorf("the payment gave %v", err)
	}
}

func TestAPaymentNeverRunsWithoutThePersonsOwnAnswer(t *testing.T) {
	g := payRig(t)
	saveTestCard(t, g, "")
	g.direct(OpenName, `{"url":"`+aquaCheckout+`"}`)
	tool, _ := g.reg.Get(PayName)
	if tool.ReadOnly || !tool.Reaches(json.RawMessage(`{}`)) {
		t.Fatalf("browser_pay is read-only %v and reaches others %v", tool.ReadOnly, tool.Reaches(nil))
	}
	res := g.through(PayName, `{"site":"aquarium.example","total":"$135.86","what":"tickets"}`)
	if res.Status == tools.StatusOK {
		t.Fatalf("a payment with no approval ran: %q", resultText(res))
	}
	if got := g.fake.Filled(); len(got) != 0 {
		t.Errorf("Keystone filled %v", got)
	}
}
