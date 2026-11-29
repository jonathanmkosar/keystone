package adminview

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/sharedservice"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// The admin's connectors (P7-10): connectors for everyone or for one
// person, kept in data/admin/connectors.db with their tokens in the
// install vault. Nothing here reads a person's record: the entries are the
// install's. A change to a connector for one person is written in that
// person's own audit log before it is made and after, as a change of their
// settings is, so they can see the admin gave them one or took it away.
// Reaching a server, and the names people use, are functions internal/app
// hands the view (ConnectorOptions), so this package reaches no network
// code and no package that holds a person's content.

// ConnectorOptions are what the view of the admin's connectors is made
// with.
type ConnectorOptions struct {
	// Hooks check an entry by a person's connector rules and against the
	// names people use: internal/connectors.Options.Hooks.
	Hooks sharedconnectors.Hooks
	// Check reaches a connector now and keeps what it lists:
	// internal/connectors.Options.ListShared.
	Check func(ctx context.Context, name string) (sharedconnectors.Kept, error)
	// Stand is where a connector stands in the shared service ledger:
	// internal/connectors.Options.Standing.
	Stand func(ctx context.Context, k sharedconnectors.Kept) (sharedservice.Standing, error)
}

// Connectors is the view of the admin's connectors.
type Connectors struct {
	v *View
	o ConnectorOptions
}

// NewConnectors returns the view of the admin's connectors of an install.
func NewConnectors(in *tenant.Install, o ConnectorOptions) *Connectors {
	return &Connectors{v: New(in), o: o}
}

func (c *Connectors) set() *sharedconnectors.Set {
	return sharedconnectors.Open(c.v.in.AdminFolder(), c.v.in.InstallVault(), c.o.Hooks)
}

// UseLine is one person's calls of an admin connector this month.
type UseLine struct {
	Person string `json:"person"`
	Name   string `json:"name"`
	Calls  int    `json:"calls"`
}

// AdminConnector is one of the admin's connectors as the admin sees it: its
// entry, whether its token is stored (never the token), the tools it
// listed, and where it stands: state, calls in each window against its
// limits less the reserve, and each person's calls this month.
type AdminConnector struct {
	Name      string `json:"name"`
	Label     string `json:"label"`
	Transport string `json:"transport"`
	// Command and Args are a command connector's, added from the command
	// line; its environment by its names only.
	Command  string   `json:"command,omitempty"`
	Args     []string `json:"args"`
	EnvNames []string `json:"env_names"`
	TokenEnv string   `json:"token_env,omitempty"`
	URL      string   `json:"url,omitempty"`
	Local    bool     `json:"local"`
	// For is everyone or a person's id, and ForName that person's name.
	For      string                  `json:"for"`
	ForName  string                  `json:"for_name,omitempty"`
	Limits   sharedservice.Limits    `json:"limits"`
	Enabled  bool                    `json:"enabled"`
	Outside  bool                    `json:"outside"`
	HasToken bool                    `json:"has_token"`
	AddedBy  string                  `json:"added_by"`
	Created  time.Time               `json:"created"`
	Updated  time.Time               `json:"updated"`
	Listed   time.Time               `json:"listed,omitzero"`
	Problem  string                  `json:"problem,omitempty"`
	Tools    []sharedconnectors.Tool `json:"tools"`

	State sharedservice.StateName `json:"state"`
	Why   string                  `json:"why,omitempty"`
	Back  time.Time               `json:"back,omitzero"`
	// Minute, Hour, Day and Month are the install's calls in the windows
	// that hold now, and Caps each limit less the reserve.
	Minute int                  `json:"minute"`
	Hour   int                  `json:"hour"`
	Day    int                  `json:"day"`
	Month  int                  `json:"month"`
	Caps   sharedservice.Limits `json:"caps"`
	Use    []UseLine            `json:"use"`
}

func (c *Connectors) names() map[string]string {
	out := map[string]string{}
	for _, t := range c.v.in.Tenants() {
		out[t.ID] = t.Name
	}
	return out
}

func (c *Connectors) row(ctx context.Context, set *sharedconnectors.Set, k sharedconnectors.Kept, names map[string]string) AdminConnector {
	env := []string{}
	for n := range k.Env {
		env = append(env, n)
	}
	sort.Strings(env)
	args := k.Args
	if args == nil {
		args = []string{}
	}
	tools := k.Tools
	if tools == nil {
		tools = []sharedconnectors.Tool{}
	}
	out := AdminConnector{Name: k.Name, Label: k.Label, Transport: k.Transport, Command: k.Command, Args: args, EnvNames: env, TokenEnv: k.TokenEnv,
		URL: k.URL, Local: k.Local, For: k.For, Limits: k.Limits, Enabled: k.Enabled, Outside: k.Outside, HasToken: set.HasToken(k),
		AddedBy: k.AddedBy, Created: k.Created, Updated: k.Updated, Listed: k.Listed, Problem: k.Problem, Tools: tools,
		State: sharedservice.StateReady, Use: []UseLine{}}
	if k.For != sharedconnectors.ForEveryone {
		out.ForName = names[k.For]
	}
	if c.o.Stand != nil {
		if st, err := c.o.Stand(ctx, k); err == nil {
			out.State, out.Why, out.Back = st.State.Name(), st.State.Why, st.Back
			out.Minute, out.Hour, out.Day, out.Month, out.Caps = st.Minute, st.Hour, st.Day, st.Month, st.Caps
			for _, u := range st.Use {
				out.Use = append(out.Use, UseLine{Person: u.Person, Name: names[u.Person], Calls: u.Calls})
			}
		}
	}
	return out
}

// List returns every one of the admin's connectors, general and for one
// person, with where each stands.
func (c *Connectors) List(ctx context.Context, a Asker) ([]AdminConnector, error) {
	if _, err := c.v.check(a); err != nil {
		return nil, err
	}
	set := c.set()
	all, err := set.List(ctx)
	if err != nil {
		return nil, err
	}
	names := c.names()
	out := []AdminConnector{}
	for _, k := range all {
		out = append(out, c.row(ctx, set, k, names))
	}
	return out, nil
}

// ErrCommandLineOnly is a command sent through the admin's routes: a
// connector that runs a program on this machine is added and changed from
// the command line only (decision 0310).
var ErrCommandLineOnly = errors.New("a connector that runs a command on this machine is added and changed from the command line only (go run ./tools/admin connector add), so that nobody signed in through a browser can run a program on it")

// touchFor writes a change of a connector for one person in their log,
// around f. A general connector's change is in the admin's log alone,
// through the door.
func (c *Connectors) touchFor(ctx context.Context, a Asker, by, person, name, old, new string, f func() error) error {
	if person == "" || person == sharedconnectors.ForEveryone {
		return f()
	}
	if !c.v.known(person) {
		return f() // refused by the entry's check, with no person to write to
	}
	return c.v.with(ctx, a, person, Touch{By: by, Key: "connector " + name, Old: old, New: new}, func(*tenant.Store) error { return f() })
}

// Add adds a remote connector, with its token when one is given. A command
// is refused: it is added from the command line.
func (c *Connectors) Add(ctx context.Context, a Asker, e sharedconnectors.Entry, token string) (AdminConnector, error) {
	acc, err := c.v.check(a)
	if err != nil {
		return AdminConnector{}, err
	}
	if e.Transport == sharedconnectors.TransportStdio || e.Command != "" || len(e.Args) > 0 || len(e.Env) > 0 || e.TokenEnv != "" {
		return AdminConnector{}, ErrCommandLineOnly
	}
	e.Transport = sharedconnectors.TransportHTTP
	set := c.set()
	var k sharedconnectors.Kept
	err = c.touchFor(ctx, a, acc.Name, strings.TrimSpace(e.For), e.Name, "", "added", func() (err error) {
		k, err = set.Add(ctx, e, token, sharedconnectors.ByAdmin)
		return err
	})
	if err != nil {
		return AdminConnector{}, err
	}
	return c.row(ctx, set, k, c.names()), nil
}

// ConnectorChange is a change to one of the admin's connectors. A field left nil
// stays as it is.
type ConnectorChange struct {
	Label   *string               `json:"label,omitempty"`
	URL     *string               `json:"url,omitempty"`
	Local   *bool                 `json:"local,omitempty"`
	For     *string               `json:"for,omitempty"`
	Limits  *sharedservice.Limits `json:"limits,omitempty"`
	Enabled *bool                 `json:"enabled,omitempty"`
	Outside *bool                 `json:"outside,omitempty"`
	// Token, when given, is stored in place of the one there; ClearToken
	// takes it away.
	Token      *string `json:"token,omitempty"`
	ClearToken bool    `json:"clear_token,omitempty"`
}

// Update changes one of the admin's connectors. A command connector's
// address and command stay as the command line set them; its label, for,
// limits, switches and token may change.
func (c *Connectors) Update(ctx context.Context, a Asker, name string, ch ConnectorChange) (AdminConnector, error) {
	acc, err := c.v.check(a)
	if err != nil {
		return AdminConnector{}, err
	}
	set := c.set()
	old, err := set.Get(ctx, name)
	if err != nil {
		return AdminConnector{}, err
	}
	e := old.Entry
	if old.Transport == sharedconnectors.TransportStdio && (ch.URL != nil || ch.Local != nil) {
		return AdminConnector{}, ErrCommandLineOnly
	}
	set1 := func(p *string, into *string) {
		if p != nil {
			*into = *p
		}
	}
	set1(ch.Label, &e.Label)
	set1(ch.URL, &e.URL)
	set1(ch.For, &e.For)
	if ch.Local != nil {
		e.Local = *ch.Local
	}
	if ch.Limits != nil {
		e.Limits = *ch.Limits
	}
	if ch.Enabled != nil {
		e.Enabled = *ch.Enabled
	}
	if ch.Outside != nil {
		e.Outside = *ch.Outside
	}
	what := describe(old, e, ch)
	apply := func() error {
		k, err := set.Update(ctx, e)
		if err != nil {
			return err
		}
		switch {
		case ch.ClearToken:
			_, err = set.SetToken(ctx, k.Name, "")
		case ch.Token != nil && *ch.Token != "":
			_, err = set.SetToken(ctx, k.Name, *ch.Token)
		}
		return err
	}
	// The person it was for, and the one it is for now, each see it.
	people := []string{old.For}
	if e.For != old.For {
		people = append(people, strings.TrimSpace(e.For))
	}
	run := apply
	for _, p := range people {
		next, person := run, p
		run = func() error { return c.touchFor(ctx, a, acc.Name, person, name, "", what, next) }
	}
	if err := run(); err != nil {
		return AdminConnector{}, err
	}
	k, err := set.Get(ctx, name)
	if err != nil {
		return AdminConnector{}, err
	}
	return c.row(ctx, set, k, c.names()), nil
}

// describe names what a change changes, for the person's log: never a
// token or an address.
func describe(old sharedconnectors.Kept, e sharedconnectors.Entry, ch ConnectorChange) string {
	var parts []string
	if e.For != old.For {
		parts = append(parts, "for "+e.For)
	}
	if e.Enabled != old.Enabled {
		parts = append(parts, fmt.Sprintf("enabled %t", e.Enabled))
	}
	if e.Limits != old.Limits {
		parts = append(parts, "limits")
	}
	if e.Label != old.Label {
		parts = append(parts, "label")
	}
	if e.URL != old.URL || e.Local != old.Local {
		parts = append(parts, "address")
	}
	if e.Outside != old.Outside {
		parts = append(parts, fmt.Sprintf("outside %t", e.Outside))
	}
	if ch.Token != nil || ch.ClearToken {
		parts = append(parts, "token")
	}
	if len(parts) == 0 {
		return "changed"
	}
	return "changed: " + strings.Join(parts, ", ")
}

// Remove removes one of the admin's connectors, its token, and its counts.
func (c *Connectors) Remove(ctx context.Context, a Asker, name string) error {
	acc, err := c.v.check(a)
	if err != nil {
		return err
	}
	set := c.set()
	old, err := set.Get(ctx, name)
	if err != nil {
		return err
	}
	return c.touchFor(ctx, a, acc.Name, old.For, name, "", "removed", func() error {
		if err := set.Remove(ctx, name); err != nil {
			return err
		}
		return sharedservice.Open(c.v.in.AdminFolder()).Forget(ctx, sharedconnectors.Service(name))
	})
}

// Check reaches one of the admin's connectors now and keeps the tools it
// lists, or why it could not be reached.
func (c *Connectors) Check(ctx context.Context, a Asker, name string) (AdminConnector, error) {
	if _, err := c.v.check(a); err != nil {
		return AdminConnector{}, err
	}
	if c.o.Check == nil {
		return AdminConnector{}, ErrNotReady
	}
	k, err := c.o.Check(ctx, name)
	if err != nil {
		return AdminConnector{}, err
	}
	return c.row(ctx, c.set(), k, c.names()), nil
}
