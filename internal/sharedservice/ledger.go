package sharedservice

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// File is the ledger's database, in data/admin/.
const File = "services.db"

const schema = `
CREATE TABLE IF NOT EXISTS service_states (
	name  TEXT PRIMARY KEY,
	data  TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS service_counts (
	name   TEXT NOT NULL,
	span   TEXT NOT NULL,
	start  TEXT NOT NULL,
	calls  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (name, span, start)
);
CREATE TABLE IF NOT EXISTS service_use (
	name   TEXT NOT NULL,
	person TEXT NOT NULL,
	month  TEXT NOT NULL,
	calls  INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (name, person, month)
);`

const stamp = "2006-01-02T15:04:05Z"

// Ledger keeps the states and counts of the install's shared services, in
// data/admin/services.db. The database is opened for each piece of work
// and made when the first call is counted, as data/admin/search.db is. One
// Ledger is kept for each folder, so every caller in the server shares its
// lock and its soft tests in flight.
type Ledger struct {
	folder string
	mu     sync.Mutex
	// testing holds the services a soft test is in flight for: never two
	// at a time in the server.
	testing map[string]bool
}

var ledgers sync.Map

// Open returns the ledger of the install folder folder (data/admin/). It
// writes nothing until a call is counted.
func Open(folder string) *Ledger {
	if v, ok := ledgers.Load(folder); ok {
		return v.(*Ledger)
	}
	v, _ := ledgers.LoadOrStore(folder, &Ledger{folder: folder, testing: map[string]bool{}})
	return v.(*Ledger)
}

// use opens the database for one piece of work. When it is not there and
// write is false, f gets nil.
func (l *Ledger) use(write bool, f func(db *sql.DB) error) error {
	path := filepath.Join(l.folder, File)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if !write {
			return f(nil)
		}
		if err := os.MkdirAll(l.folder, 0o700); err != nil {
			return err
		}
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_txlock=immediate&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("data/admin/%s: %w", File, err)
	}
	return f(db)
}

func readState(db *sql.DB, name string) (State, error) {
	var s State
	if db == nil {
		return s, nil
	}
	var data string
	err := db.QueryRow("SELECT data FROM service_states WHERE name = ?", name).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(data), &s); err != nil {
		return State{}, fmt.Errorf("the state of %s does not read: %w", name, err)
	}
	return s, nil
}

func saveState(db *sql.DB, name string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO service_states(name, data) VALUES(?, ?) ON CONFLICT(name) DO UPDATE SET data = excluded.data", name, string(data))
	return err
}

// counts returns the calls counted in each window that holds now.
func counts(db *sql.DB, name string, now time.Time) (map[Window]int, error) {
	out := map[Window]int{}
	if db == nil {
		return out, nil
	}
	for _, w := range Windows {
		var n int
		err := db.QueryRow("SELECT calls FROM service_counts WHERE name = ? AND span = ? AND start = ?", name, string(w), w.Start(now).Format(stamp)).Scan(&n)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		out[w] = n
	}
	return out, nil
}

// Call is one call asked of a shared service.
type Call struct {
	// Service is the service's name in the ledger, such as connector:notes
	// or weather.openmeteo.
	Service string
	// Person is the id of the person the call is made for, whose use is
	// counted for the admin. Empty for work of the install's own.
	Person string
	// KeyPrint is a fingerprint of the token the call would send, so a
	// refused token that was changed is seen. Empty when it sends none.
	KeyPrint string
	Limits   Limits
	Rules    Rules
	Now      time.Time
}

// Ticket is a call the ledger let through. Done says how it went.
type Ticket struct {
	l    *Ledger
	call Call
	// Test says the call is a soft test, let through alone.
	Test bool
	done bool
}

// Admit lets a call through, or refuses it with a *Closed that says when
// the service is expected back. A call let through is counted at once, in
// every window and for its person, so calls made at the same moment cannot
// pass a limit together. A window whose count has reached the limit less
// the reserve puts the service out until the window ends. An out or
// failing service whose soft test is due lets this one call through alone,
// as its test.
func (l *Ledger) Admit(ctx context.Context, c Call) (*Ticket, error) {
	if c.Service == "" {
		return nil, errors.New("sharedservice: a call names no service")
	}
	if c.Now.IsZero() {
		c.Now = time.Now()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var t *Ticket
	var refusal *Closed
	err := l.use(true, func(db *sql.DB) error {
		s, err := readState(db, c.Service)
		if err != nil {
			return err
		}
		before := s
		s = settle(s, c.Now, c.KeyPrint)
		test := false
		switch s.Name() {
		case StateRefused, StateCooling:
			refusal = closed(c.Service, s)
		case StateOut, StateFailing:
			if testDue(s, c.Now) && !l.testing[c.Service] {
				test = true
			} else {
				refusal = closed(c.Service, s)
			}
		}
		if refusal == nil && !test {
			got, err := counts(db, c.Service, c.Now)
			if err != nil {
				return err
			}
			for _, w := range Windows {
				limit := c.Limits.Of(w)
				if cp := c.Rules.Cap(limit); cp > 0 && got[w] >= cp {
					s = c.Rules.out(s, spentWords(w, limit, c.Rules.ReservePercent), w.End(w.Start(c.Now)), c.Now)
					refusal = closed(c.Service, s)
					break
				}
			}
		}
		if s != before {
			if err := saveState(db, c.Service, s); err != nil {
				return err
			}
		}
		if refusal != nil {
			return nil
		}
		if err := count(db, c); err != nil {
			return err
		}
		if test {
			l.testing[c.Service] = true
		}
		t = &Ticket{l: l, call: c, Test: test}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if refusal != nil {
		return nil, refusal
	}
	return t, nil
}

func spentWords(w Window, limit, reserve int) string {
	if reserve > 0 {
		return fmt.Sprintf("the install's %d calls a %s are spent, less the %d%% held in reserve", limit, w, reserve)
	}
	return fmt.Sprintf("the install's %d calls a %s are spent", limit, w)
}

// count counts one call in every window and for its person, and lets go of
// minute and hour counts more than two days old.
func count(db *sql.DB, c Call) error {
	for _, w := range Windows {
		if _, err := db.Exec(`INSERT INTO service_counts(name, span, start, calls) VALUES(?, ?, ?, 1)
			ON CONFLICT(name, span, start) DO UPDATE SET calls = calls + 1`, c.Service, string(w), w.Start(c.Now).Format(stamp)); err != nil {
			return err
		}
	}
	if _, err := db.Exec(`INSERT INTO service_use(name, person, month, calls) VALUES(?, ?, ?, 1)
		ON CONFLICT(name, person, month) DO UPDATE SET calls = calls + 1`, c.Service, c.Person, Month.Start(c.Now).Format(stamp)); err != nil {
		return err
	}
	_, err := db.Exec("DELETE FROM service_counts WHERE span IN ('minute', 'hour') AND start < ?", c.Now.Add(-48*time.Hour).UTC().Format(stamp))
	return err
}

// Done says how a call that was let through went, and moves the service's
// state. now is when it ended; zero is now. A ticket is done once.
func (t *Ticket) Done(ctx context.Context, o Outcome, now time.Time) error {
	if t == nil || t.done {
		return nil
	}
	t.done = true
	if now.IsZero() {
		now = time.Now()
	}
	l := t.l
	l.mu.Lock()
	defer l.mu.Unlock()
	if t.Test {
		delete(l.testing, t.call.Service)
	}
	return l.use(true, func(db *sql.DB) error {
		s, err := readState(db, t.call.Service)
		if err != nil {
			return err
		}
		next := t.call.Rules.after(s, o, t.Test, t.call.KeyPrint, now)
		if next == s {
			return nil
		}
		return saveState(db, t.call.Service, next)
	})
}

// Probe runs a check of a service that costs no call, such as listing a
// connector's tools, and moves its state by how it went. Unless force is
// set it runs only when a soft test is due and none is in flight, and
// reports whether it ran. An admin's "check now" forces it.
func (l *Ledger) Probe(ctx context.Context, c Call, force bool, check func(ctx context.Context) Outcome) (bool, error) {
	if c.Now.IsZero() {
		c.Now = time.Now()
	}
	l.mu.Lock()
	var s State
	err := l.use(false, func(db *sql.DB) (err error) {
		s, err = readState(db, c.Service)
		return err
	})
	if err != nil {
		l.mu.Unlock()
		return false, err
	}
	s = settle(s, c.Now, c.KeyPrint)
	if l.testing[c.Service] || !force && !testDue(s, c.Now) {
		l.mu.Unlock()
		return false, nil
	}
	l.testing[c.Service] = true
	l.mu.Unlock()
	o := check(ctx)
	t := &Ticket{l: l, call: c, Test: true}
	if o.Why == Answered && force {
		t.Test = true
	}
	return true, t.Done(ctx, o, c.Now)
}

// PersonUse is one person's calls of a service this month.
type PersonUse struct {
	Person string `json:"person"`
	Calls  int    `json:"calls"`
}

// Standing is where a service stands now, for the screens.
type Standing struct {
	State State `json:"state"`
	// Back is when a service that takes no calls is expected back.
	Back time.Time `json:"back,omitzero"`
	// Minute, Hour, Day and Month are the calls counted in the windows
	// that hold now.
	Minute int `json:"minute"`
	Hour   int `json:"hour"`
	Day    int `json:"day"`
	Month  int `json:"month"`
	// Limits are the service's limits, and Caps each less the reserve.
	Limits Limits `json:"limits"`
	Caps   Limits `json:"caps"`
	// Use is each person's calls this month, most first.
	Use []PersonUse `json:"use"`
}

// Stand returns where a service stands now. It writes nothing.
func (l *Ledger) Stand(ctx context.Context, c Call) (Standing, error) {
	if c.Now.IsZero() {
		c.Now = time.Now()
	}
	out := Standing{Limits: c.Limits, Use: []PersonUse{}}
	out.Caps = Limits{PerMinute: c.Rules.Cap(c.Limits.PerMinute), PerHour: c.Rules.Cap(c.Limits.PerHour), PerDay: c.Rules.Cap(c.Limits.PerDay), PerMonth: c.Rules.Cap(c.Limits.PerMonth)}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.use(false, func(db *sql.DB) error {
		s, err := readState(db, c.Service)
		if err != nil {
			return err
		}
		out.State = settle(s, c.Now, c.KeyPrint)
		if out.State.Name() != StateReady {
			out.Back = closed(c.Service, out.State).Back
		}
		got, err := counts(db, c.Service, c.Now)
		if err != nil {
			return err
		}
		out.Minute, out.Hour, out.Day, out.Month = got[Minute], got[Hour], got[Day], got[Month]
		if db == nil {
			return nil
		}
		rows, err := db.Query("SELECT person, calls FROM service_use WHERE name = ? AND month = ?", c.Service, Month.Start(c.Now).Format(stamp))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u PersonUse
			if err := rows.Scan(&u.Person, &u.Calls); err != nil {
				return err
			}
			out.Use = append(out.Use, u)
		}
		return rows.Err()
	})
	sort.Slice(out.Use, func(i, j int) bool {
		if out.Use[i].Calls != out.Use[j].Calls {
			return out.Use[i].Calls > out.Use[j].Calls
		}
		return out.Use[i].Person < out.Use[j].Person
	})
	return out, err
}

// Forget removes a service's state and counts, as when the connector it was
// is removed: a later one of the same name starts ready, with nothing
// counted.
func (l *Ledger) Forget(ctx context.Context, service string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.use(false, func(db *sql.DB) error {
		if db == nil {
			return nil
		}
		for _, table := range []string{"service_states", "service_counts", "service_use"} {
			if _, err := db.Exec("DELETE FROM "+table+" WHERE name = ?", service); err != nil {
				return err
			}
		}
		return nil
	})
}
