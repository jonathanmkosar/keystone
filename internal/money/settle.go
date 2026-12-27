package money

import (
	"context"
	"database/sql"
	"sort"

	"keystone/internal/tenant"
)

// Settling (decision 1102): which rows are one purchase seen twice, which
// are moves between the person's own accounts, and which category a rule
// gives. It is worked out whole from every row, and only what changed is
// written.

// item is a row as settling reads it.
type item struct {
	id, account, day    string
	cents               int64
	plain, funding      string
	moved               bool
	kind                string // the account's
	category, by        string
	countsAs, with      string
	newCategory, newBy  string
	newCountsAs, newWth string
}

const (
	pairDays  = 5 // how far apart the two sides of a move may post
	walletFor = 5 // and a wallet's payment and the card's charge for it
)

// moveWords are the words a bank puts on a move between accounts. They are
// few: the same amount in and out of two accounts in one week is not a move
// unless one side says so.
var moveWords = []string{"TRANSFER", "XFER", "CASHOUT", "CASH OUT"}

// walletWords name the wallets, as a bank or a card writes them.
var walletWords = []string{"VENMO", "PAYPAL", "CASH APP"}

// paidWords are the words on a card's own side of its payment.
var paidWords = []string{"PAYMENT", "AUTOPAY", "EPAYMENT", "PMT", "THANK YOU"}

func says(plain string, words []string) bool {
	for _, w := range words {
		if holds(plain, w) {
			return true
		}
	}
	return false
}

// settle works out newCountsAs, newWth, newCategory and newBy of each item.
func settle(items []item, rules []Rule) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].day != items[j].day {
			return items[i].day < items[j].day
		}
		return items[i].id < items[j].id
	})
	byCents := map[int64][]int{}
	for i := range items {
		it := &items[i]
		it.newCountsAs, it.newWth = "", ""
		it.newCategory, it.newBy = it.category, it.by
		if it.by != "person" {
			it.newCategory, it.newBy = ruled(it.plain, rules)
		}
		byCents[it.cents] = append(byCents[it.cents], i)
	}
	used := make([]bool, len(items))

	// A person's own word on a row comes first: Transfer takes it out, and
	// any other category counts it, whatever it looks like.
	for i := range items {
		it := &items[i]
		if it.by == "person" && it.category == Transfer {
			it.newCountsAs = AsTransfer
		}
		if it.by == "person" && it.category != "" && it.category != Transfer {
			used[i] = true
		}
	}

	type match struct{ a, b, days int }
	take := func(found []match, set func(m match)) {
		sort.SliceStable(found, func(i, j int) bool { return found[i].days < found[j].days })
		for _, m := range found {
			if used[m.a] || used[m.b] {
				continue
			}
			used[m.a], used[m.b] = true, true
			set(m)
		}
	}

	// 1. A wallet's payment that a card or a bank paid for: the same money
	// leaves both, so the wallet's row is the second sight of it. The
	// wallet says who it went to, and the card says when the money left.
	var found []match
	for i, it := range items {
		if it.kind != KindWallet || it.cents >= 0 || it.moved || holds(Plain(it.funding), "BALANCE") {
			continue
		}
		for _, j := range byCents[it.cents] {
			o := items[j]
			if o.kind == KindWallet || o.kind == KindInvestment || !says(o.plain, walletWords) {
				continue
			}
			if d := apart(it.day, o.day); d <= walletFor {
				found = append(found, match{i, j, d})
			}
		}
	}
	// A person's category on one side does not make it a second purchase,
	// so this step looks past it.
	held := used
	used = make([]bool, len(items))
	take(found, func(m match) {
		seen, counted := &items[m.a], &items[m.b]
		seen.newCountsAs, seen.newWth = AsSame, counted.id
		// The wallet's row says what it was for, so its category goes to the
		// row that counts, unless the person gave that one its own.
		if counted.by != "person" && seen.newCategory != "" {
			counted.newCategory, counted.newBy = seen.newCategory, "rule"
		}
	})
	for i := range used {
		used[i] = used[i] || held[i]
	}

	// 2. The two sides of a move between accounts: opposite amounts, a few
	// days apart, and one side that says so (isMove).
	found = nil
	for i, it := range items {
		if it.cents >= 0 {
			continue
		}
		for _, j := range byCents[-it.cents] {
			o := items[j]
			if o.account == it.account {
				continue
			}
			if d := apart(it.day, o.day); d <= pairDays && isMove(it, o) {
				found = append(found, match{i, j, d})
			}
		}
	}
	take(found, func(m match) {
		items[m.a].newCountsAs, items[m.a].newWth = AsTransfer, items[m.b].id
		items[m.b].newCountsAs, items[m.b].newWth = AsTransfer, items[m.a].id
	})

	// 3. One side alone: what the source itself called a move, and money
	// into a card or a loan that says it is a payment. It is never income.
	for i := range items {
		it := &items[i]
		if used[i] || it.newCountsAs != "" {
			continue
		}
		if it.moved || it.newCategory == Transfer || (it.cents > 0 && (it.kind == KindCard || it.kind == KindLoan) && says(it.plain, paidWords)) {
			it.newCountsAs = AsTransfer
		}
	}
}

// isMove reports whether money out of one account and the same money into
// another read as one move.
func isMove(out, in item) bool {
	switch {
	case out.moved || in.moved || out.newCategory == Transfer || in.newCategory == Transfer:
		return true
	case in.kind == KindCard || in.kind == KindLoan: // a card or a loan being paid
		return says(out.plain, paidWords) || says(in.plain, paidWords)
	case in.kind == KindWallet && says(out.plain, walletWords), out.kind == KindWallet && says(in.plain, walletWords):
		return true
	case holds(out.plain, "ZELLE") || holds(in.plain, "ZELLE"): // to or from another person
		return false
	}
	return says(out.plain, moveWords) || says(in.plain, moveWords)
}

// ruled is the category the longest matching rule gives.
func ruled(plain string, rules []Rule) (category, by string) {
	best := -1
	for i, r := range rules {
		if holds(plain, r.Words) && (best < 0 || len(r.Words) > len(rules[best].Words)) {
			best = i
		}
	}
	if best < 0 {
		return "", ""
	}
	return rules[best].Category, "rule"
}

// Settle works every row out again and writes what changed.
func Settle(ctx context.Context, s *tenant.Store) error {
	return inTx(ctx, s, func(tx *sql.Tx) error { return settleTx(ctx, tx) })
}

func settleTx(ctx context.Context, tx *sql.Tx) error {
	rules, err := rulesFrom(ctx, tx)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.account_id, r.day, r.cents, r.payee, r.funding, r.moved, a.kind, r.category, r.category_by, r.counts_as, r.with_id
		FROM money_rows r JOIN money_accounts a ON a.id = r.account_id`)
	if err != nil {
		return err
	}
	var items []item
	for rows.Next() {
		var it item
		var payee string
		if err := rows.Scan(&it.id, &it.account, &it.day, &it.cents, &payee, &it.funding, &it.moved, &it.kind, &it.category, &it.by, &it.countsAs, &it.with); err != nil {
			rows.Close()
			return err
		}
		it.plain = Plain(payee)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	settle(items, rules)
	for _, it := range items {
		if it.newCountsAs == it.countsAs && it.newWth == it.with && it.newCategory == it.category && it.newBy == it.by {
			continue
		}
		if _, err := tx.ExecContext(ctx, "UPDATE money_rows SET counts_as = ?, with_id = ?, category = ?, category_by = ? WHERE id = ?",
			it.newCountsAs, it.newWth, it.newCategory, it.newBy, it.id); err != nil {
			return err
		}
	}
	return nil
}
