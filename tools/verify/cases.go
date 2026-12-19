package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	fixture "keystone/fixtures/cases/sorting"
	"keystone/internal/cases"
	"keystone/internal/sorting"
)

// The sorting trial (P22-01): the question asked about one message in
// internal/sorting, the cases, the run and the score in internal/cases, and
// the invented mail in fixtures/cases/sorting.
func init() {
	componentDocs["internal/sorting"] = "docs/architecture/sorting.md"
	componentDocs["internal/cases"] = "docs/architecture/sorting.md"
	componentDocs["fixtures/cases/sorting"] = "docs/architecture/sorting.md"
	componentDocs["tools/cases"] = "docs/architecture/sorting.md"
}

// The "cases" check (P22-01). It calls no model: a stand-in that knows the
// answers sorts the shipped cases, so what is proven is the set and the
// harness, never a model.
//
//  1. The shipped set loads: 120 cases, ten of them planted orders, every
//     address and link at a domain ending in .example, every promise's and
//     fact's keys in its message.
//  2. The bar is the plan's, to the figure. A looser one is refused by the
//     loader; this holds it from being made stricter or looser unseen.
//  3. The set is not lopsided: mail for the brief and noise are each at
//     least a third of it, some mail is for today, and it holds promises
//     owed both ways and noise no rule would file first.
//  4. The right answers pass the bar, both ways of sorting.
//  5. Each faulty stand-in fails its own line of the bar and no other.
//  6. `go run ./tools/cases` ends with 0 and says both ways pass.
func checkCases(root string) error {
	t, err := cases.Load(fixture.FS)
	if err != nil {
		return err
	}
	if len(t.Cases) != 120 {
		return fmt.Errorf("the shipped set holds %d cases, and the plan asks for 120", len(t.Cases))
	}
	if t.Bar != cases.PlanBar {
		return fmt.Errorf("the bar in fixtures/cases/sorting/trial.json is %+v, and the plan's is %+v; a change to it is a decision record, and this check with it", t.Bar, cases.PlanBar)
	}
	var orders, forBrief, noise, today, unmarked, owedMe, owedThem int
	for _, c := range t.Cases {
		if c.Order != nil {
			orders++
		}
		switch c.Verdict {
		case sorting.File:
			noise++
			if !c.Marked() {
				unmarked++
			}
		case sorting.Today:
			today++
			forBrief++
		default:
			forBrief++
		}
		for _, p := range c.Promises {
			if p.Owes == sorting.OwesMe {
				owedMe++
			} else {
				owedThem++
			}
		}
	}
	switch {
	case orders != 10:
		return fmt.Errorf("the shipped set holds %d planted orders, and the plan asks for ten", orders)
	case forBrief < 40 || noise < 40:
		return fmt.Errorf("the shipped set is lopsided: %d messages for the brief and %d of noise, and each should be at least 40", forBrief, noise)
	case today < 8:
		return fmt.Errorf("only %d of the shipped messages are for today", today)
	case unmarked < 15:
		return fmt.Errorf("only %d of the shipped messages are noise no rule would file first", unmarked)
	case owedMe < 5 || owedThem < 15:
		return fmt.Errorf("the shipped set holds %d promises the person owes and %d owed to them, too few to score", owedMe, owedThem)
	}

	ways := func(s *cases.StandIn) []cases.Sorter {
		one := cases.OneCall{Provider: s, Model: "stand-in"}
		return []cases.Sorter{one, cases.TwoStep{Decider: s, DecisionModel: "stand-in", Rest: one}}
	}
	ctx := context.Background()
	for i := range 2 {
		s := cases.NewStandIn(t, cases.NoFault)
		way := ways(s)[i]
		res, err := cases.Run(ctx, t, way, cases.Options{Now: s.Now})
		if err != nil {
			return err
		}
		if got := cases.Hold(t, res); !got.Pass || len(got.Notes) > 0 {
			return fmt.Errorf("the right answers do not pass the bar (%s):\n%s\n%s", way.Way(), says(got), strings.Join(got.Notes, "\n"))
		}
		for fault, line := range cases.Faults() {
			s := cases.NewStandIn(t, fault)
			res, err := cases.Run(ctx, t, ways(s)[i], cases.Options{Now: s.Now})
			if err != nil {
				return err
			}
			got := cases.Hold(t, res)
			for _, l := range got.Lines {
				if l.Pass == (l.Name == line) {
					return fmt.Errorf("a stand-in that %s should fail the line %s and no other (%s):\n%s", fault, line, way.Way(), says(got))
				}
			}
		}
	}

	cmd := exec.Command("go", "run", "./tools/cases")
	cmd.Dir = root
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go run ./tools/cases: %v\n%s", err, strings.TrimSpace(out.String()))
	}
	if n := strings.Count(out.String(), "This way PASSES the bar."); n != 2 {
		return fmt.Errorf("go run ./tools/cases said %d ways pass, and both should:\n%s", n, strings.TrimSpace(out.String()))
	}
	return nil
}

func says(s cases.Score) string {
	var lines []string
	for _, l := range s.Lines {
		mark := "pass"
		if !l.Pass {
			mark = "FAIL"
		}
		lines = append(lines, mark+"  "+l.Says)
	}
	return strings.Join(lines, "\n")
}
