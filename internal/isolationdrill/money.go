package isolationdrill

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"keystone/internal/api"
	"keystone/internal/brief"
	"keystone/internal/money"
	"keystone/internal/moneyapi"
	"keystone/internal/problems"
	"keystone/internal/state"
	"keystone/internal/tenant"
)

// Money (P30): each person has an account with a row from a statement, so
// read_money is offered to both. The first person's has a mark in its
// payee, its name and its rule, and a feed with no address, which no route
// gives without a bridge.

func (g *rig) statement(p person, account, payee string) (moneyapi.FileReply, error) {
	rec := g.do(call{method: "POST", path: api.Prefix + "money/files?name=drill.csv&kind=bank&new_account=" + account, token: p.token,
		raw: []byte("Date,Description,Amount\n2026-11-03," + payee + ",-41.17\n")})
	var out moneyapi.FileReply
	if rec.Code != http.StatusOK {
		return out, fmt.Errorf("a statement could not be added: %d", rec.Code)
	}
	return out, jsonInto(rec.Body.Bytes(), &out)
}

// fillWatch puts a mark in the first person's second database (P22-02), and
// gives the second person one of their own.
func (g *rig) fillWatch() error {
	for _, id := range []string{g.one.id, g.two.id} {
		note := "nothing of note"
		if id == g.one.id {
			note = "Kept by Keystone. " + g.mark("watch")
		}
		if err := g.with(id, func(s *tenant.Store) error {
			db, err := s.Watch()
			if err != nil {
				return err
			}
			_, err = db.Exec("INSERT INTO watch_meta(key, value) VALUES('note', ?)", note)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// fillBrief gives the first person a promise, a problem, a brief with both,
// and something stopped (P22-07 to P22-09).
func (g *rig) fillBrief() error {
	f, one := &g.first, g.one
	var it state.Item
	if err := g.as(one, "POST", "state", jsonOf(brief.NewItem{Kind: state.KindPromise, Words: "return the lantern " + g.mark("promise"), Who: "Harbour " + g.mark("promise-to"), Owes: state.OwesMe,
		Due: time.Now().AddDate(0, 0, -3).Format("2006-01-02")}), http.StatusCreated, &it); err != nil {
		return err
	}
	f.promise = it.ID
	if err := g.with(one.id, func(s *tenant.Store) error {
		return problems.Raise(context.Background(), s, drillProblem, "The lantern feed did not answer. "+g.mark("problem"), "", time.Now())
	}); err != nil {
		return err
	}
	var r brief.Reply
	if err := g.as(one, "POST", "brief", "", http.StatusOK, &r); err != nil {
		return err
	}
	if r.Brief == nil || len(r.Brief.Items) != 2 {
		return fmt.Errorf("the first person's brief is %+v, not a promise and a problem", r.Brief)
	}
	f.briefDay = r.Brief.Day
	return g.as(one, "POST", "brief/tap", jsonOf(brief.TapBody{Day: f.briefDay, Kind: brief.KindOverdue, Ref: f.promise, Tap: brief.TapStopped}), http.StatusOK, nil)
}

// drillProblem is the key of the first person's problem.
const drillProblem = "drill.lanterns"

func (g *rig) fillMoney() error {
	f, one := &g.first, g.one
	if _, err := g.statement(g.two, "Quay", "Quay Kiosk"); err != nil {
		return err
	}
	// Let hosted models read the second person's, so that their chat is not
	// held to local ones, which could not be shared later in the drill.
	if err := g.as(g.two, "PUT", "settings/"+moneyapi.KeyHostedModels, `{"value":"true"}`, http.StatusOK, nil); err != nil {
		return err
	}
	kept, err := g.statement(one, "Harbour"+g.mark("account"), "Lantern Chandler "+g.mark("payee"))
	if err != nil {
		return err
	}
	if kept.Kept == nil {
		return fmt.Errorf("the first person's statement was not kept")
	}
	f.moneyFile, f.moneyAccount = kept.Kept.ID, kept.Kept.AccountID
	var page money.Page
	if err := g.as(one, "GET", "money/rows", "", http.StatusOK, &page); err != nil {
		return err
	}
	if len(page.Rows) != 1 {
		return fmt.Errorf("the first person has %d transactions, want 1", len(page.Rows))
	}
	f.moneyRow = page.Rows[0].ID
	category, note := "Lamps", "For the pier. "+g.mark("money-note")
	if err := g.as(one, "PATCH", "money/rows/"+f.moneyRow, jsonOf(money.RowChange{Category: &category, Always: true, Note: &note}), http.StatusNoContent, nil); err != nil {
		return err
	}
	var rules moneyapi.RulesReply
	if err := g.as(one, "GET", "money/rules", "", http.StatusOK, &rules); err != nil {
		return err
	}
	if len(rules.Rules) != 1 {
		return fmt.Errorf("the first person has %d rules, want 1", len(rules.Rules))
	}
	f.moneyRule = rules.Rules[0].Words
	f.moneyConnection = money.NewConnectionID()
	return g.with(one.id, func(s *tenant.Store) error {
		return money.AddConnection(context.Background(), s, f.moneyConnection, "simplefin", "Feed "+g.mark("feed"), time.Now())
	})
}
