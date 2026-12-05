package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/jonathanmkosar/keystone/internal/installsettings"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// tenant install: the install's own value for a setting, kept in
// keystone.json (internal/installsettings). It is the only way to change
// the settings the admin's screen refuses (decision 1021): the ones that
// can run a program, say who signs in as whom, or open another way in.

const installUsage = "tenant install set <key> <value> | clear <key> | get <key>   (an install setting, in keystone.json; one marked restart is read at the next start)"

var errInstallUsage = errors.New("usage: " + installUsage)

func installMain(in *tenant.Install, args []string) {
	if err := runInstall(in, args, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, errInstallUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func runInstall(in *tenant.Install, args []string, out io.Writer) error {
	if len(args) < 2 {
		return errInstallUsage
	}
	if err := installsettings.Load(in); err != nil {
		return err
	}
	switch command, key := args[0], args[1]; {
	case command == "get" && len(args) == 2:
		v, err := installsettings.Get(in, key)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s = %q\n", key, v.Set)
	case command == "set" && len(args) == 3:
		if err := installsettings.Check(key, args[2]); err != nil {
			return err
		}
		c, err := installsettings.Set(in, key, args[2])
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s was %q and is now %q.%s\n", key, c.Old, c.New, restartNote(in, key))
	case command == "clear" && len(args) == 2:
		c, err := installsettings.Clear(in, key)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "%s was %q and is now %q, as shipped.%s\n", key, c.Old, c.New, restartNote(in, key))
	default:
		return errInstallUsage
	}
	return nil
}

func restartNote(in *tenant.Install, key string) string {
	if v, err := installsettings.Get(in, key); err == nil && v.Setting.Restart {
		return " It takes effect when Keystone next starts."
	}
	return ""
}
