package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/jonathanmkosar/keystone/internal/access"
	"github.com/jonathanmkosar/keystone/internal/installsettings"
	"github.com/jonathanmkosar/keystone/internal/tenant"
)

// Sign-in through Cloudflare Access from the command line (P2-06): each
// person's email, and the install's three values that only the owner has.
// docs/runbooks/cloudflare-access.md walks through it.

const accessUsage = "tenant email <tenant-id> [<email>]   (with no email, takes the person's away)\n" +
	"       tenant access status\n" +
	"       tenant access set <team-domain> <audience-tag>\n" +
	"       tenant access on | off"

var errAccessUsage = errors.New("usage: " + accessUsage)

// The install settings the access command sets.
const (
	accessSwitch = "signin.access"
	accessDomain = "signin.access_team_domain"
	accessTag    = "signin.access_audience"
)

func accessMain(in *tenant.Install, args []string) {
	err := runAccess(in, args, os.Stdout)
	if errors.Is(err, errAccessUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// runAccess runs "tenant email ..." and "tenant access ...". args starts
// with the command's own name.
func runAccess(in *tenant.Install, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errAccessUsage
	}
	if args[0] == "email" {
		return runEmail(in, args[1:], out)
	}
	if len(args) < 2 {
		return errAccessUsage
	}
	const restart = "Restart Keystone for it to take effect."
	switch {
	case args[1] == "status" && len(args) == 2:
		return accessStatus(in, out)
	case args[1] == "set" && len(args) == 4:
		// Checked as the server will read them, before anything is kept.
		o := access.Options{Enabled: true, TeamDomain: args[2], Audience: args[3]}
		v, err := access.New(o)
		if err != nil {
			return err
		}
		if _, err := installsettings.Set(in, accessDomain, v.Options().TeamDomain); err != nil {
			return err
		}
		if _, err := installsettings.Set(in, accessTag, v.Options().Audience); err != nil {
			return err
		}
		fmt.Fprintf(out, "Kept the team domain %s and the audience tag. Tokens must be issued by %s.\n", v.Options().TeamDomain, v.Issuer())
		fmt.Fprintln(out, "Sign-in through Access is switched with: tenant access on | off. "+restart)
		return nil
	case (args[1] == "on" || args[1] == "off") && len(args) == 2:
		value := "false"
		if args[1] == "on" {
			value = "true"
			o, err := accessOptions(in)
			if err != nil {
				return err
			}
			o.Enabled = true
			if err := o.Ready(); err != nil {
				return fmt.Errorf("sign-in through Access cannot be switched on yet: %w. Run: tenant access set <team-domain> <audience-tag>", err)
			}
		}
		if _, err := installsettings.Set(in, accessSwitch, value); err != nil {
			return err
		}
		fmt.Fprintf(out, "Sign-in through Cloudflare Access is %s. %s\n", args[1], restart)
		if args[1] == "on" {
			fmt.Fprintln(out, "From then on, anyone Cloudflare Access lets through as a person's email is that person in Keystone, with no password.")
		}
		return nil
	}
	return errAccessUsage
}

// runEmail sets, clears or shows one person's email.
func runEmail(in *tenant.Install, args []string, out io.Writer) error {
	if len(args) < 1 || len(args) > 2 {
		return errAccessUsage
	}
	email := ""
	if len(args) == 2 {
		email = args[1]
	}
	if err := in.SetEmail(args[0], email); err != nil {
		return err
	}
	if email == "" {
		fmt.Fprintf(out, "Tenant %s has no email now. Cloudflare Access signs nobody in as them.\n", args[0])
		return nil
	}
	clean, _ := tenant.CleanEmail(email)
	fmt.Fprintf(out, "Tenant %s has the email %s. A running server sees it at the next sign-in.\n", args[0], clean)
	return nil
}

// accessOptions reads the install's own values for the three settings, as
// keystone.json has them now.
func accessOptions(in *tenant.Install) (access.Options, error) {
	var o access.Options
	for key, into := range map[string]*string{accessDomain: &o.TeamDomain, accessTag: &o.Audience} {
		v, err := installsettings.Get(in, key)
		if err != nil {
			return o, err
		}
		*into = v.Set
	}
	v, err := installsettings.Get(in, accessSwitch)
	if err != nil {
		return o, err
	}
	o.Enabled = v.Set == "true"
	return o, nil
}

// accessStatus prints what is set, whether it can run, and who has an
// email to be found by.
func accessStatus(in *tenant.Install, out io.Writer) error {
	o, err := accessOptions(in)
	if err != nil {
		return err
	}
	shown := func(v string) string {
		if v == "" {
			return "(not set)"
		}
		return v
	}
	state := "off"
	if o.Enabled {
		state = "on"
	}
	fmt.Fprintf(out, "Sign-in through Cloudflare Access: %s\n", state)
	fmt.Fprintf(out, "Team domain:  %s\n", shown(o.TeamDomain))
	fmt.Fprintf(out, "Audience tag: %s\n", shown(o.Audience))
	whole := o
	whole.Enabled = true
	if err := whole.Ready(); err != nil {
		fmt.Fprintf(out, "It cannot run yet: %v.\n", err)
	} else if !o.Enabled {
		fmt.Fprintln(out, "It can run once it is switched on.")
	}
	fmt.Fprintln(out, "These are the values kept in keystone.json. A running server uses the ones it started with.")
	emails, err := in.Emails()
	if err != nil {
		return err
	}
	fmt.Fprintln(out)
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tEMAIL")
	for _, t := range in.Tenants() {
		fmt.Fprintf(w, "%s\t%s\t%s\n", t.ID, t.Name, shown(emails[t.ID]))
	}
	return w.Flush()
}
