package money

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"keystone/internal/tenant"
)

// Connection is a feed the person connected.
type Connection struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Tried is when it was last read, and Read when that last worked.
	Tried *time.Time `json:"tried,omitempty"`
	Read  *time.Time `json:"read,omitempty"`
	// Problem is why the last read failed, empty when it worked, and Says
	// what the feed itself warned of.
	Problem string   `json:"problem,omitempty"`
	Says    []string `json:"says,omitempty"`
}

// Account is one account.
type Account struct {
	ID           string `json:"id"`
	ConnectionID string `json:"connection_id,omitempty"`
	Org          string `json:"org,omitempty"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Currency     string `json:"currency"`
	// Balance is in cents, absent when nothing has reported one. A card's
	// is negative when money is owed.
	Balance   *int64     `json:"balance_cents,omitempty"`
	Available *int64     `json:"available_cents,omitempty"`
	BalanceAt *time.Time `json:"balance_at,omitempty"`
	// DueDay is the day of the month its payment is due, 0 for none.
	DueDay int `json:"due_day,omitempty"`
	// Counted says its rows are in the month's totals.
	Counted bool `json:"counted"`
	// Seen is when anything last reported the account.
	Seen time.Time `json:"seen"`
}

// Row is one transaction.
type Row struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	Account   string `json:"account"`
	Day       string `json:"day"`
	// Cents is negative for money out.
	Cents    int64  `json:"cents"`
	Payee    string `json:"payee"`
	Memo     string `json:"memo,omitempty"`
	Category string `json:"category,omitempty"`
	// CategoryBy is person or rule.
	CategoryBy string `json:"category_by,omitempty"`
	Note       string `json:"note,omitempty"`
	// CountsAs is transfer or same for a row that is in no total: a move
	// between accounts, or a purchase another account's row counts.
	CountsAs string `json:"counts_as,omitempty"`
	// With says the other row, for a pair: its account and its payee.
	With string `json:"with,omitempty"`
}

// Rule gives a category to every payee that holds its words.
type Rule struct {
	Words    string `json:"words"`
	Category string `json:"category"`
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func inTx(ctx context.Context, s *tenant.Store, f func(tx *sql.Tx) error) error {
	tx, err := s.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func timeOf(s string) *time.Time {
	t, err := time.Parse(timeLayout, s)
	if err != nil {
		return nil
	}
	return &t
}

// each runs f on every row of a query.
func each(ctx context.Context, q querier, query string, args []any, f func(scan func(...any) error) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := f(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// one runs a change that must touch a row, and is ErrNotFound when none is.
func one(ctx context.Context, x interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, query string, args ...any) error {
	res, err := x.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// Has reports whether the person has any account.
func Has(ctx context.Context, s *tenant.Store) (bool, error) {
	var has bool
	err := s.DB().QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM money_accounts)").Scan(&has)
	return has, err
}

// ---- connections ----

// NewConnectionID is the id of a connection to be, so its secret can be
// kept before its row is.
func NewConnectionID() string { return newID() }

// AddConnection keeps a connection.
func AddConnection(ctx context.Context, s *tenant.Store, id, kind, name string, now time.Time) error {
	if name = line(name, 60); name == "" {
		name = "SimpleFIN"
	}
	_, err := s.DB().ExecContext(ctx, "INSERT INTO money_connections(id, kind, name, created_at) VALUES(?, ?, ?, ?)", id, kind, name, stampOf(now))
	return err
}

// Connections returns the person's connections, the oldest first.
func Connections(ctx context.Context, s *tenant.Store) ([]Connection, error) {
	out := []Connection{}
	err := each(ctx, s.DB(), "SELECT id, kind, name, tried_at, read_at, problem, says FROM money_connections ORDER BY created_at, id", nil, func(scan func(...any) error) error {
		var c Connection
		var tried, read, says string
		if err := scan(&c.ID, &c.Kind, &c.Name, &tried, &read, &c.Problem, &says); err != nil {
			return err
		}
		c.Tried, c.Read = timeOf(tried), timeOf(read)
		if says != "" {
			json.Unmarshal([]byte(says), &c.Says)
		}
		out = append(out, c)
		return nil
	})
	return out, err
}

// RemoveConnection forgets a connection. Its accounts and their rows stay,
// as they last were, and are the person's to delete.
func RemoveConnection(ctx context.Context, s *tenant.Store, id string) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		if err := one(ctx, tx, "DELETE FROM money_connections WHERE id = ?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE money_accounts SET connection_id = '' WHERE connection_id = ?", id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM money_calls WHERE connection_id = ?", id)
		return err
	})
}

// NoteCall keeps that a feed is about to be called.
func NoteCall(ctx context.Context, s *tenant.Store, id string, now time.Time) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM money_calls WHERE at < ?", stampOf(now.Add(-48*time.Hour))); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO money_calls(connection_id, at) VALUES(?, ?)", id, stampOf(now)); err != nil {
			return err
		}
		return one(ctx, tx, "UPDATE money_connections SET tried_at = ? WHERE id = ?", stampOf(now), id)
	})
}

// Calls is how many calls a feed has had in the last day.
func Calls(ctx context.Context, s *tenant.Store, id string, now time.Time) (n int, err error) {
	err = s.DB().QueryRowContext(ctx, "SELECT count(*) FROM money_calls WHERE connection_id = ? AND at > ?", id, stampOf(now.Add(-24*time.Hour))).Scan(&n)
	return n, err
}

// NoteProblem keeps why a read failed. What was read before stays.
func NoteProblem(ctx context.Context, s *tenant.Store, id, problem string) error {
	_, err := s.DB().ExecContext(ctx, "UPDATE money_connections SET problem = ? WHERE id = ?", line(problem, 300), id)
	return err
}

// ---- what a feed says ----

// FeedAccount is an account as a feed reports it.
type FeedAccount struct {
	RemoteID, Org, Name, Currency string
	Balance, Available            *int64
	BalanceAt                     time.Time
	Rows                          []FeedRow
}

// FeedRow is a transaction as a feed or a file reports it.
type FeedRow struct {
	RemoteID, Day, Payee, Memo string
	Cents                      int64
	// Moved says the source itself called it a move between accounts, and
	// Funding what paid for a wallet's payment.
	Moved   bool
	Funding string
}

// TakeFeed keeps what a feed reported, and settles. It returns how many
// rows are new.
func TakeFeed(ctx context.Context, s *tenant.Store, connection string, accounts []FeedAccount, says []string, now time.Time) (added int, err error) {
	at := stampOf(now)
	err = inTx(ctx, s, func(tx *sql.Tx) error {
		for i, x := range says {
			says[i] = line(x, 300)
		}
		said := ""
		if len(says) > 0 {
			raw, _ := json.Marshal(says)
			said = string(raw)
		}
		// Asked first, so a connection removed while it was read brings
		// nothing back.
		if err := one(ctx, tx, "UPDATE money_connections SET read_at = ?, problem = '', says = ? WHERE id = ?", at, said, connection); err != nil {
			return err
		}
		for _, a := range accounts {
			if a.RemoteID == "" {
				continue // nothing to know it by at the next read
			}
			name, org := line(a.Name, 80), line(a.Org, 80)
			if name == "" {
				name = "Account"
			}
			// An account is one account, whichever token reads it: one that
			// another connection reads is left to it, and one whose
			// connection was removed goes on here, with its rows.
			var id, holder string
			err := tx.QueryRowContext(ctx, "SELECT id, connection_id FROM money_accounts WHERE remote_id = ?", a.RemoteID).Scan(&id, &holder)
			if err == nil && holder != connection {
				if holder != "" {
					continue
				}
				if _, err := tx.ExecContext(ctx, "UPDATE money_accounts SET connection_id = ? WHERE id = ?", connection, id); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, "UPDATE money_rows SET source = ? WHERE account_id = ? AND source <> ?", connection, id, SourceFile); err != nil {
					return err
				}
			}
			balanceAt := ""
			if !a.BalanceAt.IsZero() {
				balanceAt = stampOf(a.BalanceAt)
			}
			switch {
			case errors.Is(err, sql.ErrNoRows):
				id = newID()
				kind := GuessKind(org, name)
				// What is bought and sold inside an investment account is not
				// spending, so it starts outside the totals.
				_, err = tx.ExecContext(ctx, `INSERT INTO money_accounts(id, connection_id, remote_id, org, name, kind, currency, balance_cents, available_cents, balance_at, counted, seen_at, created_at)
					VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, connection, a.RemoteID, org, name, kind, currency(a.Currency), a.Balance, a.Available, balanceAt, kind != KindInvestment, at, at)
			case err == nil:
				_, err = tx.ExecContext(ctx, `UPDATE money_accounts SET org = ?, name = CASE named_by_person WHEN 1 THEN name ELSE ? END, currency = ?,
					balance_cents = coalesce(?, balance_cents), available_cents = ?, balance_at = CASE ? WHEN '' THEN balance_at ELSE ? END, seen_at = ? WHERE id = ?`,
					org, name, currency(a.Currency), a.Balance, a.Available, balanceAt, balanceAt, at, id)
			}
			if err != nil {
				return err
			}
			n, _, err := takeRows(ctx, tx, id, connection, "", a.Rows, at)
			if err != nil {
				return err
			}
			added += n
		}
		return settleTx(ctx, tx)
	})
	return added, err
}

func currency(c string) string {
	if c = strings.ToUpper(line(c, 60)); c == "" {
		return "USD"
	}
	return c
}

const sameRowDays = 3 // how far apart two sources may date one row

// takeRows keeps the rows one source reports for one account. A row the
// source reported before is brought up to date. One that another source
// reported already is that same row: a feed takes a file's row over, with
// what the person said of it, and a file's is left out.
func takeRows(ctx context.Context, tx *sql.Tx, account, source, importID string, rows []FeedRow, at string) (added, known int, err error) {
	type have struct {
		id, source, remote, day string
		cents                   int64
		used                    bool
	}
	var old []*have
	byRemote := map[string]*have{}
	if err := each(ctx, tx, "SELECT id, source, remote_id, day, cents FROM money_rows WHERE account_id = ? ORDER BY day, id", []any{account}, func(scan func(...any) error) error {
		h := &have{}
		if err := scan(&h.id, &h.source, &h.remote, &h.day, &h.cents); err != nil {
			return err
		}
		old = append(old, h)
		if h.source == source {
			byRemote[h.remote] = h
		}
		return nil
	}); err != nil {
		return 0, 0, err
	}
	byCents := map[int64][]*have{}
	for _, h := range old {
		if h.source != source {
			byCents[h.cents] = append(byCents[h.cents], h)
		}
	}
	for _, r := range rows {
		payee, memo, funding := line(r.Payee, 160), line(r.Memo, 300), line(r.Funding, 80)
		if payee == "" {
			payee = "No name given"
		}
		if h := byRemote[r.RemoteID]; h != nil {
			known++
			if source != SourceFile {
				if _, err := tx.ExecContext(ctx, "UPDATE money_rows SET day = ?, cents = ?, payee = ?, memo = ? WHERE id = ? AND (day <> ? OR cents <> ? OR payee <> ? OR memo <> ?)",
					r.Day, r.Cents, payee, memo, h.id, r.Day, r.Cents, payee, memo); err != nil {
					return 0, 0, err
				}
			}
			continue
		}
		var near *have
		for _, h := range byCents[r.Cents] {
			if d := apart(h.day, r.Day); !h.used && d <= sameRowDays && (near == nil || d < apart(near.day, r.Day)) {
				near = h
			}
		}
		if near != nil {
			near.used = true
			known++
			if source != SourceFile {
				if _, err := tx.ExecContext(ctx, "UPDATE money_rows SET source = ?, remote_id = ?, import_id = '', day = ?, payee = ?, memo = CASE ? WHEN '' THEN memo ELSE ? END WHERE id = ?",
					source, r.RemoteID, r.Day, payee, memo, memo, near.id); err != nil {
					return 0, 0, err
				}
				byRemote[r.RemoteID] = near
			}
			continue
		}
		h := &have{id: newID(), source: source, remote: r.RemoteID}
		if _, err := tx.ExecContext(ctx, `INSERT INTO money_rows(id, account_id, source, remote_id, import_id, day, cents, payee, memo, funding, moved, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, h.id, account, source, r.RemoteID, importID, r.Day, r.Cents, payee, memo, funding, r.Moved, at); err != nil {
			return 0, 0, err
		}
		byRemote[r.RemoteID] = h
		added++
	}
	return added, known, nil
}

// ---- accounts ----

// Accounts returns the person's accounts, by kind and then name.
func Accounts(ctx context.Context, s *tenant.Store) ([]Account, error) {
	return accountsFrom(ctx, s.DB())
}

func accountsFrom(ctx context.Context, q querier) ([]Account, error) {
	out := []Account{}
	err := each(ctx, q, `SELECT id, connection_id, org, name, kind, currency, balance_cents, available_cents, balance_at, due_day, counted, seen_at FROM money_accounts
		ORDER BY CASE kind WHEN 'bank' THEN 0 WHEN 'card' THEN 1 WHEN 'wallet' THEN 2 WHEN 'savings' THEN 3 WHEN 'loan' THEN 4 ELSE 5 END, name COLLATE NOCASE, id`, nil, func(scan func(...any) error) error {
		var a Account
		var balanceAt, seen string
		if err := scan(&a.ID, &a.ConnectionID, &a.Org, &a.Name, &a.Kind, &a.Currency, &a.Balance, &a.Available, &balanceAt, &a.DueDay, &a.Counted, &seen); err != nil {
			return err
		}
		a.BalanceAt = timeOf(balanceAt)
		if t := timeOf(seen); t != nil {
			a.Seen = *t
		}
		out = append(out, a)
		return nil
	})
	return out, err
}

// AccountChange is what the person changes of an account. Nil leaves it.
type AccountChange struct {
	Name    *string `json:"name,omitempty"`
	Kind    *string `json:"kind,omitempty"`
	DueDay  *int    `json:"due_day,omitempty"`
	Counted *bool   `json:"counted,omitempty"`
}

// ChangeAccount changes an account, and settles.
func ChangeAccount(ctx context.Context, s *tenant.Store, id string, c AccountChange) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		if err := one(ctx, tx, "UPDATE money_accounts SET id = id WHERE id = ?", id); err != nil {
			return err
		}
		set := func(q string, v any) error {
			return one(ctx, tx, "UPDATE money_accounts SET "+q+" WHERE id = ?", v, id)
		}
		if c.Name != nil {
			name := line(*c.Name, 80)
			if name == "" {
				return invalid("an account needs a name")
			}
			if err := set("named_by_person = 1, name = ?", name); err != nil {
				return err
			}
		}
		if c.Kind != nil {
			if !isKind(*c.Kind) {
				return invalid("an account is one of %s", strings.Join(Kinds, ", "))
			}
			if err := set("kind_by_person = 1, kind = ?", *c.Kind); err != nil {
				return err
			}
		}
		if c.DueDay != nil {
			if *c.DueDay < 0 || *c.DueDay > 31 {
				return invalid("the day a payment is due is 1 to 31, or 0 for none")
			}
			if err := set("due_day = ?", *c.DueDay); err != nil {
				return err
			}
		}
		if c.Counted != nil {
			if err := set("counted = ?", *c.Counted); err != nil {
				return err
			}
		}
		return settleTx(ctx, tx)
	})
}

// RemoveAccount deletes an account and its rows. A connected one comes back
// at the next read; the caller says so, or has the person leave it out of
// the totals instead.
func RemoveAccount(ctx context.Context, s *tenant.Store, id string) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM money_rows WHERE account_id = ?", id); err != nil {
			return err
		}
		if err := one(ctx, tx, "DELETE FROM money_accounts WHERE id = ?", id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM money_imports WHERE account_id = ?", id); err != nil {
			return err
		}
		return settleTx(ctx, tx)
	})
}

// ---- categories, rules and budgets ----

const mostCategory = 40

func rulesFrom(ctx context.Context, q querier) ([]Rule, error) {
	out := []Rule{}
	err := each(ctx, q, "SELECT words, category FROM money_rules ORDER BY words", nil, func(scan func(...any) error) error {
		var r Rule
		err := scan(&r.Words, &r.Category)
		out = append(out, r)
		return err
	})
	return out, err
}

// Rules returns the person's rules.
func Rules(ctx context.Context, s *tenant.Store) ([]Rule, error) { return rulesFrom(ctx, s.DB()) }

// RemoveRule takes a rule away, and settles.
func RemoveRule(ctx context.Context, s *tenant.Store, words string) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		if err := one(ctx, tx, "DELETE FROM money_rules WHERE words = ?", words); err != nil {
			return err
		}
		return settleTx(ctx, tx)
	})
}

// RowChange is what the person says of a row. Nil leaves it.
type RowChange struct {
	// Category is its category, Transfer to leave it out of the totals, or
	// empty to leave it to the rules again.
	Category *string `json:"category,omitempty"`
	// Always gives the category to every row of the same payee, now and to
	// come.
	Always bool    `json:"always,omitempty"`
	Note   *string `json:"note,omitempty"`
}

// ChangeRow changes a row, and settles.
func ChangeRow(ctx context.Context, s *tenant.Store, id string, c RowChange, now time.Time) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		var payee string
		err := tx.QueryRowContext(ctx, "SELECT payee FROM money_rows WHERE id = ?", id).Scan(&payee)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if c.Note != nil {
			if err := one(ctx, tx, "UPDATE money_rows SET note = ? WHERE id = ?", line(*c.Note, 300), id); err != nil {
				return err
			}
		}
		if c.Category != nil {
			category, by := line(*c.Category, mostCategory), "person"
			if strings.EqualFold(category, Transfer) {
				category = Transfer
			}
			words := Plain(payee)
			switch {
			case category == "":
				by = ""
			case c.Always && words == "":
				return invalid("this payee has no words to know it by, so only this one can be given a category")
			case c.Always:
				if _, err := tx.ExecContext(ctx, `INSERT INTO money_rules(words, category, created_at) VALUES(?, ?, ?)
					ON CONFLICT(words) DO UPDATE SET category = excluded.category`, words, category, stampOf(now)); err != nil {
					return err
				}
				by = "rule"
			}
			if err := one(ctx, tx, "UPDATE money_rows SET category = ?, category_by = ? WHERE id = ?", category, by, id); err != nil {
				return err
			}
		}
		return settleTx(ctx, tx)
	})
}

// SetBudget sets what a category may cost in a month, from month on. 0 is
// none.
func SetBudget(ctx context.Context, s *tenant.Store, category, month string, cents int64) error {
	category = line(category, mostCategory)
	switch {
	case category == "" || strings.EqualFold(category, Transfer):
		return invalid("a budget needs a category")
	case !IsMonth(month):
		return invalid("a month is written as 2026-01")
	case cents < 0 || cents > mostCents:
		return invalid("a budget is an amount of 0 or more")
	}
	_, err := s.DB().ExecContext(ctx, `INSERT INTO money_budgets(category, from_month, cents) VALUES(?, ?, ?)
		ON CONFLICT(category, from_month) DO UPDATE SET cents = excluded.cents`, category, month, cents)
	return err
}
