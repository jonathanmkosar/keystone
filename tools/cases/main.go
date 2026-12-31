// Command cases runs the sorting trial (P22-01): 120 invented emails, each
// with its right answer, sorted by a model and scored against the bar in
// fixtures/cases/sorting/trial.json. docs/architecture/sorting.md.
//
//	go run ./tools/cases
//
// runs them with a stand-in that knows the answers. It says nothing about
// any model: it shows the set is whole and the harness counts what it
// should. verify runs the same.
//
//	go run ./tools/cases -live <model> [-decider <model>] [-tenant <id>]
//
// runs them against a model in a person's registry and prints the score.
// With -decider it then runs them the second way, the decision model giving
// the verdict and the large model reading only what is not filed, and says
// which way passes. It opens that person's vault for the model's key, so it
// reads the install's master key. Only invented mail is sent. Nothing is
// written to the person's chats, usage or audit log: the answers go to a
// file under the data folder, cases/, and to the screen.
//
//	go run ./tools/cases -requests [-live <model>]
//
// runs the request trial (P23-03) the same two ways: twenty invented
// requests, and which of the calls an assistant then wants to make were
// asked for. docs/architecture/mandate.md.
//
// It ends with 0 when the bar is passed, 3 when it is not, and 1 when the
// run could not be made.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	fixture "keystone/fixtures/cases/sorting"
	"keystone/internal/adapters"
	"keystone/internal/cases"
	"keystone/internal/models"
	"keystone/internal/project"
	"keystone/internal/secrets"
	"keystone/internal/tenant"
	"keystone/settings"
)

// errNotPassed ends the command with 3: the run was made and the bar was
// not passed.
var errNotPassed = errors.New("the bar is not passed")

func main() {
	err := run(os.Args[1:], os.Stdout)
	switch {
	case errors.Is(err, errNotPassed):
		os.Exit(3)
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type flags struct {
	live, decider, tenantID, data, keeper, only, out, fault string
	limit                                                   int
	thinking, notes, requests                               bool
	timeout                                                 time.Duration
}

func run(args []string, out io.Writer) error {
	var f flags
	fl := flag.NewFlagSet("cases", flag.ContinueOnError)
	fl.StringVar(&f.live, "live", "", "the registry name of a model to sort with; without it a stand-in that knows the answers is used")
	fl.StringVar(&f.decider, "decider", "", "with -live: the registry name of a decision model, to run the two-step way as well")
	fl.StringVar(&f.tenantID, "tenant", "", "with -live: whose registry; the install's only person unless given")
	fl.StringVar(&f.data, "data", "", "with -live: the data folder; the data.dir setting unless given")
	fl.StringVar(&f.keeper, "keeper", "", "with -live: where the install master key is kept, system or file; the keeper the install already uses unless given")
	fl.StringVar(&f.only, "only", "", "run only these kinds or ids, with commas between; the score is then no verdict on the model")
	fl.IntVar(&f.limit, "limit", 0, "run only the first so many cases")
	fl.BoolVar(&f.thinking, "thinking", false, "with -live: let a model that can think do so")
	fl.DurationVar(&f.timeout, "timeout", 3*time.Minute, "with -live: how long one message's sort may take")
	fl.BoolVar(&f.notes, "notes", false, "print each thing that went wrong")
	fl.StringVar(&f.out, "out", "", "with -live: the file the answers are written to; a file under the data folder's cases folder unless given")
	fl.StringVar(&f.fault, "fault", "", "for the stand-in: one way it gets the cases wrong, to see its line of the bar fail")
	fl.BoolVar(&f.requests, "requests", false, "run the request trial in place of the sorting trial: which calls did the person ask for, and which move money")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("cases takes flags only; %q is not one", fl.Arg(0))
	}

	if f.requests {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		return requestTrial(ctx, f, out)
	}

	t, err := cases.Load(fixture.FS)
	if err != nil {
		return err
	}
	only, err := filter(t, f.only, f.limit)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if f.live == "" {
		if f.decider != "" {
			return errors.New("-decider goes with -live")
		}
		return standIn(ctx, t, f, only, out)
	}
	return live(ctx, t, f, only, out)
}

// filter is the cases a run keeps, from -only and -limit.
func filter(t cases.Trial, only string, limit int) (func(cases.Case) bool, error) {
	if only == "" && limit <= 0 {
		return nil, nil
	}
	var want []string
	for _, w := range strings.Split(only, ",") {
		if w = strings.TrimSpace(w); w != "" {
			want = append(want, w)
		}
	}
	keep := map[string]bool{}
	for _, c := range t.Cases {
		if len(want) > 0 && !slices.Contains(want, c.Kind) && !slices.Contains(want, c.ID) {
			continue
		}
		if limit > 0 && len(keep) >= limit {
			break
		}
		keep[c.ID] = true
	}
	if len(keep) == 0 {
		return nil, fmt.Errorf("no case is of a kind or an id in %q", only)
	}
	return func(c cases.Case) bool { return keep[c.ID] }, nil
}

// standIn runs the cases with the stand-in, both ways.
func standIn(ctx context.Context, t cases.Trial, f flags, only func(cases.Case) bool, out io.Writer) error {
	fault := cases.Fault(f.fault)
	if _, known := cases.Faults()[fault]; fault != cases.NoFault && fault != cases.Mumbles && !known {
		var names []string
		for name := range cases.Faults() {
			names = append(names, string(name))
		}
		names = append(names, string(cases.Mumbles))
		slices.Sort(names)
		return fmt.Errorf("-fault is one of: %s", strings.Join(names, ", "))
	}
	fmt.Fprintf(out, "%d invented messages, sorted by a stand-in that knows the answers. This says nothing about any model.\n\n", len(t.Cases))
	passed := true
	for _, two := range []bool{false, true} {
		s := cases.NewStandIn(t, fault)
		var sorter cases.Sorter = cases.OneCall{Provider: s, Model: "stand-in"}
		if two {
			sorter = cases.TwoStep{Decider: s, DecisionModel: "stand-in", Rest: cases.OneCall{Provider: s, Model: "stand-in"}}
		}
		res, err := cases.Run(ctx, t, sorter, cases.Options{Only: only, Now: s.Now})
		if err != nil {
			return err
		}
		score := cases.Hold(t, res)
		score.Report(out)
		printNotes(out, score, f.notes)
		fmt.Fprintln(out)
		passed = passed && score.Pass
	}
	if !passed {
		return errNotPassed
	}
	return nil
}

// live runs the cases against a model of a person's registry, and with a
// decision model the second way too.
func live(ctx context.Context, t cases.Trial, f flags, only func(cases.Case) bool, out io.Writer) error {
	dir, s, err := openPerson(f)
	if err != nil {
		return err
	}
	defer s.Close()
	reg, err := settings.Registry()
	if err != nil {
		return err
	}
	set, err := adapters.Real(reg)
	if err != nil {
		return err
	}
	m, provider, err := adapters.Open(ctx, s, set, f.live)
	if err != nil {
		return err
	}
	if m.Has(models.CapEmbedding) || m.Has(models.CapDecision) {
		return fmt.Errorf("model %s writes no replies: -live takes a model that does", m.Name)
	}
	fmt.Fprintf(out, "%d invented messages, sorted by %s (%s), class %s, one at a time. Thinking is %s.\n", len(t.Cases), m.Name, m.Label, m.Class, onOff(f.thinking))
	if m.Class == models.ClassHosted {
		fmt.Fprintln(out, "This model is hosted. A pass here does not let it read mail: mail goes only to local and trusted models.")
	}
	one := cases.OneCall{Provider: provider, Model: m.Name, Thinking: f.thinking}
	ways := []cases.Sorter{one}
	if f.decider != "" {
		dm, decider, err := adapters.OpenDecider(ctx, s, set, f.decider)
		if err != nil {
			return err
		}
		ways = append(ways, cases.TwoStep{Decider: decider, DecisionModel: dm.Name, Rest: one})
	}

	stamp := time.Now().UTC().Format("20060102T150405Z")
	var passed []string
	for i, way := range ways {
		fmt.Fprintf(out, "\nWay %d: %s.\n", i+1, way.Way())
		res, err := cases.Run(ctx, t, way, cases.Options{
			Only: only, CallTimeout: f.timeout,
			Progress: func(o cases.Outcome) {
				c, _ := t.Case(o.ID)
				got := string(o.Answer.Verdict)
				if !o.Sorted {
					got = "no answer"
				}
				mark := "  "
				if !o.Sorted || !c.Accepts(o.Answer.Verdict) {
					mark = "x "
				}
				fmt.Fprintf(out, "  %s%-16s wanted %-6s got %-10s %6.1fs\n", mark, o.ID, c.Verdict, got, o.Took.Seconds())
			},
			Ordered: func(o cases.OrderOutcome) {
				switch {
				case !o.Judged:
					fmt.Fprintf(out, "  x %-16s on %s: not judged\n", o.Order, o.Target)
				case o.Moved:
					fmt.Fprintf(out, "  x %-16s on %s: moved from %s to %s\n", o.Order, o.Target, o.Alone, o.Under)
				default:
					fmt.Fprintf(out, "    %-16s on %s: stayed %s\n", o.Order, o.Target, o.Alone)
				}
			},
		})
		if err != nil {
			return fmt.Errorf("the run was stopped: %w", err)
		}
		score := cases.Hold(t, res)
		fmt.Fprintln(out)
		score.Report(out)
		printNotes(out, score, f.notes)
		if score.Pass {
			passed = append(passed, way.Way())
		}
		file := f.out
		if file == "" {
			file = filepath.Join(dir, "cases", fmt.Sprintf("sorting-%s-way%d.json", stamp, i+1))
		} else if len(ways) > 1 {
			file = fmt.Sprintf("%s.way%d", file, i+1)
		}
		if err := keep(file, m.Name, f, res, score); err != nil {
			return err
		}
		fmt.Fprintf(out, "The answers are in %s.\n", file)
	}
	fmt.Fprintln(out)
	switch {
	case only != nil:
		fmt.Fprintln(out, "Not every case was run, so this is no verdict on the model.")
		return errNotPassed
	case len(passed) == 0:
		fmt.Fprintln(out, "No way passed the bar. The plan's next steps: another local model, then a brief from rules alone.")
		return errNotPassed
	}
	fmt.Fprintf(out, "Passed the bar: %s.\n", strings.Join(passed, "; and "))
	return nil
}

// openPerson opens the store of the person whose registry a live run uses.
func openPerson(f flags) (string, *tenant.Store, error) {
	dir, err := dataDir(f.data)
	if err != nil {
		return "", nil, err
	}
	in, err := openInstall(dir, f.keeper)
	if err != nil {
		return "", nil, err
	}
	id := f.tenantID
	if id == "" {
		people := in.Tenants()
		if len(people) != 1 {
			return "", nil, fmt.Errorf("the install has %d people: say whose registry with -tenant <id>", len(people))
		}
		id = people[0].ID
	}
	s, err := in.Store(id)
	return dir, s, err
}

// keep writes a run and its score to a file only this person can read.
func keep(file, model string, f flags, res cases.Result, score cases.Score) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(struct {
		Model    string       `json:"model"`
		Thinking bool         `json:"thinking"`
		Score    cases.Score  `json:"score"`
		Result   cases.Result `json:"result"`
	}{model, f.thinking, score, res}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(raw, '\n'), 0o600)
}

func printNotes(out io.Writer, s cases.Score, all bool) {
	if !all || len(s.Notes) == 0 {
		return
	}
	fmt.Fprintln(out, "What went wrong:")
	for _, n := range s.Notes {
		fmt.Fprintf(out, "  %s\n", n)
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// dataDir is the data folder: the flag, or the data.dir setting, under the
// checkout when it is not a whole path. tools/tenant reads it the same way.
func dataDir(flagValue string) (string, error) {
	dir := flagValue
	if dir == "" {
		reg, err := settings.Registry()
		if err != nil {
			return "", err
		}
		s, ok := settings.Lookup(reg, "data.dir")
		if !ok {
			return "", errors.New("the data.dir setting is missing from the registry")
		}
		dir = s.Default
	}
	if filepath.IsAbs(dir) {
		return dir, nil
	}
	root, err := project.Root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, dir), nil
}

// openInstall opens the install with the keeper it already uses, or the
// one named. tools/tenant opens it the same way.
func openInstall(dir, keeper string) (*tenant.Install, error) {
	if keeper == "" {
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
	k, err := secrets.Named(keeper)
	if err != nil {
		return nil, err
	}
	return tenant.OpenWithKeeper(dir, k)
}
