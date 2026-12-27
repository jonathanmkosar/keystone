package money

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"keystone/internal/tenant"
)

// Files the person gives (decision 1103): a bank's or a card's statement, a
// Venmo statement, and a payroll report, each as CSV. What a file is comes
// from its headings and never from its name, and a file with headings that
// are not known is refused with the headings it has.

// The kinds of file.
const (
	FileStatement = "statement"
	FileVenmo     = "venmo"
	FilePayroll   = "payroll"
)

// File is a file as it was read.
type File struct {
	Kind string
	Rows []FeedRow
	Pay  []PayRow
	// Left is how many lines were left out: a payment that did not go
	// through, or a line with no date or amount.
	Left int
	// Balance is what the file says was left at its end, nil when it does
	// not say.
	Balance *int64
}

// PayRow is one pay date of a payroll report for one worker.
type PayRow struct {
	Day    string `json:"day"`
	Worker string `json:"worker"`
	Gross  *int64 `json:"gross_cents,omitempty"`
	Net    *int64 `json:"net_cents,omitempty"`
	Tax    *int64 `json:"tax_cents,omitempty"`
}

const (
	headingWithin = 40     // the headings are in a file's first lines
	mostFileRows  = 100000 // more is not a statement
)

// heads finds columns by their headings.
type heads []string

func headsOf(cells []string) heads {
	out := make(heads, len(cells))
	for i, c := range cells {
		out[i] = strings.ToLower(strings.Trim(line(c, 80), " .:*#"))
	}
	return out
}

// col is the first column with one of the names, in the names' order, or -1.
func (h heads) col(names ...string) int {
	for _, n := range names {
		for i, c := range h {
			if c == n {
				return i
			}
		}
	}
	return -1
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

var (
	dateNames   = []string{"date", "posted date", "posting date", "post date", "transaction date", "trans date", "trans. date", "posted", "date posted"}
	payNames    = []string{"check date", "pay date", "payment date", "paycheck date", "date paid", "date"}
	workerNames = []string{"employee", "employee name", "worker", "worker name", "caregiver", "name"}
	grossNames  = []string{"gross pay", "gross wages", "gross", "total gross", "gross earnings", "gross amount"}
	netNames    = []string{"net pay", "net wages", "net", "net amount", "net check", "take home pay", "take-home pay"}
	taxNames    = []string{"employer taxes", "employer tax", "total employer taxes", "household employer taxes", "taxes"}
	payeeNames  = []string{"description", "payee", "merchant", "merchant name", "name", "details", "original description", "transaction description"}
	memoNames   = []string{"extended details", "memo", "notes", "note", "additional information"}
	amountNames = []string{"amount", "amount (usd)", "transaction amount"}
	outNames    = []string{"debit", "debits", "withdrawal", "withdrawals", "money out", "debit amount", "withdrawal amount"}
	inNames     = []string{"credit", "credits", "deposit", "deposits", "money in", "credit amount", "deposit amount"}
	refNames    = []string{"reference", "transaction id", "reference number", "fitid"}
)

// Read reads a file. flip turns every amount round, for a card whose file
// writes what was spent as a plain number.
func Read(raw []byte, flip bool) (File, error) {
	switch {
	case bytes.HasPrefix(raw, []byte("%PDF")):
		return File{}, invalid("this is a PDF. Download the same report as CSV and give that")
	case bytes.HasPrefix(raw, []byte("PK")):
		return File{}, invalid("this is an Excel file. Save it as CSV and give that")
	}
	raw = bytes.TrimPrefix(raw, []byte("\ufeff"))
	if bytes.IndexByte(raw, 0) >= 0 {
		return File{}, invalid("this does not read as a CSV file")
	}
	head := raw
	if len(head) > 4000 {
		head = head[:4000]
	}
	comma := ','
	for _, r := range []rune{'\t', ';'} {
		if bytes.Count(head, []byte(string(r))) > bytes.Count(head, []byte(string(comma))) {
			comma = r
		}
	}
	cr := csv.NewReader(bytes.NewReader(raw))
	cr.Comma, cr.FieldsPerRecord, cr.LazyQuotes = comma, -1, true
	all, err := cr.ReadAll()
	if err != nil {
		return File{}, invalid("this does not read as a CSV file")
	}
	if len(all) > mostFileRows {
		return File{}, invalid("this file has more than %d lines", mostFileRows)
	}
	for i, cells := range all {
		if i >= headingWithin {
			break
		}
		h := headsOf(cells)
		rest := all[i+1:]
		switch {
		case h.col("datetime") >= 0 && h.col("amount (total)") >= 0 && h.col("funding source") >= 0:
			return readVenmo(h, rest)
		case h.col(grossNames...) >= 0 && h.col(payNames...) >= 0:
			return readPayroll(h, rest)
		case h.col(dateNames...) >= 0 && h.col(payeeNames...) >= 0 && (h.col(amountNames...) >= 0 || (h.col(outNames...) >= 0 && h.col(inNames...) >= 0)):
			return readStatement(h, rest, flip)
		}
	}
	// The words say what is needed and repeat nothing of the file, which may
	// be anything the person picked by mistake.
	return File{}, invalid("its headings are not ones Keystone knows. A statement needs a date, a description and an amount, and a payroll report a pay date and gross pay")
}

// days reads the dates of one file. A date of two numbers is month first,
// unless one of the file's own shows it is day first.
type days struct{ dayFirst bool }

func daysOf(rows [][]string, col int) days {
	for _, r := range rows {
		parts := strings.FieldsFunc(cell(r, col), func(r rune) bool { return r == '/' || r == '-' || r == '.' })
		if len(parts) == 3 && len(parts[0]) <= 2 && len(parts[0]) > 0 && parts[0] > "12" && len(parts[0]) == 2 {
			return days{dayFirst: true}
		}
	}
	return days{}
}

func (d days) read(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 && s[4] == '-' { // 2026-01-31, with or without a time
		if t, err := time.Parse(dayLayout, s[:10]); err == nil {
			return t.Format(dayLayout), true
		}
	}
	s = strings.NewReplacer("-", "/", ".", "/").Replace(s)
	if first, _, ok := strings.Cut(s, " "); ok && strings.Count(first, "/") == 2 {
		s = first // a time after the date
	}
	layouts := []string{"1/2/2006", "1/2/06", "Jan 2, 2006", "January 2, 2006", "2 Jan 2006", "2006/1/2", "2/Jan/2006"}
	if d.dayFirst {
		layouts[0], layouts[1] = "2/1/2006", "2/1/06"
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format(dayLayout), true
		}
	}
	return "", false
}

// named gives each row the id it is known by when the file is given again,
// or another that overlaps it: the source's own when each is its own, and
// else what the row says and which of its like it is on that day.
func named(rows []FeedRow) {
	seen := map[string]int{}
	for _, r := range rows {
		seen[r.RemoteID]++
	}
	nth := map[string]int{}
	for i := range rows {
		r := &rows[i]
		if r.RemoteID != "" && seen[r.RemoteID] == 1 {
			continue
		}
		key := fmt.Sprintf("%s|%d|%s", r.Day, r.Cents, strings.ToUpper(r.Payee))
		nth[key]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", key, nth[key])))
		r.RemoteID = "row-" + hex.EncodeToString(sum[:12])
	}
}

func readStatement(h heads, rows [][]string, flip bool) (File, error) {
	f := File{Kind: FileStatement}
	date, payee, memo, ref := h.col(dateNames...), h.col(payeeNames...), h.col(memoNames...), h.col(refNames...)
	amount, out, in := h.col(amountNames...), h.col(outNames...), h.col(inNames...)
	d := daysOf(rows, date)
	for _, r := range rows {
		day, ok := d.read(cell(r, date))
		var cents int64
		var err error
		switch {
		case !ok:
		case amount >= 0:
			cents, err = Cents(cell(r, amount))
		default:
			var o, i int64
			if x := cell(r, out); x != "" {
				o, err = Cents(x)
			}
			if x := cell(r, in); x != "" && err == nil {
				i, err = Cents(x)
			}
			if o > 0 {
				o = -o // a debit column writes money out as a plain number
			}
			cents = i + o
		}
		if !ok || err != nil || cents == 0 {
			if strings.TrimSpace(strings.Join(r, "")) != "" {
				f.Left++
			}
			continue
		}
		if flip {
			cents = -cents
		}
		f.Rows = append(f.Rows, FeedRow{RemoteID: strings.Trim(cell(r, ref), "'\" "), Day: day, Cents: cents, Payee: line(cell(r, payee), 160), Memo: line(cell(r, memo), 300)})
	}
	if len(f.Rows) == 0 {
		return f, invalid("it has the headings of a statement and no line that reads as a transaction")
	}
	named(f.Rows)
	return f, nil
}

func readVenmo(h heads, rows [][]string) (File, error) {
	f := File{Kind: FileVenmo}
	id, date, kind, status, note := h.col("id"), h.col("datetime"), h.col("type"), h.col("status"), h.col("note")
	from, to, total, funding, ending := h.col("from"), h.col("to"), h.col("amount (total)"), h.col("funding source"), h.col("ending balance")
	for _, r := range rows {
		if x := cell(r, ending); x != "" {
			if c, err := Cents(x); err == nil {
				f.Balance = &c
			}
		}
		if cell(r, id) == "" {
			continue // the lines that hold the balances and the small print
		}
		day, ok := days{}.read(cell(r, date))
		cents, err := Cents(cell(r, total))
		state := strings.ToLower(cell(r, status))
		if !ok || err != nil || cents == 0 || (state != "" && state != "complete" && state != "issued") {
			f.Left++
			continue
		}
		what := cell(r, kind)
		moved := strings.Contains(strings.ToLower(what), "transfer")
		// Who the money went to or came from. A charge is made out by the
		// one who asks for the money.
		who, other := cell(r, to), cell(r, from)
		if (cents > 0) != strings.EqualFold(what, "charge") {
			who, other = other, who
		}
		if who == "" {
			who = other
		}
		if moved {
			who = "Venmo " + what
		}
		f.Rows = append(f.Rows, FeedRow{RemoteID: strings.Trim(cell(r, id), "'\" "), Day: day, Cents: cents, Payee: who, Memo: cell(r, note), Moved: moved, Funding: cell(r, funding)})
	}
	if len(f.Rows) == 0 && f.Balance == nil {
		return f, invalid("it is a Venmo statement with no payment in it")
	}
	named(f.Rows)
	return f, nil
}

func readPayroll(h heads, rows [][]string) (File, error) {
	f := File{Kind: FilePayroll}
	date, worker, gross, net, tax := h.col(payNames...), h.col(workerNames...), h.col(grossNames...), h.col(netNames...), h.col(taxNames...)
	d := daysOf(rows, date)
	read := func(r []string, i int) *int64 {
		c, err := Cents(cell(r, i))
		if err != nil {
			return nil
		}
		return &c
	}
	for _, r := range rows {
		day, ok := d.read(cell(r, date))
		p := PayRow{Day: day, Worker: line(cell(r, worker), 80), Gross: read(r, gross), Net: read(r, net), Tax: read(r, tax)}
		if !ok || p.Gross == nil { // a total line has no date
			if strings.TrimSpace(strings.Join(r, "")) != "" {
				f.Left++
			}
			continue
		}
		f.Pay = append(f.Pay, p)
	}
	if len(f.Pay) == 0 {
		return f, invalid("it has the headings of a payroll report and no line that reads as a pay date")
	}
	return f, nil
}

// Import is a file the person gave.
type Import struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	AccountID string    `json:"account_id,omitempty"`
	Added     int       `json:"added"`
	Known     int       `json:"known"`
	At        time.Time `json:"at"`
}

// Into says which account a file's rows go to: one that is there, or a new
// one of a name and a kind.
type Into struct{ AccountID, Name, Kind string }

// Keep keeps a file that was read, and settles. Rows that are there already
// are left as they are, so a file given twice changes nothing.
func Keep(ctx context.Context, s *tenant.Store, f File, fileName string, to Into, now time.Time) (Import, error) {
	im := Import{ID: newID(), Kind: f.Kind, Name: line(fileName, 100), At: now.UTC().Truncate(time.Millisecond)}
	if im.Name == "" {
		im.Name = "A file"
	}
	at := stampOf(now)
	err := inTx(ctx, s, func(tx *sql.Tx) error {
		if f.Kind == FilePayroll {
			if err := putImport(ctx, tx, im, at); err != nil {
				return err
			}
			for _, p := range f.Pay {
				res, err := tx.ExecContext(ctx, "INSERT INTO money_payroll(id, import_id, day, worker, gross_cents, net_cents, tax_cents) VALUES(?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
					newID(), im.ID, p.Day, p.Worker, p.Gross, p.Net, p.Tax)
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n > 0 {
					im.Added++
				} else {
					im.Known++
				}
			}
			return finishImport(ctx, tx, im)
		}
		im.AccountID = to.AccountID
		if to.AccountID != "" {
			if err := one(ctx, tx, "UPDATE money_accounts SET seen_at = ? WHERE id = ?", at, to.AccountID); err != nil {
				return err
			}
		} else {
			name, kind := line(to.Name, 80), to.Kind
			if name == "" && f.Kind == FileVenmo {
				name, kind = "Venmo", KindWallet
			}
			if name == "" {
				return invalid("say which account this file is of")
			}
			if kind == "" {
				kind = GuessKind("", name)
			}
			if !isKind(kind) {
				return invalid("an account is one of %s", strings.Join(Kinds, ", "))
			}
			// A second file for an account made for the first goes to it.
			err := tx.QueryRowContext(ctx, "SELECT id FROM money_accounts WHERE connection_id = '' AND name = ? COLLATE NOCASE AND kind = ? ORDER BY id LIMIT 1", name, kind).Scan(&im.AccountID)
			if errors.Is(err, sql.ErrNoRows) {
				im.AccountID = newID()
				_, err = tx.ExecContext(ctx, "INSERT INTO money_accounts(id, name, named_by_person, kind, kind_by_person, counted, seen_at, created_at) VALUES(?, ?, 1, ?, 1, ?, ?, ?)",
					im.AccountID, name, kind, kind != KindInvestment, at, at)
			}
			if err != nil {
				return err
			}
		}
		if err := putImport(ctx, tx, im, at); err != nil {
			return err
		}
		var err error
		if im.Added, im.Known, err = takeRows(ctx, tx, im.AccountID, SourceFile, im.ID, f.Rows, at); err != nil {
			return err
		}
		if f.Balance != nil && len(f.Rows) > 0 {
			last := f.Rows[0].Day
			for _, r := range f.Rows {
				last = max(last, r.Day)
			}
			day, _ := dayOf(last)
			// Only an account no feed keeps, and only by a newer statement.
			if _, err := tx.ExecContext(ctx, "UPDATE money_accounts SET balance_cents = ?, balance_at = ? WHERE id = ? AND connection_id = '' AND balance_at <= ?",
				*f.Balance, stampOf(day), im.AccountID, stampOf(day)); err != nil {
				return err
			}
		}
		if err := finishImport(ctx, tx, im); err != nil {
			return err
		}
		return settleTx(ctx, tx)
	})
	return im, err
}

func putImport(ctx context.Context, tx *sql.Tx, im Import, at string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO money_imports(id, kind, name, account_id, added, known, at) VALUES(?, ?, ?, ?, 0, 0, ?)", im.ID, im.Kind, im.Name, im.AccountID, at)
	return err
}

// finishImport keeps what an import came to, or forgets one that brought
// nothing new.
func finishImport(ctx context.Context, tx *sql.Tx, im Import) error {
	if im.Added == 0 {
		_, err := tx.ExecContext(ctx, "DELETE FROM money_imports WHERE id = ?", im.ID)
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE money_imports SET added = ?, known = ? WHERE id = ?", im.Added, im.Known, im.ID)
	return err
}

// Imports returns the person's files, the newest first.
func Imports(ctx context.Context, s *tenant.Store) ([]Import, error) {
	out := []Import{}
	err := each(ctx, s.DB(), "SELECT id, kind, name, account_id, added, known, at FROM money_imports ORDER BY at DESC, id", nil, func(scan func(...any) error) error {
		var im Import
		var at string
		if err := scan(&im.ID, &im.Kind, &im.Name, &im.AccountID, &im.Added, &im.Known, &at); err != nil {
			return err
		}
		if t := timeOf(at); t != nil {
			im.At = *t
		}
		out = append(out, im)
		return nil
	})
	return out, err
}

// TakeBack removes a file and what it brought, and the account made for it
// when nothing else is in it. A row a feed has since reported stays.
func TakeBack(ctx context.Context, s *tenant.Store, id string) error {
	return inTx(ctx, s, func(tx *sql.Tx) error {
		var account string
		err := tx.QueryRowContext(ctx, "SELECT account_id FROM money_imports WHERE id = ?", id).Scan(&account)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		for _, q := range []string{"DELETE FROM money_payroll WHERE import_id = ?", "DELETE FROM money_rows WHERE import_id = ?", "DELETE FROM money_imports WHERE id = ?"} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM money_accounts WHERE id = ? AND connection_id = '' AND remote_id = ''
			AND NOT EXISTS (SELECT 1 FROM money_rows WHERE account_id = money_accounts.id)`, account); err != nil {
			return err
		}
		return settleTx(ctx, tx)
	})
}

// PayrollSum is the latest pay date up to the end of a month, and the year
// up to it.
type PayrollSum struct {
	// Day is the latest pay date, and Last what each worker had on it.
	Day  string   `json:"day"`
	Last []PayRow `json:"last"`
	// Year is the calendar year of Day, and the sums are of it up to Day.
	Year      string `json:"year"`
	YearGross int64  `json:"year_gross_cents"`
	YearNet   int64  `json:"year_net_cents"`
	YearTax   int64  `json:"year_tax_cents"`
}

func payrollIn(ctx context.Context, s *tenant.Store, month string) (*PayrollSum, error) {
	var day sql.NullString
	if err := s.DB().QueryRowContext(ctx, "SELECT max(day) FROM money_payroll WHERE day < ?", NextMonth(month)+"-01").Scan(&day); err != nil {
		return nil, err
	}
	if !day.Valid {
		return nil, nil
	}
	p := &PayrollSum{Day: day.String, Year: day.String[:4], Last: []PayRow{}}
	err := each(ctx, s.DB(), "SELECT day, worker, gross_cents, net_cents, tax_cents FROM money_payroll WHERE day >= ? AND day <= ? ORDER BY day, worker, id",
		[]any{p.Year + "-01-01", p.Day}, func(scan func(...any) error) error {
			var r PayRow
			if err := scan(&r.Day, &r.Worker, &r.Gross, &r.Net, &r.Tax); err != nil {
				return err
			}
			for _, x := range []struct {
				from *int64
				to   *int64
			}{{r.Gross, &p.YearGross}, {r.Net, &p.YearNet}, {r.Tax, &p.YearTax}} {
				if x.from != nil {
					*x.to += *x.from
				}
			}
			if r.Day == p.Day {
				p.Last = append(p.Last, r)
			}
			return nil
		})
	return p, err
}
