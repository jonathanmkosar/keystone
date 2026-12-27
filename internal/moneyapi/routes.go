package moneyapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"keystone/internal/api"
	"keystone/internal/money"
	"keystone/internal/money/simplefin"
)

// OverviewReply answers GET money.
type OverviewReply struct {
	money.Overview
	// Today is the day on the person's own clock.
	Today string `json:"today"`
	// Reading says a feed is being read now, so more may come.
	Reading bool `json:"reading"`
	// Offered are the categories to choose from.
	Offered []string `json:"offered"`
	// Hosted is the person's money.hosted_models.
	Hosted bool `json:"hosted"`
}

// ConnectBody is what POST money/connections takes.
type ConnectBody struct {
	// SetupToken is the token the person made at SimpleFIN. It works once
	// and is not kept.
	SetupToken string `json:"setup_token"`
	Name       string `json:"name,omitempty"`
}

// BudgetBody is what PUT money/budgets takes.
type BudgetBody struct {
	Category string `json:"category"`
	// Month is the first it holds for, YYYY-MM.
	Month string `json:"month"`
	Cents int64  `json:"cents"`
}

// RulesReply answers GET money/rules.
type RulesReply struct {
	Rules []money.Rule `json:"rules"`
}

// FileReply answers POST money/files: what the file is and holds, and, once
// it is kept, what it brought.
type FileReply struct {
	Kind string `json:"kind"`
	// Rows is how many lines read, and Left how many were left out.
	Rows int `json:"rows"`
	Left int `json:"left"`
	// In and Out are the sums of a statement's lines, both 0 or more.
	In  int64 `json:"in_cents"`
	Out int64 `json:"out_cents"`
	// First are its first lines, as they would be kept.
	First []FileLine `json:"first"`
	// Kept is absent for a look.
	Kept *money.Import `json:"kept,omitempty"`
}

// FileLine is one line of a file.
type FileLine struct {
	Day   string `json:"day"`
	Payee string `json:"payee"`
	Cents int64  `json:"cents"`
}

const (
	pageOfRows = 100
	mostRows   = 500
	firstLines = 5
)

// Routes returns the Money routes.
func (k *Keeper) Routes() []api.Route {
	const base = api.Prefix + "money"
	return []api.Route{
		{Method: "GET", Path: base, Handle: k.overview, Reply: OverviewReply{},
			Query:   []api.Param{{Name: "month", Description: "YYYY-MM. Empty is this month."}},
			Summary: "The signed-in person's money for a month: what came in and was spent, by category with its budget, wallets, payroll, and every account with its balance and how fresh it is. Amounts are whole cents."},
		{Method: "GET", Path: base + "/rows", Handle: k.rows, Reply: money.Page{},
			Query: []api.Param{{Name: "month", Description: "YYYY-MM. Empty is every month."}, {Name: "account", Description: "An account's id."},
				{Name: "category", Description: "A category, or Transfer for moves between accounts."}, {Name: "none", Description: "true for what has no category."},
				{Name: "q", Description: "Words in the payee, the memo, the note or the category."}, {Name: "before", Description: "The next of the page before."}, {Name: "limit", Description: "Up to 500; 100 when left out."}},
			Summary: "The person's transactions, the newest first."},
		{Method: "PATCH", Path: base + "/rows/{row}", Handle: k.changeRow, Body: money.RowChange{},
			Summary: "Gives one transaction a category or a note, or every one of its payee's a category. Transfer leaves it out of the totals. Answers 204."},
		{Method: "PATCH", Path: base + "/accounts/{account}", Handle: k.changeAccount, Body: money.AccountChange{},
			Summary: "Changes an account's name, its kind, the day its payment is due, or whether it is in the totals. Answers 204."},
		{Method: "DELETE", Path: base + "/accounts/{account}", Handle: k.removeAccount,
			Summary: "Deletes an account and its transactions from Keystone. One that is still connected comes back at the next read. Answers 204."},
		{Method: "POST", Path: base + "/connections", Handle: k.connect, Body: ConnectBody{}, Reply: money.Connection{},
			Summary: "Connects SimpleFIN with a setup token, which is traded for a read-only address kept in the person's vault, and starts the first read (201)."},
		{Method: "DELETE", Path: base + "/connections/{connection}", Handle: k.disconnect,
			Summary: "Disconnects a feed and forgets its address. Its accounts stay as they last were. Answers 204."},
		{Method: "POST", Path: base + "/read", Handle: k.readNow,
			Summary: "Reads the person's feeds now, in the background, as far as the day's limit allows. Answers 202."},
		{Method: "POST", Path: base + "/files", Handle: k.file, Reply: FileReply{}, MaxBodyBytes: k.o.Config.FileMaxBytes,
			Query: []api.Param{{Name: "name", Description: "The file's name."}, {Name: "look", Description: "true to read it and keep nothing."}, {Name: "flip", Description: "true to turn every amount round."},
				{Name: "account", Description: "The account it is of."}, {Name: "new_account", Description: "Or the name of a new one."}, {Name: "kind", Description: "And its kind."}},
			Summary: "Adds a statement, a Venmo statement or a payroll report. The body is the CSV file's bytes; its headings say which it is. What is there already is not added twice."},
		{Method: "DELETE", Path: base + "/files/{file}", Handle: k.takeBack,
			Summary: "Takes a file back, with what it brought. Answers 204."},
		{Method: "PUT", Path: base + "/budgets", Handle: k.budget, Body: BudgetBody{},
			Summary: "Sets what a category may cost each month from a month on, 0 for none. Answers 204."},
		{Method: "GET", Path: base + "/rules", Handle: k.rules, Reply: RulesReply{},
			Summary: "The payees that always get a category."},
		{Method: "DELETE", Path: base + "/rules/{rule}", Handle: k.removeRule,
			Summary: "Forgets a rule, named by its words. Answers 204."},
	}
}

// answer writes an error for a person.
func (k *Keeper) answer(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, money.ErrNotFound):
		api.Error(w, r, http.StatusNotFound, "not_found", money.ErrNotFound.Error())
	case errors.Is(err, money.ErrInvalid):
		api.Error(w, r, http.StatusBadRequest, "invalid", plainly(err, money.ErrInvalid))
	case errors.Is(err, simplefin.ErrToken):
		api.Error(w, r, http.StatusBadRequest, "bad_token", plainly(err, simplefin.ErrToken))
	case errors.As(err, &tooBig):
		api.Error(w, r, http.StatusRequestEntityTooLarge, "too_large", "the file is larger than one may be")
	default:
		k.logf("%s money for tenant %s: %v", c.RequestID, c.Store.TenantID(), err)
		api.Error(w, r, http.StatusInternalServerError, "failed", "the call failed")
	}
}

func (k *Keeper) done(w http.ResponseWriter, r *http.Request, c api.Call, err error) {
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (k *Keeper) overview(w http.ResponseWriter, r *http.Request, c api.Call) {
	p, err := ReadPerson(r.Context(), c.Store)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	now := p.Now(k.o.Now())
	reply := OverviewReply{Today: now.Format("2006-01-02"), Reading: k.Reading(c.Store.TenantID()), Hosted: p.Hosted}
	if reply.Overview, err = money.MonthOf(r.Context(), c.Store, r.URL.Query().Get("month"), now, p.StaleAfter); err == nil {
		reply.Offered, err = money.Categories(r.Context(), c.Store, p.Categories)
	}
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, reply)
}

func (k *Keeper) rows(w http.ResponseWriter, r *http.Request, c api.Call) {
	q := r.URL.Query()
	f := money.Find{Month: q.Get("month"), Account: q.Get("account"), Category: q.Get("category"), None: q.Get("none") == "true", Words: q.Get("q"), Before: q.Get("before"), Limit: pageOfRows}
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		f.Limit = min(n, mostRows)
	}
	page, err := money.Rows(r.Context(), c.Store, f)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, page)
}

func (k *Keeper) changeRow(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b money.RowChange
	if api.ReadJSON(w, r, &b) {
		k.done(w, r, c, money.ChangeRow(r.Context(), c.Store, r.PathValue("row"), b, k.o.Now()))
	}
}

func (k *Keeper) changeAccount(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b money.AccountChange
	if api.ReadJSON(w, r, &b) {
		k.done(w, r, c, money.ChangeAccount(r.Context(), c.Store, r.PathValue("account"), b))
	}
}

func (k *Keeper) removeAccount(w http.ResponseWriter, r *http.Request, c api.Call) {
	k.done(w, r, c, money.ForgetAccount(r.Context(), c.Store, r.PathValue("account")))
}

func (k *Keeper) connect(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b ConnectBody
	if !api.ReadJSON(w, r, &b) {
		return
	}
	access, err := simplefin.Claim(r.Context(), k.client, b.SetupToken)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	// The secret first: a connection with no address could not say what it is.
	id := money.NewConnectionID()
	if err = c.Store.Secrets().Set(secretName(id), access); err == nil {
		if err = money.AddConnection(r.Context(), c.Store, id, "simplefin", b.Name, k.o.Now()); err != nil {
			c.Store.Secrets().Delete(secretName(id))
		}
	}
	if err == nil {
		err = k.readSoon(r.Context(), c.Store, id)
	}
	list, lerr := money.Connections(r.Context(), c.Store)
	if err = errors.Join(err, lerr); err != nil {
		k.answer(w, r, c, err)
		return
	}
	for _, x := range list {
		if x.ID == id {
			api.WriteJSON(w, http.StatusCreated, x)
			return
		}
	}
	k.answer(w, r, c, money.ErrNotFound)
}

func (k *Keeper) disconnect(w http.ResponseWriter, r *http.Request, c api.Call) {
	id := r.PathValue("connection")
	err := money.RemoveConnection(r.Context(), c.Store, id)
	if err == nil {
		err = c.Store.Secrets().Delete(secretName(id))
	}
	k.done(w, r, c, err)
}

func (k *Keeper) readNow(w http.ResponseWriter, r *http.Request, c api.Call) {
	if err := k.readSoon(r.Context(), c.Store, ""); err != nil {
		k.answer(w, r, c, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (k *Keeper) file(w http.ResponseWriter, r *http.Request, c api.Call) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	q := r.URL.Query()
	f, err := money.Read(raw, q.Get("flip") == "true")
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	reply := FileReply{Kind: f.Kind, Rows: len(f.Rows) + len(f.Pay), Left: f.Left, First: []FileLine{}}
	for i, x := range f.Rows {
		if x.Cents > 0 {
			reply.In += x.Cents
		} else {
			reply.Out -= x.Cents
		}
		if i < firstLines {
			reply.First = append(reply.First, FileLine{x.Day, x.Payee, x.Cents})
		}
	}
	for i, x := range f.Pay {
		if i < firstLines && x.Gross != nil {
			reply.First = append(reply.First, FileLine{x.Day, x.Worker, *x.Gross})
		}
	}
	if q.Get("look") != "true" {
		im, err := money.Keep(r.Context(), c.Store, f, q.Get("name"), money.Into{AccountID: q.Get("account"), Name: q.Get("new_account"), Kind: q.Get("kind")}, k.o.Now())
		if err != nil {
			k.answer(w, r, c, err)
			return
		}
		reply.Kept = &im
	}
	api.WriteJSON(w, http.StatusOK, reply)
}

func (k *Keeper) takeBack(w http.ResponseWriter, r *http.Request, c api.Call) {
	k.done(w, r, c, money.TakeBack(r.Context(), c.Store, r.PathValue("file")))
}

func (k *Keeper) budget(w http.ResponseWriter, r *http.Request, c api.Call) {
	var b BudgetBody
	if api.ReadJSON(w, r, &b) {
		k.done(w, r, c, money.SetBudget(r.Context(), c.Store, b.Category, b.Month, b.Cents))
	}
}

func (k *Keeper) rules(w http.ResponseWriter, r *http.Request, c api.Call) {
	rules, err := money.Rules(r.Context(), c.Store)
	if err != nil {
		k.answer(w, r, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, RulesReply{Rules: rules})
}

func (k *Keeper) removeRule(w http.ResponseWriter, r *http.Request, c api.Call) {
	k.done(w, r, c, money.RemoveRule(r.Context(), c.Store, r.PathValue("rule")))
}
