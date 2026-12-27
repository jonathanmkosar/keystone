package money

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

var now = time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)

const stale = 48 * time.Hour

func stores(t *testing.T) (one, two *tenant.Store) {
	t.Helper()
	in, err := tenant.OpenWithKeeper(t.TempDir(), secrets.NewMemoryKeeper())
	if err != nil {
		t.Fatal(err)
	}
	open := func(name string) *tenant.Store {
		p, err := in.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		s, err := in.Store(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	return open("Money Person One"), open("Money Person Two")
}

func p[T any](v T) *T { return &v }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func month(t *testing.T, s *tenant.Store, m string) Overview {
	t.Helper()
	o, err := MonthOf(context.Background(), s, m, now, stale)
	must(t, err)
	return o
}

func all(t *testing.T, s *tenant.Store) map[string]Row {
	t.Helper()
	pg, err := Rows(context.Background(), s, Find{Limit: 500})
	must(t, err)
	out := map[string]Row{}
	for _, r := range pg.Rows {
		out[r.Payee+" "+Dollars(r.Cents)] = r
	}
	return out
}

func connect(t *testing.T, s *tenant.Store, id string) {
	t.Helper()
	must(t, AddConnection(context.Background(), s, id, "simplefin", "", now))
}

func TestCentsReadsAnAmountExactly(t *testing.T) {
	for in, want := range map[string]int64{"12": 1200, "-12.5": -1250, "$1,234.56": 123456, "- $12.50": -1250, "+ $0.07": 7, "(45.00)": -4500, ".5": 50, "0.29": 29, "1.005": 101, "−3": -300} {
		if got, err := Cents(in); err != nil || got != want {
			t.Errorf("Cents(%q) = %d, %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-", "abc", "1.2.3", "(1", "--1", "99999999999999999999"} {
		if got, err := Cents(in); err == nil {
			t.Errorf("Cents(%q) = %d, want an error", in, got)
		}
	}
	if got := Dollars(-123456789); got != "-$1,234,567.89" {
		t.Errorf("Dollars = %s", got)
	}
}

func TestPlainKnowsAPayeeAgain(t *testing.T) {
	if a, b := Plain("HARBOUR MARKET #0412"), Plain("Harbour Market 0977"); a != b || a != "HARBOUR MARKET" {
		t.Errorf("%q and %q", a, b)
	}
}

// A card's payment, a wallet's payment the card paid for, and a paycheck
// that happens to be as large as the rent.
func TestOnePurchaseCountsOnce(t *testing.T) {
	ctx := context.Background()
	s, two := stores(t)
	connect(t, s, "feed")
	feed := []FeedAccount{
		{RemoteID: "b", Org: "Quay Bank", Name: "Checking", Balance: p(int64(500000)), BalanceAt: now, Rows: []FeedRow{
			{RemoteID: "1", Day: "2026-03-01", Cents: 200000, Payee: "HARBOUR WORKS PAYROLL"},
			{RemoteID: "2", Day: "2026-03-10", Cents: -60000, Payee: "EXAMPLE CARD EPAYMENT"},
			{RemoteID: "3", Day: "2026-03-12", Cents: 4000, Payee: "VENMO CASHOUT"},
		}},
		{RemoteID: "r", Org: "Quay Bank", Name: "Rent Checking", Balance: p(int64(1)), BalanceAt: now, Rows: []FeedRow{
			{RemoteID: "1", Day: "2026-03-02", Cents: -200000, Payee: "LANTERN PROPERTIES RENT"},
		}},
		{RemoteID: "c", Org: "Example Card Co", Name: "Everyday Card", Balance: p(int64(-12345)), BalanceAt: now, Rows: []FeedRow{
			{RemoteID: "1", Day: "2026-03-05", Cents: -5000, Payee: "HARBOUR MARKET #12"},
			{RemoteID: "2", Day: "2026-03-07", Cents: -1250, Payee: "VENMO *SAM"},
			{RemoteID: "3", Day: "2026-03-11", Cents: 60000, Payee: "PAYMENT - THANK YOU"},
			{RemoteID: "4", Day: "2026-03-13", Cents: 1000, Payee: "HARBOUR MARKET #12"}, // a refund
		}},
	}
	if n, err := TakeFeed(ctx, s, "feed", feed, nil, now); err != nil || n != 8 {
		t.Fatalf("%d, %v", n, err)
	}
	f, err := Read([]byte(venmo), false)
	must(t, err)
	if f.Kind != FileVenmo || len(f.Rows) != 4 || f.Left != 1 {
		t.Fatalf("%+v", f)
	}
	im, err := Keep(ctx, s, f, "venmo.csv", Into{}, now)
	must(t, err)

	rows := all(t, s)
	for key, want := range map[string]string{
		"HARBOUR WORKS PAYROLL $2,000.00":    "",
		"LANTERN PROPERTIES RENT -$2,000.00": "", // the same amount in and out is not a move
		"EXAMPLE CARD EPAYMENT -$600.00":     AsTransfer,
		"PAYMENT - THANK YOU $600.00":        AsTransfer,
		"VENMO CASHOUT $40.00":               AsTransfer,
		"Venmo Standard Transfer -$40.00":    AsTransfer,
		"Sam Invented -$12.50":               AsSame,
		"VENMO *SAM -$12.50":                 "",
		"Robin Invented -$8.00":              "", // paid from the wallet's own balance
	} {
		if r, ok := rows[key]; !ok || r.CountsAs != want {
			t.Errorf("%s counts as %q, want %q (there: %v)", key, r.CountsAs, want, ok)
		}
	}
	o := month(t, s, "2026-03")
	// In: the paycheck and 30.00 from Robin. Spent: rent, the market less
	// its refund, 12.50 once, and 8.00.
	if o.In != 203000 || o.Spent != 200000+5000-1000+1250+800 {
		t.Errorf("in %s, spent %s", Dollars(o.In), Dollars(o.Spent))
	}
	if o.Wallet == nil || o.Wallet.In != 3000 || o.Wallet.Out != 2050 {
		t.Errorf("wallet %+v", o.Wallet)
	}

	// Again, and nothing changes.
	if n, err := TakeFeed(ctx, s, "feed", feed, nil, now); err != nil || n != 0 {
		t.Fatalf("the same feed again brought %d rows, %v", n, err)
	}
	if im2, err := Keep(ctx, s, f, "venmo.csv", Into{}, now); err != nil || im2.Added != 0 || im2.Known != 4 {
		t.Fatalf("the same file again: %+v, %v", im2, err)
	}
	if again := month(t, s, "2026-03"); again.Spent != o.Spent || again.In != o.In || len(again.Imports) != 1 {
		t.Errorf("the totals moved: %+v", again)
	}

	// What the wallet's row is for goes to the row that counts.
	must(t, ChangeRow(ctx, s, rows["Sam Invented -$12.50"].ID, RowChange{Category: p("Dining")}, now))
	if r := all(t, s)["VENMO *SAM -$12.50"]; r.Category != "Dining" {
		t.Errorf("the card's row has category %q", r.Category)
	}
	// The person's word wins both ways.
	must(t, ChangeRow(ctx, s, rows["EXAMPLE CARD EPAYMENT -$600.00"].ID, RowChange{Category: p("Bills")}, now))
	if r := all(t, s)["EXAMPLE CARD EPAYMENT -$600.00"]; r.CountsAs != "" {
		t.Errorf("a row the person gave a category counts as %q", r.CountsAs)
	}
	must(t, ChangeRow(ctx, s, rows["EXAMPLE CARD EPAYMENT -$600.00"].ID, RowChange{Category: p("")}, now))
	must(t, ChangeRow(ctx, s, rows["LANTERN PROPERTIES RENT -$2,000.00"].ID, RowChange{Category: p("transfer")}, now))
	if o := month(t, s, "2026-03"); o.Spent != 5000-1000+1250+800 {
		t.Errorf("spent %s with the rent called a transfer", Dollars(o.Spent))
	}

	must(t, TakeBack(ctx, s, im.ID))
	if o := month(t, s, "2026-03"); o.Wallet != nil || len(o.Accounts) != 3 {
		t.Errorf("the file was taken back and left %d accounts, wallet %+v", len(o.Accounts), o.Wallet)
	}
	if has, err := Has(ctx, two); err != nil || has {
		t.Errorf("the second person has money: %v, %v", has, err)
	}
}

const venmo = `Account Statement - (@invented),,,,,,,,,,,,,,
Account Activity,,,,,,,,,,,,,,
,ID,Datetime,Type,Status,Note,From,To,Amount (total),Amount (tip),Amount (fee),Funding Source,Destination,Beginning Balance,Ending Balance
,,,,,,,,,,,,,$20.00,
,"""901""",2026-03-06T18:01:02,Payment,Complete,Pizza,Casey Invented,Sam Invented,- $12.50,,,Example Card,,,
,902,2026-03-08T10:00:00,Payment,Complete,Tea,Casey Invented,Robin Invented,- $8.00,,,Venmo balance,,,
,903,2026-03-09T10:00:00,Charge,Complete,Tickets,Casey Invented,Robin Invented,+ $30.00,,,,Venmo balance,,
,904,2026-03-10T10:00:00,Standard Transfer,Issued,,,,- $40.00,,,,Quay Bank,,
,905,2026-03-11T10:00:00,Payment,Cancelled,No,Casey Invented,Sam Invented,- $99.00,,,Venmo balance,,,
,,,,,,,,,,,,,,$2.00
`

func TestAStatementAndAFeedAgree(t *testing.T) {
	ctx := context.Background()
	s, _ := stores(t)
	// Two like charges on one day are two purchases.
	csv := "Date,Description,Amount\n03/02/2026,CORNER CAFE,4.50\n03/02/2026,CORNER CAFE,4.50\n03/03/2026,BOOK STALL,20.00\n03/09/2026,ONLINE PAYMENT - THANK YOU,-29.00\n"
	f, err := Read([]byte(csv), true)
	must(t, err)
	im, err := Keep(ctx, s, f, "card.csv", Into{Name: "Example Card"}, now)
	must(t, err)
	if o := month(t, s, "2026-03"); o.Spent != 2900 || o.In != 0 || o.Accounts[0].Kind != KindCard {
		t.Fatalf("%+v", o)
	}
	must(t, ChangeRow(ctx, s, all(t, s)["BOOK STALL -$20.00"].ID, RowChange{Category: p("Books"), Note: p("A gift")}, now))

	// A longer statement brings only what is new.
	f, err = Read([]byte(csv+"03/15/2026,FERRY,7.00\n"), true)
	must(t, err)
	im2, err := Keep(ctx, s, f, "card2.csv", Into{AccountID: im.AccountID}, now)
	if err != nil || im2.Added != 1 || im2.Known != 4 {
		t.Fatalf("%+v, %v", im2, err)
	}

	// A connection is given that account's rows, a day off, and takes them
	// over with what the person said.
	connect(t, s, "feed")
	if _, err := s.DB().Exec("UPDATE money_accounts SET connection_id = 'feed', remote_id = 'c'"); err != nil {
		t.Fatal(err)
	}
	n, err := TakeFeed(ctx, s, "feed", []FeedAccount{{RemoteID: "c", Name: "Example Card", Rows: []FeedRow{
		{RemoteID: "x1", Day: "2026-03-03", Cents: -450, Payee: "CORNER CAFE"}, {RemoteID: "x2", Day: "2026-03-03", Cents: -450, Payee: "CORNER CAFE"},
		{RemoteID: "x3", Day: "2026-03-04", Cents: -2000, Payee: "BOOK STALL"}, {RemoteID: "x4", Day: "2026-03-16", Cents: -700, Payee: "FERRY"},
		{RemoteID: "x5", Day: "2026-03-18", Cents: -100, Payee: "NEWS STAND"},
	}}}, nil, now)
	if err != nil || n != 1 {
		t.Fatalf("%d new, %v", n, err)
	}
	if r := all(t, s)["BOOK STALL -$20.00"]; r.Category != "Books" || r.Note != "A gift" {
		t.Errorf("what the person said was lost: %+v", r)
	}
	if o := month(t, s, "2026-03"); o.Spent != 3700 {
		t.Errorf("spent %s", Dollars(o.Spent))
	}

	// The token is replaced: the same account goes on, with one set of rows.
	must(t, RemoveConnection(ctx, s, "feed"))
	connect(t, s, "feed2")
	if n, err := TakeFeed(ctx, s, "feed2", []FeedAccount{{RemoteID: "c", Name: "Example Card", Rows: []FeedRow{{RemoteID: "x5", Day: "2026-03-18", Cents: -100, Payee: "NEWS STAND"}}}}, nil, now); err != nil || n != 0 {
		t.Fatalf("a new token brought %d rows, %v", n, err)
	}
	// And a second token for the same accounts does not double them.
	connect(t, s, "feed3")
	if n, err := TakeFeed(ctx, s, "feed3", []FeedAccount{{RemoteID: "c", Name: "Example Card", Rows: []FeedRow{{RemoteID: "x5", Day: "2026-03-18", Cents: -100, Payee: "NEWS STAND"}}}}, nil, now); err != nil || n != 0 {
		t.Fatalf("a second token brought %d rows, %v", n, err)
	}
	if o := month(t, s, "2026-03"); o.Spent != 3700 || len(o.Accounts) != 1 {
		t.Errorf("spent %s over %d accounts", Dollars(o.Spent), len(o.Accounts))
	}
	// A connection that is gone brings nothing back.
	if _, err := TakeFeed(ctx, s, "feed", []FeedAccount{{RemoteID: "z", Name: "Z"}}, nil, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("a removed connection answered %v", err)
	}
}

func TestCategoriesRulesAndBudgets(t *testing.T) {
	ctx := context.Background()
	s, _ := stores(t)
	f, err := Read([]byte("Date,Description,Debit,Credit\n2026-02-03,HARBOUR MARKET 1,10.00,\n2026-02-25,HARBOUR MARKET 1,90.00,\n2026-03-03,HARBOUR MARKET 2,25.00,\n2026-03-04,HARBOUR MARKET FUEL,30.00,\n2026-03-05,Refund of a fee,,5.00\n"), false)
	must(t, err)
	_, err = Keep(ctx, s, f, "", Into{Name: "Checking"}, now)
	must(t, err)
	rows := all(t, s)
	must(t, ChangeRow(ctx, s, rows["HARBOUR MARKET 2 -$25.00"].ID, RowChange{Category: p("Groceries"), Always: true}, now))
	must(t, ChangeRow(ctx, s, rows["HARBOUR MARKET FUEL -$30.00"].ID, RowChange{Category: p("Car"), Always: true}, now))
	must(t, SetBudget(ctx, s, "Groceries", "2026-02", 50000))
	must(t, SetBudget(ctx, s, "Groceries", "2026-03", 40000))
	must(t, SetBudget(ctx, s, "Travel", "2026-03", 10000))
	o := month(t, s, "2026-03")
	got := map[string]CategorySum{}
	for _, c := range o.Categories {
		got[c.Category] = c
	}
	if got["Groceries"].Spent != 2500 || got["Groceries"].Budget != 40000 || got["Car"].Spent != 3000 || got["Travel"].Budget != 10000 {
		t.Errorf("%+v", o.Categories)
	}
	if o.In != 500 || o.Before != 1000 { // by the 20th of the month before
		t.Errorf("in %d, before %d", o.In, o.Before)
	}
	if feb := month(t, s, "2026-02"); feb.Categories[0].Budget != 50000 || feb.Spent != 10000 {
		t.Errorf("February: %+v", feb)
	}
	must(t, RemoveRule(ctx, s, "HARBOUR MARKET"))
	if r := all(t, s)["HARBOUR MARKET 1 -$10.00"]; r.Category != "" {
		t.Errorf("a row kept %q from a rule that is gone", r.Category)
	}
	pg, err := Rows(ctx, s, Find{None: true, Month: "2026-02", Limit: 1})
	must(t, err)
	if len(pg.Rows) != 1 || pg.Next == "" {
		t.Fatalf("%+v", pg)
	}
	pg, err = Rows(ctx, s, Find{None: true, Month: "2026-02", Limit: 1, Before: pg.Next})
	if err != nil || len(pg.Rows) != 1 || pg.Next != "" || pg.Rows[0].Day != "2026-02-03" {
		t.Fatalf("%+v, %v", pg, err)
	}
	if pg, _ := Rows(ctx, s, Find{Words: "100%_", Limit: 5}); len(pg.Rows) != 0 {
		t.Errorf("a search's marks were taken as wildcards: %+v", pg)
	}
}

func TestPayrollIsShownAndNotCounted(t *testing.T) {
	ctx := context.Background()
	s, _ := stores(t)
	f, err := Read([]byte("Payroll Register\n\nPay Date,Employee,Gross Pay,Employer Taxes,Net Pay\n12/26/2025,Alex Invented,900.00,70.00,800.00\n3/6/2026,Alex Invented,1000.00,76.50,850.00\n3/13/2026,Alex Invented,\"1,100.00\",84.15,930.00\nTotal,,3000.00,,\n"), false)
	must(t, err)
	if f.Kind != FilePayroll || len(f.Pay) != 3 || f.Left != 1 {
		t.Fatalf("%+v", f)
	}
	im, err := Keep(ctx, s, f, "payroll.csv", Into{}, now)
	must(t, err)
	o := month(t, s, "2026-03")
	if o.Payroll == nil || o.Payroll.Day != "2026-03-13" || o.Payroll.YearGross != 210000 || o.Payroll.YearNet != 178000 || len(o.Payroll.Last) != 1 || o.Spent != 0 {
		t.Errorf("%+v", o.Payroll)
	}
	if im2, _ := Keep(ctx, s, f, "payroll.csv", Into{}, now); im2.Added != 0 {
		t.Errorf("the same report again added %d", im2.Added)
	}
	must(t, TakeBack(ctx, s, im.ID))
	if o := month(t, s, "2026-03"); o.Payroll != nil {
		t.Errorf("%+v", o.Payroll)
	}
}

func TestAFileThatIsNotKnownSaysWhy(t *testing.T) {
	for raw, want := range map[string]string{
		"%PDF-1.7 ...":            "PDF",
		"PK\x03\x04":              "Excel",
		"Colour,Size\nred,2\n":    "a date, a description and an amount",
		"Date,Description,Amount": "no line",
		"a\x00b":                  "CSV",
	} {
		if _, err := Read([]byte(raw), false); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want it to say %q", raw, err, want)
		}
	}
	f, err := Read([]byte("Date;Description;Amount\n31/01/2026;A;1.00\n02/01/2026;B;2.00\n"), false)
	if err != nil || f.Rows[0].Day != "2026-01-31" || f.Rows[1].Day != "2026-01-02" {
		t.Errorf("%+v, %v", f.Rows, err)
	}
}

func TestDueAndStale(t *testing.T) {
	for day, want := range map[int]string{0: "", 20: "2026-03-20", 19: "2026-04-19", 31: "2026-03-31"} {
		if got := nextDue(day, now); got != want {
			t.Errorf("nextDue(%d) = %q, want %q", day, got, want)
		}
	}
	if got := nextDue(31, time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)); got != "2026-02-28" {
		t.Errorf("in February it is %s", got)
	}
	ctx := context.Background()
	s, _ := stores(t)
	connect(t, s, "feed")
	_, err := TakeFeed(ctx, s, "feed", []FeedAccount{{RemoteID: "a", Name: "Checking", BalanceAt: now}}, []string{"Reconnect a bank"}, now)
	must(t, err)
	o := month(t, s, "")
	if o.Accounts[0].Stale || len(o.Connections[0].Says) != 1 {
		t.Errorf("%+v", o)
	}
	must(t, NoteProblem(ctx, s, "feed", "It did not answer."))
	if o = month(t, s, ""); !o.Accounts[0].Stale {
		t.Error("an account whose feed failed is not said to be out of date")
	}
	must(t, NoteCall(ctx, s, "feed", now))
	if n, err := Calls(ctx, s, "feed", now.Add(time.Hour)); err != nil || n != 1 {
		t.Errorf("%d calls, %v", n, err)
	}
}
