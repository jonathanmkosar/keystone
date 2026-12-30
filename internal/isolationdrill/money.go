package isolationdrill

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"keystone/internal/api"
	"keystone/internal/money"
	"keystone/internal/moneyapi"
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
