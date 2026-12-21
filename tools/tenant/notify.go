package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"keystone/internal/notify"
	"keystone/internal/tenant"
)

// The install's APNs key, for notices on the phone (P22-04). The owner
// stores it once from the .p8 file Apple gave; --check asks Apple's sandbox
// whether a token signed with it is accepted, and sends no notice.
// docs/runbooks/notices.md says where each value comes from.

const notifyUsage = "tenant notify key <path-to-.p8> <key-id> <team-id>\n" +
	"       tenant notify key --check [<bundle-id>]\n" +
	"       tenant notify status"

var errNotifyUsage = errors.New("usage: " + notifyUsage)

// notifyReach is how the key check reaches Apple's sandbox: nil for the
// network. The tests give a stand-in's.
var notifyReach *notify.Reach

// notifyCheckTimeout is how long the key check waits for Apple.
const notifyCheckTimeout = 15 * time.Second

// maxKeyFile is more than any .p8 file holds.
const maxKeyFile = 16 << 10

func notifyMain(dir, keeper string, args []string) {
	in, err := openInstall(dir, keeper)
	if err == nil {
		err = runNotify(in, args, os.Stdout)
	}
	if errors.Is(err, errNotifyUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runNotify runs "tenant notify ...". It never prints the key.
func runNotify(in *tenant.Install, args []string, out io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "status":
		k, err := notify.LoadKey(in)
		if errors.Is(err, notify.ErrNoKey) {
			fmt.Fprintln(out, "The install has no APNs key: no notice reaches a phone. Store one with: tenant notify key <path-to-.p8> <key-id> <team-id>")
			return nil
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "The install has the APNs key %s. Check it with: tenant notify key --check\n", k.ID)
		return nil
	case len(args) >= 2 && len(args) <= 3 && args[0] == "key" && args[1] == "--check":
		k, err := notify.LoadKey(in)
		if err != nil {
			return err
		}
		topic := ""
		if len(args) == 3 {
			topic = args[2]
		}
		ctx, cancel := context.WithTimeout(context.Background(), notifyCheckTimeout)
		defer cancel()
		c, err := notify.CheckKey(ctx, k, topic, notifyReach, notifyCheckTimeout)
		if err != nil {
			return fmt.Errorf("Apple's sandbox could not be asked: %w", err)
		}
		fmt.Fprintln(out, c.Words)
		if !c.Accepted {
			return errors.New("the key was not accepted")
		}
		return nil
	case len(args) == 4 && args[0] == "key":
		f, err := os.Open(args[1])
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
		f.Close()
		if err != nil {
			return err
		}
		k, err := notify.ParseKey(string(raw), args[2], args[3])
		if err != nil {
			return err
		}
		if err := notify.StoreKey(in, k); err != nil {
			return err
		}
		fmt.Fprintf(out, "Kept the APNs key %s for team %s in the install's secrets. A running Keystone uses it from its next notice.\n", k.ID, k.TeamID)
		fmt.Fprintln(out, "Check it with: tenant notify key --check. The .p8 file is not needed by Keystone now: keep it where only you can read it, or delete it.")
		return nil
	}
	return errNotifyUsage
}
