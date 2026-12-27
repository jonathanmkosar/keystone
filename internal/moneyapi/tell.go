package moneyapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"keystone/internal/money"
	"keystone/internal/tenant"
)

// What a model is told of a person's money. ToolName reads and never
// changes anything, and what it returns is outside content: a payee's name
// and a wallet's note are written by other people.

// ToolName is the tool's name.
const ToolName = "read_money"

// ToolDescription tells the model what it is for. Every call carries it, so
// it is short.
const ToolDescription = "Read the person's own balances, spending, budgets, payroll and transactions. It cannot pay or move money. " +
	"Give month (YYYY-MM) for a month's totals and every account. Add list: true for transactions, with find, category or account to narrow them."

// ToolSchema is its arguments.
var ToolSchema = json.RawMessage(`{"type":"object","properties":{"month":{"type":"string"},"list":{"type":"boolean"},"find":{"type":"string"},"category":{"type":"string"},"account":{"type":"string"}}}`)

const mostTold = 60

// ErrAsk says the model asked for something that cannot be read. Its words
// say why, for the model.
var ErrAsk = errors.New("read_money was not run")

// Tell runs one call of the tool.
func Tell(ctx context.Context, s *tenant.Store, args json.RawMessage, now time.Time) (string, error) {
	var a struct {
		Month, Find, Category, Account string
		List                           bool
	}
	if len(args) > 0 && json.Unmarshal(args, &a) != nil {
		return "", fmt.Errorf("%w: give month, list, find, category and account as in its schema", ErrAsk)
	}
	if a.Month != "" && !money.IsMonth(a.Month) {
		return "", fmt.Errorf("%w: a month is written as 2026-01", ErrAsk)
	}
	p, err := ReadPerson(ctx, s)
	if err != nil {
		return "", err
	}
	now = p.Now(now)
	o, err := money.MonthOf(ctx, s, a.Month, now, p.StaleAfter)
	if err != nil {
		return "", err
	}
	if a.List || a.Find != "" || a.Category != "" || a.Account != "" {
		return list(ctx, s, o, a.Month, a.Find, a.Category, a.Account)
	}
	return month(o, now), nil
}

func month(o money.Overview, now time.Time) string {
	var b strings.Builder
	d := money.Dollars
	fmt.Fprintf(&b, "Money for %s in %s. Today is %s. Moves between the person's own accounts are in no total.\n", o.Month, o.Currency, now.Format("2006-01-02"))
	then := "In all of the month before"
	if o.Month == now.Format("2006-01") {
		then = "By this day of the month before"
	}
	fmt.Fprintf(&b, "Spent: %s. Came in: %s. %s: %s spent.\n", d(o.Spent), d(o.In), then, d(o.Before))
	if len(o.Categories) > 0 {
		b.WriteString("\nSpent by category:\n")
		for _, c := range o.Categories {
			name := c.Category
			if name == "" {
				name = "No category yet"
			}
			fmt.Fprintf(&b, "- %s: %s", name, d(c.Spent))
			if c.Budget > 0 {
				fmt.Fprintf(&b, " of a budget of %s", d(c.Budget))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\nAccounts now (a negative balance is owed):\n")
	for _, a := range o.Accounts {
		fmt.Fprintf(&b, "- %s (%s", a.Name, a.Kind)
		if a.Currency != o.Currency {
			fmt.Fprintf(&b, ", in %s, in no total", a.Currency)
		} else if !a.Counted {
			b.WriteString(", in no total")
		}
		b.WriteString("): ")
		if a.Balance == nil {
			b.WriteString("no balance known")
		} else {
			b.WriteString(d(*a.Balance))
			if a.BalanceAt != nil {
				fmt.Fprintf(&b, " as of %s", a.BalanceAt.Format("2006-01-02"))
			}
		}
		if a.Due != "" {
			fmt.Fprintf(&b, ", payment due %s", a.Due)
		}
		if a.Stale {
			b.WriteString(", OUT OF DATE: say so")
		} else if a.ConnectionID == "" && a.Through != "" {
			fmt.Fprintf(&b, ", from a file through %s", a.Through)
		}
		b.WriteString("\n")
	}
	if o.Wallet != nil {
		fmt.Fprintf(&b, "\nWallets, such as Venmo: %s in, %s out.\n", d(o.Wallet.In), d(o.Wallet.Out))
	}
	if o.Payroll != nil {
		fmt.Fprintf(&b, "\nPayroll, last paid %s:", o.Payroll.Day)
		for _, r := range o.Payroll.Last {
			fmt.Fprintf(&b, " %s", r.Worker)
			if r.Gross != nil {
				fmt.Fprintf(&b, " gross %s", d(*r.Gross))
			}
			if r.Net != nil {
				fmt.Fprintf(&b, " net %s", d(*r.Net))
			}
			b.WriteString(".")
		}
		fmt.Fprintf(&b, " So far in %s: gross %s, net %s.\n", o.Payroll.Year, d(o.Payroll.YearGross), d(o.Payroll.YearNet))
	}
	for _, c := range o.Connections {
		if c.Problem != "" {
			fmt.Fprintf(&b, "\n%s failed when it was last read: %s\n", c.Name, c.Problem)
		}
	}
	return b.String()
}

func list(ctx context.Context, s *tenant.Store, o money.Overview, month, find, category, account string) (string, error) {
	f := money.Find{Month: month, Words: find, Category: category, Limit: mostTold}
	if account != "" {
		var names []string
		for _, a := range o.Accounts {
			names = append(names, a.Name)
			if a.ID == account || strings.EqualFold(a.Name, account) || (f.Account == "" && strings.Contains(strings.ToLower(a.Name), strings.ToLower(account))) {
				f.Account = a.ID
			}
		}
		if f.Account == "" {
			return "", fmt.Errorf("%w: there is no such account. The accounts are: %s", ErrAsk, strings.Join(names, ", "))
		}
	}
	page, err := money.Rows(ctx, s, f)
	if err != nil {
		return "", err
	}
	if len(page.Rows) == 0 {
		return "No transaction matches.", nil
	}
	var b strings.Builder
	b.WriteString("Transactions, the newest first; negative is money out:\n")
	for _, r := range page.Rows {
		fmt.Fprintf(&b, "- %s %s %s (%s", r.Day, money.Dollars(r.Cents), r.Payee, r.Account)
		if r.Category != "" {
			b.WriteString("; " + r.Category)
		}
		switch r.CountsAs {
		case money.AsTransfer:
			b.WriteString("; a move, in no total")
		case money.AsSame:
			b.WriteString("; counted on the account that paid")
		}
		b.WriteString(")")
		for _, x := range []string{r.Memo, r.Note} {
			if x != "" {
				b.WriteString(" - " + x)
			}
		}
		b.WriteString("\n")
	}
	if page.Next != "" {
		fmt.Fprintf(&b, "Only the newest %d are here. Do not add them up: ask for a month's totals, or narrow the list.\n", mostTold)
	}
	return b.String(), nil
}
