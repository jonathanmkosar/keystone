// Package sharedconnectors keeps the admin's connectors (P7-10): connectors
// the admin gives everyone, or one person, kept in data/admin/connectors.db
// with their tokens in the install vault, data/admin/secrets.bin. A person
// sees them by name and state and cannot change them; each call of one runs
// for the person who made it (internal/connectors) and is counted for the
// install in the shared service ledger (internal/sharedservice).
//
// The package keeps entries and nothing else. It reaches no server and
// reads no person's record: the rules an entry is checked against (a
// person's connector rules, decision 0311) and the names people already use
// are functions its caller gives (Hooks), so the admin's view can keep the
// entries without reaching a package that holds a person's content
// (decision 0655). No function here returns a token but Token, which only
// the connectors' session code calls. docs/architecture/connectors.md, "The
// admin's connectors", is the whole of it.
package sharedconnectors

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/jonathanmkosar/keystone/internal/secrets"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
)

// File is the database of the admin's connectors, in data/admin/.
const File = "connectors.db"

// ForEveryone is the For of a general connector. Any other For is one
// person's id.
const ForEveryone = "everyone"

// The transports an admin's connector may have. P7-11 adds builtin, for
// Keystone's own weather tools.
const (
	TransportStdio = "stdio"
	TransportHTTP  = "http"
	// TransportBuiltin is a connector whose tools are Keystone's own, run
	// in process: weather (P7-11). Keystone makes it; the admin switches it
	// off and never removes it, and it takes no token.
	TransportBuiltin = "builtin"
)

// Who added one.
const (
	ByAdmin       = "admin"
	ByCommandLine = "command line"
	// ByKeystone is a built-in connector Keystone made for the install.
	ByKeystone = "keystone"
)

// ServicePrefix starts the name an admin's connector has in the shared
// service ledger.
const ServicePrefix = "connector:"

// Service is the ledger's name for the connector name.
func Service(name string) string { return ServicePrefix + name }

// SecretPrefix starts the name of a connector's token in the install vault.
const SecretPrefix = "connector."

// Entry is one of the admin's connectors as the admin or the command line
// gives it.
type Entry struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Transport string `json:"transport"`

	// A stdio connector's program, from the command line only (decision
	// 0310).
	Command  string            `json:"command,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	TokenEnv string            `json:"token_env,omitempty"`

	// A remote connector's address, under a person's address rules.
	URL   string `json:"url,omitempty"`
	Local bool   `json:"local,omitempty"`

	// For is ForEveryone or one person's id.
	For string `json:"for"`
	// Limits are counted for the whole install.
	Limits  sharedservice.Limits `json:"limits"`
	Enabled bool                 `json:"enabled"`
	// Outside says its results are outside content. True unless the admin
	// says otherwise.
	Outside bool `json:"outside"`
}

// Tool is one tool a connector listed, under the server's own name.
type Tool struct {
	Tool        string          `json:"tool"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	ReadOnly    bool            `json:"read_only"`
}

// Kept is an entry as data/admin/connectors.db holds it.
type Kept struct {
	Entry
	// Secret is the name of its token in the install vault, set when a
	// token was stored: connector.<name>.
	Secret  string    `json:"secret,omitempty"`
	AddedBy string    `json:"added_by"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	Listed  time.Time `json:"listed,omitzero"`
	Problem string    `json:"problem,omitempty"`
	Tools   []Tool    `json:"tools"`
}

// DisplayName is the label, or the name when it has none.
func (e Entry) DisplayName() string {
	if strings.TrimSpace(e.Label) != "" {
		return e.Label
	}
	return e.Name
}

// Hooks are what the caller knows that this package does not.
type Hooks struct {
	// Check checks an entry as a person's connector is checked (name,
	// label, transport, command or address): internal/connectors.Check.
	Check func(Entry) error
	// Taken says a name is a person's own connector's: anyone's for a
	// general connector, that person's for one person's. Nil means no
	// person's names are checked.
	Taken func(ctx context.Context, name, forWhom string) (bool, error)
	// People says a person's id is a person on the install.
	People func(id string) bool
}

// Errors the routes and the command turn into answers.
var (
	ErrNotFound = errors.New("the admin has no connector of that name")
	ErrExists   = errors.New("that name is taken: by another of the admin's connectors, or a person's own")
	ErrBad      = errors.New("the connector is refused")
)

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBad, fmt.Sprintf(format, args...))
}

var personShape = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Set is the admin's connectors of one install.
type Set struct {
	folder string
	vault  *secrets.Vault
	hooks  Hooks
	now    func() time.Time
}

// Open returns the admin's connectors kept in folder (data/admin/), with
// tokens in vault (the install vault). It writes nothing until one is
// added.
func Open(folder string, vault *secrets.Vault, hooks Hooks) *Set {
	return &Set{folder: folder, vault: vault, hooks: hooks, now: time.Now}
}

const schema = `
CREATE TABLE IF NOT EXISTS admin_connectors (
	name       TEXT PRIMARY KEY,
	label      TEXT NOT NULL DEFAULT '',
	transport  TEXT NOT NULL,
	command    TEXT NOT NULL DEFAULT '',
	args       TEXT NOT NULL DEFAULT '[]',
	env        TEXT NOT NULL DEFAULT '{}',
	token_env  TEXT NOT NULL DEFAULT '',
	url        TEXT NOT NULL DEFAULT '',
	local      INTEGER NOT NULL DEFAULT 0,
	for_whom   TEXT NOT NULL,
	per_minute INTEGER NOT NULL DEFAULT 0,
	per_hour   INTEGER NOT NULL DEFAULT 0,
	per_day    INTEGER NOT NULL DEFAULT 0,
	per_month  INTEGER NOT NULL DEFAULT 0,
	secret     TEXT NOT NULL DEFAULT '',
	enabled    INTEGER NOT NULL DEFAULT 1,
	outside    INTEGER NOT NULL DEFAULT 1,
	added_by   TEXT NOT NULL,
	listed_at  TEXT NOT NULL DEFAULT '',
	problem    TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS admin_connector_tools (
	connector   TEXT NOT NULL REFERENCES admin_connectors(name) ON DELETE CASCADE,
	position    INTEGER NOT NULL,
	tool        TEXT NOT NULL,
	title       TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	schema      TEXT NOT NULL,
	read_only   INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (connector, position)
);`

const timeLayout = "2006-01-02T15:04:05.000Z"

func (st *Set) stamp() string { return st.now().UTC().Format(timeLayout) }

// use opens the database for one piece of work. When it is not there and
// write is false, f gets nil.
func (st *Set) use(write bool, f func(db *sql.DB) error) error {
	path := filepath.Join(st.folder, File)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if !write {
			return f(nil)
		}
		if err := os.MkdirAll(st.folder, 0o700); err != nil {
			return err
		}
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_txlock=immediate&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(on)"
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

const columns = `name, label, transport, command, args, env, token_env, url, local, for_whom, per_minute, per_hour, per_day, per_month, secret, enabled, outside, added_by, listed_at, problem, created_at, updated_at`

func scan(sc interface{ Scan(...any) error }) (Kept, error) {
	var k Kept
	var args, env, listed, created, updated string
	err := sc.Scan(&k.Name, &k.Label, &k.Transport, &k.Command, &args, &env, &k.TokenEnv, &k.URL, &k.Local, &k.For,
		&k.Limits.PerMinute, &k.Limits.PerHour, &k.Limits.PerDay, &k.Limits.PerMonth, &k.Secret, &k.Enabled, &k.Outside,
		&k.AddedBy, &listed, &k.Problem, &created, &updated)
	if err != nil {
		return Kept{}, err
	}
	if json.Unmarshal([]byte(args), &k.Args) != nil || json.Unmarshal([]byte(env), &k.Env) != nil {
		return Kept{}, fmt.Errorf("the admin's connector %s: its stored command does not read", k.Name)
	}
	for _, x := range []struct {
		text string
		into *time.Time
	}{{created, &k.Created}, {updated, &k.Updated}, {listed, &k.Listed}} {
		if x.text != "" {
			if *x.into, err = time.Parse(timeLayout, x.text); err != nil {
				return Kept{}, err
			}
		}
	}
	return k, nil
}

func tools(db *sql.DB, name string) ([]Tool, error) {
	rows, err := db.Query("SELECT tool, title, description, schema, read_only FROM admin_connector_tools WHERE connector = ? ORDER BY position", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tool{}
	for rows.Next() {
		var t Tool
		var schema string
		if err := rows.Scan(&t.Tool, &t.Title, &t.Description, &schema, &t.ReadOnly); err != nil {
			return nil, err
		}
		t.Schema = json.RawMessage(schema)
		out = append(out, t)
	}
	return out, rows.Err()
}

// List returns every one of the admin's connectors, by name, with the tools
// each last listed.
func (st *Set) List(ctx context.Context) ([]Kept, error) {
	var out []Kept
	err := st.use(false, func(db *sql.DB) error {
		if db == nil {
			return nil
		}
		rows, err := db.QueryContext(ctx, "SELECT "+columns+" FROM admin_connectors ORDER BY name")
		if err != nil {
			return err
		}
		for rows.Next() {
			k, err := scan(rows)
			if err != nil {
				rows.Close()
				return err
			}
			out = append(out, k)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			if out[i].Tools, err = tools(db, out[i].Name); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}

// Get returns one.
func (st *Set) Get(ctx context.Context, name string) (Kept, error) {
	all, err := st.List(ctx)
	if err != nil {
		return Kept{}, err
	}
	for _, k := range all {
		if k.Name == name {
			return k, nil
		}
	}
	return Kept{}, ErrNotFound
}

// For returns the enabled connectors one person gets, in the order a chat
// is offered them: the admin's for that person, then the general ones not
// named in off (their connectors.general_off). Each group is by name.
func (st *Set) For(ctx context.Context, person string, off []string) ([]Kept, error) {
	all, err := st.Gets(ctx, person, off)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, k := range all {
		if k.Enabled {
			out = append(out, k)
		}
	}
	return out, nil
}

// Gets returns every connector one person gets, enabled or not, in the
// order For gives: theirs, then the general ones not switched off for them.
func (st *Set) Gets(ctx context.Context, person string, off []string) ([]Kept, error) {
	all, err := st.List(ctx)
	if err != nil {
		return nil, err
	}
	var mine, general []Kept
	for _, k := range all {
		switch {
		case k.For == person && person != "":
			mine = append(mine, k)
		case k.For == ForEveryone && !slices.Contains(off, k.Name):
			general = append(general, k)
		}
	}
	return append(mine, general...), nil
}

// Reserved returns the names a person's own new connector may not take:
// the admin's general connectors and theirs.
func (st *Set) Reserved(ctx context.Context, person string) ([]string, error) {
	all, err := st.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, k := range all {
		if k.For == ForEveryone || k.For == person {
			out = append(out, k.Name)
		}
	}
	return out, nil
}

// normal fills what an entry leaves out.
func normal(e Entry) Entry {
	e.Label = strings.TrimSpace(e.Label)
	e.Command = strings.TrimSpace(e.Command)
	e.URL = strings.TrimSpace(e.URL)
	e.For = strings.TrimSpace(e.For)
	if e.For == "" {
		e.For = ForEveryone
	}
	if e.Args == nil {
		e.Args = []string{}
	}
	if e.Env == nil {
		e.Env = map[string]string{}
	}
	return e
}

// check says what is wrong with an entry: a person's rules, then its own.
func (st *Set) check(e Entry) error {
	if st.hooks.Check == nil {
		return errors.New("sharedconnectors: no check was given, so nothing is written")
	}
	if err := st.hooks.Check(e); err != nil {
		return fmt.Errorf("%w: %s", ErrBad, strings.TrimPrefix(err.Error(), "the connector is refused: "))
	}
	switch {
	case e.Transport != TransportHTTP && e.Transport != TransportStdio && e.Transport != TransportBuiltin:
		return bad("the admin's connector is a remote one (http), a program on this machine (stdio) or one built into Keystone (builtin)")
	case e.For != ForEveryone && !personShape.MatchString(e.For):
		return bad("it is for everyone, or for one person, named by their id")
	case e.For != ForEveryone && st.hooks.People != nil && !st.hooks.People(e.For):
		return bad("there is no person with that id")
	}
	if err := e.Limits.Check(); err != nil {
		return bad("%s", err.Error())
	}
	return nil
}

// Add keeps a new connector, and its token when one is given, in the
// install vault as connector.<name>. by is ByAdmin or ByCommandLine.
func (st *Set) Add(ctx context.Context, e Entry, token, by string) (Kept, error) {
	e = normal(e)
	if err := st.check(e); err != nil {
		return Kept{}, err
	}
	if st.hooks.Taken != nil {
		taken, err := st.hooks.Taken(ctx, e.Name, e.For)
		if err != nil {
			return Kept{}, err
		}
		if taken {
			return Kept{}, ErrExists
		}
	}
	secret := ""
	if token != "" {
		secret = SecretPrefix + e.Name
	}
	args, _ := json.Marshal(e.Args)
	env, _ := json.Marshal(e.Env)
	err := st.use(true, func(db *sql.DB) error {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM admin_connectors WHERE name = ?", e.Name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrExists
		}
		if token != "" {
			if err := st.vault.Set(secret, token); err != nil {
				return fmt.Errorf("the token could not be stored in the install vault: %w", err)
			}
		}
		now := st.stamp()
		_, err := db.ExecContext(ctx, "INSERT INTO admin_connectors("+columns+") VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', ?, ?)",
			e.Name, e.Label, e.Transport, e.Command, string(args), string(env), e.TokenEnv, e.URL, e.Local, e.For,
			e.Limits.PerMinute, e.Limits.PerHour, e.Limits.PerDay, e.Limits.PerMonth, secret, e.Enabled, e.Outside, by, now, now)
		return err
	})
	if err != nil {
		return Kept{}, err
	}
	return st.Get(ctx, e.Name)
}

// Update replaces a connector's entry. Its name stays. What it listed is
// let go when its transport, address or command changed, since another
// server may be there now. A connector moved to another person, or made
// general, is checked against the names people use again.
func (st *Set) Update(ctx context.Context, e Entry) (Kept, error) {
	e = normal(e)
	old, err := st.Get(ctx, e.Name)
	if err != nil {
		return Kept{}, err
	}
	if err := st.check(e); err != nil {
		return Kept{}, err
	}
	if e.For != old.For && st.hooks.Taken != nil {
		taken, err := st.hooks.Taken(ctx, e.Name, e.For)
		if err != nil {
			return Kept{}, err
		}
		if taken {
			return Kept{}, ErrExists
		}
	}
	args, _ := json.Marshal(e.Args)
	env, _ := json.Marshal(e.Env)
	moved := old.Transport != e.Transport || old.URL != e.URL || old.Local != e.Local || old.Command != e.Command || !slices.Equal(old.Args, e.Args)
	err = st.use(true, func(db *sql.DB) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE admin_connectors SET label = ?, transport = ?, command = ?, args = ?, env = ?, token_env = ?, url = ?, local = ?,
			for_whom = ?, per_minute = ?, per_hour = ?, per_day = ?, per_month = ?, enabled = ?, outside = ?, updated_at = ? WHERE name = ?`,
			e.Label, e.Transport, e.Command, string(args), string(env), e.TokenEnv, e.URL, e.Local, e.For,
			e.Limits.PerMinute, e.Limits.PerHour, e.Limits.PerDay, e.Limits.PerMonth, e.Enabled, e.Outside, st.stamp(), e.Name); err != nil {
			return err
		}
		if moved {
			if _, err := tx.ExecContext(ctx, "DELETE FROM admin_connector_tools WHERE connector = ?", e.Name); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE admin_connectors SET listed_at = '', problem = '' WHERE name = ?", e.Name); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
	if err != nil {
		return Kept{}, err
	}
	return st.Get(ctx, e.Name)
}

// SetToken stores a connector's token in the install vault, or with an
// empty token takes it away. The token is never read back but by the
// session code.
func (st *Set) SetToken(ctx context.Context, name, token string) (Kept, error) {
	k, err := st.Get(ctx, name)
	if err != nil {
		return Kept{}, err
	}
	if k.Transport == TransportBuiltin && token != "" {
		return Kept{}, bad("a connector built into Keystone takes no token")
	}
	secret := SecretPrefix + name
	err = st.use(true, func(db *sql.DB) error {
		if token == "" {
			if err := st.vault.Delete(secret); err != nil {
				return err
			}
			secret = ""
		} else if err := st.vault.Set(secret, token); err != nil {
			return fmt.Errorf("the token could not be stored in the install vault: %w", err)
		}
		_, err := db.ExecContext(ctx, "UPDATE admin_connectors SET secret = ?, updated_at = ? WHERE name = ?", secret, st.stamp(), name)
		return err
	})
	if err != nil {
		return Kept{}, err
	}
	return st.Get(ctx, name)
}

// HasToken says a token is stored for the connector.
func (st *Set) HasToken(k Kept) bool {
	if k.Secret == "" {
		return false
	}
	v, ok, err := st.vault.Get(k.Secret)
	return err == nil && ok && v != ""
}

// Token returns a connector's token for a session with its server. Only
// internal/connectors' session code calls it; nothing that answers a route
// does.
func (st *Set) Token(k Kept) (string, error) {
	if k.Secret == "" {
		return "", nil
	}
	v, ok, err := st.vault.Get(k.Secret)
	switch {
	case err != nil:
		return "", errors.New("its token could not be read from the install vault")
	case !ok || v == "":
		return "", fmt.Errorf("its token, stored as %s in the install vault, is missing: the admin stores it again", k.Secret)
	}
	return v, nil
}

// Remove removes a connector, its tools and its token. Its counts in the
// ledger are the caller's to forget.
func (st *Set) Remove(ctx context.Context, name string) error {
	k, err := st.Get(ctx, name)
	if err != nil {
		return err
	}
	if k.Transport == TransportBuiltin {
		return bad("a connector built into Keystone is switched off, for everyone or for one person, and never removed")
	}
	return st.use(true, func(db *sql.DB) error {
		if k.Secret != "" {
			if err := st.vault.Delete(k.Secret); err != nil {
				return err
			}
		}
		_, err := db.ExecContext(ctx, "DELETE FROM admin_connectors WHERE name = ?", name)
		return err
	})
}

// SaveTools keeps what a connector listed, or why it could not be reached.
// A failure keeps the tools it listed before.
func (st *Set) SaveTools(ctx context.Context, name string, listed []Tool, problem string, maxTools int) error {
	return st.use(true, func(db *sql.DB) error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if problem != "" {
			if _, err := tx.ExecContext(ctx, "UPDATE admin_connectors SET problem = ? WHERE name = ?", clip(problem, 600), name); err != nil {
				return err
			}
			return tx.Commit()
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM admin_connector_tools WHERE connector = ?", name); err != nil {
			return err
		}
		seen := map[string]bool{}
		pos := 0
		for _, t := range listed {
			if maxTools > 0 && pos >= maxTools {
				break
			}
			if strings.TrimSpace(t.Tool) == "" || len(t.Tool) > 200 || seen[t.Tool] || !schemaObject(t.Schema) {
				continue
			}
			seen[t.Tool] = true
			if _, err := tx.ExecContext(ctx, "INSERT INTO admin_connector_tools(connector, position, tool, title, description, schema, read_only) VALUES(?, ?, ?, ?, ?, ?, ?)",
				name, pos, t.Tool, clip(t.Title, 200), clip(t.Description, 4000), string(t.Schema), t.ReadOnly); err != nil {
				return err
			}
			pos++
		}
		if _, err := tx.ExecContext(ctx, "UPDATE admin_connectors SET listed_at = ?, problem = '' WHERE name = ?", st.stamp(), name); err != nil {
			return err
		}
		return tx.Commit()
	})
}

func schemaObject(raw json.RawMessage) bool {
	var v map[string]json.RawMessage
	return len(raw) > 0 && json.Unmarshal(raw, &v) == nil && v != nil
}

func clip(s string, most int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= most {
		return s
	}
	return string(r[:most-1]) + "…"
}
