package money

import (
	"context"
	"sort"
	"strings"
	"time"

	"keystone/internal/tenant"
)

// Overview is a month, with the accounts as they stand now.
type Overview struct {
	Month string `json:"month"`
	// Months are the months that have rows, the newest first, with this one.
	Months []string `json:"months"`
	// Currency is the one the totals are in: most accounts'. An account in
	// another is listed and is in no total.
	Currency string `json:"currency"`
	// In is money that came in, and Spent what went out less what came
	// back, both without moves between accounts.
	In    int64 `json:"in_cents"`
	Spent int64 `json:"spent_cents"`
	// Before is what the month before had spent: by the same day for the
	// month under way, and in all for one that is over.
	Before      int64         `json:"before_cents"`
	Categories  []CategorySum `json:"categories"`
	Wallet      *WalletSum    `json:"wallet,omitempty"`
	Payroll     *PayrollSum   `json:"payroll,omitempty"`
	Accounts    []AccountView `json:"accounts"`
	Connections []Connection  `json:"connections"`
	Imports     []Import      `json:"imports"`
}

// CategorySum is one category in a month. An empty Category is what has
// none yet.
type CategorySum struct {
	Category string `json:"category"`
	Spent    int64  `json:"spent_cents"`
	// Budget is what it may cost this month, 0 for none set.
	Budget int64 `json:"budget_cents,omitempty"`
	Rows   int   `json:"rows"`
}

// WalletSum is what came into and went out of the person's wallets, however
// each payment was paid for.
type WalletSum struct {
	In  int64 `json:"in_cents"`
	Out int64 `json:"out_cents"`
}

// AccountView is an account with what a screen says of it.
type AccountView struct {
	Account
	// Due is the next day its payment is due, from the day the person gave.
	Due string `json:"due,omitempty"`
	// Through is the day of its newest row.
	Through string `json:"through,omitempty"`
	// Stale says its feed has not brought it up to date lately, or failed.
	Stale bool `json:"stale,omitempty"`
}

// isIncome reports whether a category is money in.
func isIncome(category string) bool {
	return strings.HasPrefix(strings.ToLower(category), "income")
}

// MonthOf works a month out. now is the person's own clock, and staleAfter
// how old a connected account may be before it is said to be.
func MonthOf(ctx context.Context, s *tenant.Store, month string, now time.Time, staleAfter time.Duration) (Overview, error) {
	today := now.Format(dayLayout)
	if month == "" {
		month = today[:7]
	}
	if !IsMonth(month) {
		return Overview{}, invalid("a month is written as 2026-01")
	}
	o := Overview{Month: month, Months: []string{}, Categories: []CategorySum{}, Accounts: []AccountView{}}
	accounts, err := Accounts(ctx, s)
	if err != nil {
		return o, err
	}
	if o.Connections, err = Connections(ctx, s); err != nil {
		return o, err
	}
	if o.Imports, err = Imports(ctx, s); err != nil {
		return o, err
	}
	broken := map[string]bool{}
	for _, c := range o.Connections {
		broken[c.ID] = c.Problem != ""
	}
	through := map[string]string{}
	if err := each(ctx, s.DB(), "SELECT account_id, max(day) FROM money_rows GROUP BY account_id", nil, func(scan func(...any) error) error {
		var id, day string
		err := scan(&id, &day)
		through[id] = day
		return err
	}); err != nil {
		return o, err
	}
	o.Currency = mostUsed(accounts)
	counted := map[string]bool{}
	kinds := map[string]string{}
	for _, a := range accounts {
		counted[a.ID] = a.Counted && a.Currency == o.Currency
		kinds[a.ID] = a.Kind
		v := AccountView{Account: a, Through: through[a.ID], Due: nextDue(a.DueDay, now)}
		if a.ConnectionID != "" {
			v.Stale = broken[a.ConnectionID] || a.Seen.Before(now.Add(-staleAfter)) || (a.BalanceAt != nil && a.BalanceAt.Before(now.Add(-staleAfter)))
		}
		o.Accounts = append(o.Accounts, v)
	}

	seen := map[string]bool{month: true}
	if err := each(ctx, s.DB(), "SELECT DISTINCT substr(day, 1, 7) FROM money_rows", nil, func(scan func(...any) error) error {
		var m string
		err := scan(&m)
		seen[m] = true
		return err
	}); err != nil {
		return o, err
	}
	for m := range seen {
		o.Months = append(o.Months, m)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(o.Months)))

	first, _ := time.Parse("2006-01", month)
	before := first.AddDate(0, -1, 0).Format("2006-01")
	// The month before is compared by the same day while the month runs.
	beforeTo := month + "-01"
	if month == today[:7] {
		beforeTo = before + "-" + today[8:] + "~" // after every row of that day
	}
	sums := map[string]*CategorySum{}
	sum := func(category string) *CategorySum {
		if sums[category] == nil {
			sums[category] = &CategorySum{Category: category}
		}
		return sums[category]
	}
	if err := each(ctx, s.DB(), "SELECT account_id, day, cents, category, counts_as FROM money_rows WHERE day >= ? AND day < ?",
		[]any{before + "-01", NextMonth(month) + "-01"}, func(scan func(...any) error) error {
			var account, day, category, as string
			var cents int64
			if err := scan(&account, &day, &cents, &category, &as); err != nil {
				return err
			}
			this := strings.HasPrefix(day, month)
			if this && kinds[account] == KindWallet && as != AsTransfer {
				if o.Wallet == nil {
					o.Wallet = &WalletSum{}
				}
				if cents > 0 {
					o.Wallet.In += cents
				} else {
					o.Wallet.Out -= cents
				}
			}
			if as != "" || !counted[account] {
				return nil
			}
			owed := kinds[account] == KindCard || kinds[account] == KindLoan
			in := isIncome(category) || (category == "" && cents > 0 && !owed)
			switch {
			case !this:
				if !in && day < beforeTo {
					o.Before -= cents
				}
			case in:
				o.In += cents
			default:
				o.Spent -= cents
				c := sum(category)
				c.Spent -= cents
				c.Rows++
			}
			return nil
		}); err != nil {
		return o, err
	}
	budgets, err := budgetsIn(ctx, s, month)
	if err != nil {
		return o, err
	}
	for category, cents := range budgets {
		if !isIncome(category) {
			sum(category).Budget = cents
		}
	}
	for _, c := range sums {
		o.Categories = append(o.Categories, *c)
	}
	sort.Slice(o.Categories, func(i, j int) bool {
		a, b := o.Categories[i], o.Categories[j]
		if a.Spent != b.Spent {
			return a.Spent > b.Spent
		}
		return a.Category < b.Category
	})
	o.Payroll, err = payrollIn(ctx, s, month)
	return o, err
}

// budgetsIn is each category's budget in a month: the newest one set for it
// or for a month before it.
func budgetsIn(ctx context.Context, s *tenant.Store, month string) (map[string]int64, error) {
	out := map[string]int64{}
	err := each(ctx, s.DB(), "SELECT category, cents FROM money_budgets WHERE from_month <= ? ORDER BY from_month", []any{month}, func(scan func(...any) error) error {
		var c string
		var n int64
		if err := scan(&c, &n); err != nil {
			return err
		}
		if out[c] = n; n == 0 {
			delete(out, c)
		}
		return nil
	})
	return out, err
}

func mostUsed(accounts []Account) string {
	n := map[string]int{}
	best := "USD"
	for _, a := range accounts {
		n[a.Currency]++
	}
	for _, a := range accounts {
		if n[a.Currency] > n[best] {
			best = a.Currency
		}
	}
	return best
}

// nextDue is the next date with a day of the month, today included. A month
// that is shorter has it on its last day.
func nextDue(day int, now time.Time) string {
	if day < 1 {
		return ""
	}
	for i := 0; i < 2; i++ {
		first := time.Date(now.Year(), now.Month()+time.Month(i), 1, 0, 0, 0, 0, time.UTC)
		last := first.AddDate(0, 1, -1).Day()
		due := first.AddDate(0, 0, min(day, last)-1).Format(dayLayout)
		if due >= now.Format(dayLayout) {
			return due
		}
	}
	return ""
}

// Find is what a list of rows is asked for. Empty is any.
type Find struct {
	Month, Account, Category, Words string
	// None asks for rows with no category that are in the totals.
	None bool
	// Before is the last row the page before gave, as Page.Next.
	Before string
	Limit  int
}

// Page is a page of rows, the newest first.
type Page struct {
	Rows []Row `json:"rows"`
	// Next is what to ask for the page after, empty at the end.
	Next string `json:"next,omitempty"`
}

// Rows returns a page of the person's rows.
func Rows(ctx context.Context, s *tenant.Store, f Find) (Page, error) {
	var where []string
	var args []any
	add := func(q string, a ...any) { where, args = append(where, q), append(args, a...) }
	if f.Month != "" {
		if !IsMonth(f.Month) {
			return Page{}, invalid("a month is written as 2026-01")
		}
		add("r.day >= ? AND r.day < ?", f.Month+"-01", NextMonth(f.Month)+"-01")
	}
	if f.Account != "" {
		add("r.account_id = ?", f.Account)
	}
	if f.Category != "" {
		if f.Category == Transfer {
			add("r.counts_as = 'transfer'")
		} else {
			add("r.category = ? COLLATE NOCASE AND r.counts_as = ''", f.Category)
		}
	}
	if f.None {
		add("r.category = '' AND r.counts_as = ''")
	}
	for _, w := range strings.Fields(line(f.Words, 200)) {
		like := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(w) + "%"
		add(`(r.payee LIKE ? ESCAPE '\' OR r.memo LIKE ? ESCAPE '\' OR r.note LIKE ? ESCAPE '\' OR r.category LIKE ? ESCAPE '\')`, like, like, like, like)
	}
	if day, id, ok := strings.Cut(f.Before, "~"); ok {
		add("(r.day < ? OR (r.day = ? AND r.id < ?))", day, day, id)
	}
	q := `SELECT r.id, r.account_id, a.name, r.day, r.cents, r.payee, r.memo, r.category, r.category_by, r.note, r.counts_as,
		coalesce((SELECT b.name || ': ' || o.payee FROM money_rows o JOIN money_accounts b ON b.id = o.account_id WHERE o.id = r.with_id), '')
		FROM money_rows r JOIN money_accounts a ON a.id = r.account_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY r.day DESC, r.id DESC LIMIT ?"
	args = append(args, f.Limit+1)
	p := Page{Rows: []Row{}}
	err := each(ctx, s.DB(), q, args, func(scan func(...any) error) error {
		var r Row
		if err := scan(&r.ID, &r.AccountID, &r.Account, &r.Day, &r.Cents, &r.Payee, &r.Memo, &r.Category, &r.CategoryBy, &r.Note, &r.CountsAs, &r.With); err != nil {
			return err
		}
		p.Rows = append(p.Rows, r)
		return nil
	})
	if len(p.Rows) > f.Limit {
		p.Rows = p.Rows[:f.Limit]
		last := p.Rows[f.Limit-1]
		p.Next = last.Day + "~" + last.ID
	}
	return p, err
}

// Categories are the categories the person has used, with given ones, each
// once, in order of name.
func Categories(ctx context.Context, s *tenant.Store, given []string) ([]string, error) {
	seen := map[string]bool{strings.ToLower(Transfer): true}
	out := []string{}
	add := func(c string) {
		if c = line(c, mostCategory); c != "" && !seen[strings.ToLower(c)] {
			seen[strings.ToLower(c)] = true
			out = append(out, c)
		}
	}
	err := each(ctx, s.DB(), "SELECT category FROM money_rows WHERE category <> '' GROUP BY category UNION SELECT category FROM money_rules UNION SELECT category FROM money_budgets", nil, func(scan func(...any) error) error {
		var c string
		err := scan(&c)
		add(c)
		return err
	})
	for _, c := range given {
		add(c)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, err
}
