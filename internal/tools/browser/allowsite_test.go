package browser

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"keystone/internal/seam"
	"keystone/internal/tools"
	"keystone/internal/tools/approval"
)

// Every site here is invented. The rig's block list is bank.example and
// accounts.example.

func (g *rig) allow(site string, a approval.Approval) tools.Result {
	g.t.Helper()
	in := json.RawMessage(`{"site":"` + site + `"}`)
	if a.Granted() {
		a = approval.Answered(approval.Answer{Tool: AllowSiteName, Input: in, Approved: true})
	}
	return g.reg.Run(context.Background(), tools.Call{Store: g.store, RequestID: "req-allow", Actor: "person", ChatID: g.chat, ID: "call_allow_" + site, Name: AllowSiteName, Input: in, Approval: a})
}

func said(r tools.Result) string { return seam.Text(seam.Message{Blocks: r.Block.Content}) }

// P10-26: a refusal by the block list says what the agent can do; the tool
// lists the site only with the person's answer; then the site opens.
func TestThePersonAllowsASiteTheListCloses(t *testing.T) {
	g := newRig(t, nil)
	tool, ok := g.reg.Get(AllowSiteName)
	if !ok || tool.ReadOnly || !tool.Inside || !IsTool(AllowSiteName) {
		t.Fatalf("the tool is registered as %+v, %v", tool, ok)
	}
	_, err := g.direct(OpenName, `{"url":"https://www.bank.example/"}`)
	if err == nil || !strings.Contains(err.Error(), "list of sites the browser does not open") || !strings.Contains(err.Error(), "call browser_allow_site with the site") {
		t.Fatalf("the refusal reads %v", err)
	}
	// Another refusal says nothing of the tool.
	if _, err := g.direct(OpenName, `{"url":"ftp://harbour.example/"}`); err == nil || strings.Contains(err.Error(), AllowSiteName) {
		t.Errorf("a refusal that is not the list's reads %v", err)
	}

	// The card names what is listed: the list's own entry, for a name
	// under it.
	card := tools.Summary(tool, json.RawMessage(`{"site":"pay.bank.example"}`))
	if !strings.Contains(card, "open bank.example and every name under it") || !strings.Contains(card, "Signed-in sites") {
		t.Errorf("the card reads %q", card)
	}
	if card := tools.Summary(tool, json.RawMessage(`{"site":"harbour.example"}`)); !strings.Contains(card, "changes nothing") {
		t.Errorf("the card for a site that is not closed reads %q", card)
	}
	if card := tools.Summary(tool, json.RawMessage(`{"site":"*"}`)); !strings.Contains(card, "opens nothing") {
		t.Errorf("the card for no site reads %q", card)
	}

	// With no answer from the person the tool does not run, and nothing is
	// listed.
	if r := g.allow("pay.bank.example", approval.Approval{}); r.Status == tools.StatusOK {
		t.Errorf("with no approval the tool answered %q", said(r))
	}
	if listed(reqCtx(), g.store, "bank.example") {
		t.Fatal("the site was listed with no answer")
	}
	some := approval.Answered(approval.Answer{Tool: AllowSiteName, Input: []byte(`{}`), Approved: true})
	// A site the list does not close changes nothing.
	if r := g.allow("harbour.example", some); r.Status != tools.StatusOK || !strings.Contains(said(r), "nothing was changed") || listed(reqCtx(), g.store, "harbour.example") {
		t.Errorf("a site that is not closed gave %q, %s", said(r), r.Status)
	}
	// Allowed, the entry is listed, and the site and the names under it
	// open. The other entry stays closed.
	r := g.allow("pay.bank.example", some)
	if r.Status != tools.StatusOK || !strings.Contains(said(r), "The person allowed bank.example") {
		t.Fatalf("allowed, the tool answered %q, %s", said(r), r.Status)
	}
	if !listed(reqCtx(), g.store, "bank.example") || listed(reqCtx(), g.store, "pay.bank.example") {
		t.Error("the list's entry was not the site listed")
	}
	if _, err := g.direct(OpenName, `{"url":"https://www.bank.example/"}`); err != nil && strings.Contains(err.Error(), "list of sites the browser does not open") {
		t.Errorf("after the person allowed it the site is still closed: %v", err)
	}
	if _, err := g.direct(OpenName, `{"url":"https://accounts.example/"}`); err == nil || !strings.Contains(err.Error(), "list of sites the browser does not open") {
		t.Errorf("the entry nobody allowed gave %v", err)
	}
	// A whole country's ending is no site.
	if r := g.allow("co.uk", some); r.Status == tools.StatusOK {
		t.Errorf("a country's ending was read as a site: %q", said(r))
	}
}
