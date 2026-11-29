package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/jonathanmkosar/keystone/internal/connectors"
	"github.com/jonathanmkosar/keystone/internal/sharedconnectors"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/settings"
)

// The admin's connectors from the command line (P7-10). A connector that
// runs a program on this machine is added here and nowhere else (decision
// 0310): whoever runs this command already has a shell on the machine. Any
// other of the admin's connectors may be added here too, or in the admin's
// screens. A token is read from standard input, never from an argument or
// the entry, and nothing here prints one.
//
//	go run ./tools/admin connector add entry.json      (- reads it from standard input)
//	go run ./tools/admin connector token <name>        (the token is read from standard input; an empty line takes it away)
//	go run ./tools/admin connector list
//	go run ./tools/admin connector check <name>
//	go run ./tools/admin connector remove <name>

const connectorUsage = `usage: admin [--data <folder>] connector add <file.json|->
       admin [--data <folder>] connector token <name>   (the token is read from standard input)
       admin [--data <folder>] connector list
       admin [--data <folder>] connector check <name>
       admin [--data <folder>] connector remove <name>`

var errConnectorUsage = errors.New(connectorUsage)

// connectorEntry is an entry as the file gives it: for is everyone when
// left out, and enabled and outside are true.
type connectorEntry struct {
	sharedconnectors.Entry
	Enabled *bool `json:"enabled"`
	Outside *bool `json:"outside"`
}

// openConnectorInstall opens the install; a test opens it with a keeper of
// its own.
var openConnectorInstall = openInstall

// openInstall opens the data folder with the install vault sealed under
// the keeper the secrets.keeper setting names, as tools/tenant does.
func openInstall(dir string) (*tenant.Install, error) {
	reg, err := settings.Registry()
	if err != nil {
		return nil, err
	}
	s, ok := settings.Lookup(reg, "secrets.keeper")
	if !ok {
		return nil, errors.New("the secrets.keeper setting is missing from the registry")
	}
	in, err := tenant.Open(dir)
	if err != nil {
		return nil, err
	}
	in.NewInstallKeeper(s.Default)
	return in, nil
}

// connectorOptions reads the connectors' settings as shipped, for the
// install in.
func connectorOptions(in *tenant.Install) (connectors.Options, error) {
	reg, err := settings.Registry()
	if err != nil {
		return connectors.Options{}, err
	}
	o, err := connectors.ReadOptions(func(key string) (string, bool) {
		s, ok := settings.Lookup(reg, key)
		return s.Default, ok
	})
	o.Install = in
	return o, err
}

// runConnector runs one connector command on the data folder dir.
func runConnector(dir string, args []string, stdin io.Reader, out io.Writer) error {
	want := map[string]int{"add": 1, "token": 1, "list": 0, "check": 1, "remove": 1}
	if len(args) == 0 {
		return errConnectorUsage
	}
	if n, ok := want[args[0]]; !ok || len(args)-1 != n {
		return errConnectorUsage
	}
	in, err := openConnectorInstall(dir)
	if err != nil {
		return err
	}
	o, err := connectorOptions(in)
	if err != nil {
		return err
	}
	set := o.AdminSet()
	ctx := context.Background()
	switch args[0] {
	case "add":
		raw, err := readEntry(args[1], stdin)
		if err != nil {
			return err
		}
		var e connectorEntry
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&e); err != nil {
			return errors.New("the entry is not a connector as JSON: docs/architecture/connectors.md has an example, and a token is never in it")
		}
		entry := e.Entry
		entry.Enabled, entry.Outside = e.Enabled == nil || *e.Enabled, e.Outside == nil || *e.Outside
		k, err := set.Add(ctx, entry, "", sharedconnectors.ByCommandLine)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Added the admin's connector %s, for %s, over %s.\n", k.Name, k.For, k.Transport)
		fmt.Fprintf(out, "If it takes a token, store it: go run ./tools/admin connector token %s. Then check it: go run ./tools/admin connector check %s\n", k.Name, k.Name)
	case "token":
		token, err := readToken(stdin)
		if err != nil {
			return err
		}
		k, err := set.SetToken(ctx, args[1], token)
		if err != nil {
			return err
		}
		if token == "" {
			fmt.Fprintf(out, "Took the token of the admin's connector %s away.\n", k.Name)
		} else {
			fmt.Fprintf(out, "Stored the token of the admin's connector %s in the install vault as %s.\n", k.Name, k.Secret)
		}
	case "list":
		all, err := set.List(ctx)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tFOR\tTRANSPORT\tENABLED\tTOKEN\tTOOLS\tSTATE\tTODAY\tMONTH")
		for _, k := range all {
			st, _ := o.Standing(ctx, k)
			fmt.Fprintf(w, "%s\t%s\t%s\t%t\t%s\t%d\t%s\t%s\t%s\n", k.Name, k.For, k.Transport, k.Enabled, tokenWord(set, k), len(k.Tools),
				st.State.Name(), against(st.Day, k.Limits.PerDay), against(st.Month, k.Limits.PerMonth))
		}
		w.Flush()
		fmt.Fprintf(out, "\n%d admin connectors\n", len(all))
	case "check":
		k, err := o.ListShared(ctx, args[1])
		if err != nil {
			return err
		}
		if k.Problem != "" {
			fmt.Fprintf(out, "The admin's connector %s could not be reached: %s\n", k.Name, k.Problem)
			return nil
		}
		fmt.Fprintf(out, "The admin's connector %s listed %d tools.\n", k.Name, len(k.Tools))
	case "remove":
		if err := set.Remove(ctx, args[1]); err != nil {
			return err
		}
		if err := o.Ledger().Forget(ctx, sharedconnectors.Service(args[1])); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed the admin's connector %s, its token and its counts.\n", args[1])
	}
	return nil
}

func tokenWord(set *sharedconnectors.Set, k sharedconnectors.Kept) string {
	switch {
	case k.Secret == "":
		return "none"
	case set.HasToken(k):
		return "stored"
	}
	return "missing"
}

// against is a count against a limit, as "12 of 100".
func against(n, limit int) string {
	if limit <= 0 {
		return fmt.Sprint(n)
	}
	return fmt.Sprintf("%d of %d", n, limit)
}

// readEntry reads an entry from a file, or from standard input for "-".
func readEntry(name string, stdin io.Reader) ([]byte, error) {
	if name == "-" {
		return io.ReadAll(io.LimitReader(stdin, 1<<20))
	}
	return os.ReadFile(name)
}

// readToken reads a token: one line of standard input. An empty line takes
// the token away.
func readToken(r io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(r, 1<<16)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(strings.TrimPrefix(line, string(rune(0xFEFF)))), nil
}
