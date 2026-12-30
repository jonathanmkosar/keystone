package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// One way to walk people (P22-02, decision 1109). Every place that asks an
// install for its people is counted here, with why it is no walk of its own
// or was written before tenant.Install.Each. A new loop over people uses
// Each; a file that asks more often than this list says fails the check, and
// so does a line here that is no longer true, so the list only gets shorter.
var asksForPeople = map[string]struct {
	n   int
	why string
}{
	"internal/adminview/adminview.go":              {1, "the admin's pages list and count people, in answer to the admin"},
	"internal/adminview/change.go":                 {1, "the admin's pages list and count people, in answer to the admin"},
	"internal/adminview/connectors.go":             {1, "the admin's pages list and count people, in answer to the admin"},
	"internal/adminview/numbers.go":                {2, "the admin's pages list and count people, in answer to the admin"},
	"internal/adminview/search.go":                 {3, "the admin's pages list and count people, in answer to the admin"},
	"internal/adminview/settings.go":               {1, "the admin's pages list and count people, in answer to the admin"},
	"internal/adminview/usage.go":                  {2, "the admin's pages list and count people, in answer to the admin"},
	"internal/api/shell.go":                        {2, "looks up a name and lists names for the sign-in page; opens no store"},
	"internal/connectors/shared.go":                {2, "looks up an id, and checks a shared connector's name against everyone's in answer to the admin"},
	"internal/setupapi/setupapi.go":                {1, "looks whether the install has anyone yet"},
	"internal/share/share.go":                      {1, "looks whether the id in a token is a person"},
	"internal/signin/signin.go":                    {1, "looks whether the id in a token is a person"},
	"internal/tools/web/store.go":                  {2, "checks a new provider's name against everyone's, and lists ids, in answer to the admin"},
	"internal/jobs/runner.go":                      {1, "written before Each: once at the server's start, takes up what a stop cut short"},
	"internal/research/runner.go":                  {1, "written before Each: once at the server's start, takes up what a stop cut short"},
	"internal/subagents/supervise.go":              {1, "written before Each: once at the server's start, takes up what a stop cut short"},
	"internal/turn/runner.go":                      {1, "written before Each: once at the server's start, takes up what a stop cut short"},
	"internal/wikijobs/runner.go":                  {2, "written before Each: the start's recovery, and the look at every person's jobs"},
	"internal/schedules/scheduler.go":              {1, "written before Each: the scheduler, which asks the pause switch for each person"},
	"internal/operations/snapshots.go":             {1, "written before Each: the sampler of each person's limits"},
	"internal/tools/web/softtest.go":               {1, "written before Each: a sweep that tidies each person's own records"},
	"internal/turn/embeddings.go":                  {1, "written before Each: a sweep that tidies each person's own records"},
	"internal/turn/getlocation.go":                 {1, "written before Each: a sweep that tidies each person's own records"},
	"internal/turn/incognito.go":                   {1, "written before Each: a sweep that tidies each person's own records"},
	"internal/knowledge/waymarks/keeper/keeper.go": {1, "starts and watches one Waymarks for each person, with a wait of its own for each"},
	"internal/testtenant/load.go":                  {1, "looks for the test person"},
	"tools/cases/main.go":                          {1, "a command that lists or finds people for whoever runs it"},
	"tools/rebuild/main.go":                        {1, "a command that lists or finds people for whoever runs it"},
	"tools/tenant/access.go":                       {1, "a command that lists or finds people for whoever runs it"},
	"tools/tenant/encryption.go":                   {1, "a command that lists or finds people for whoever runs it"},
	"tools/tenant/main.go":                         {2, "a command that lists or finds people for whoever runs it"},
	"tools/tenant/person.go":                       {1, "a command that lists or finds people for whoever runs it"},
	"tools/verify/testtenant.go":                   {1, "a command that lists or finds people for whoever runs it"},
}

func checkWalks(root string) error {
	have, err := asksIn(root)
	if err != nil {
		return err
	}
	var problems []string
	for file, n := range have {
		allowed := asksForPeople[file]
		if n > allowed.n {
			problems = append(problems, fmt.Sprintf("%s asks for the install's people %d times, and %d are known: walk them with tenant.Install.Each (decision 1109)", file, n, allowed.n))
		}
	}
	for file, allowed := range asksForPeople {
		if have[file] < allowed.n {
			problems = append(problems, fmt.Sprintf("tools/verify/walks.go: %s asks for the install's people %d times now, not %d: lower its line", file, have[file], allowed.n))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return nil
}

// asksIn counts the calls of a method Tenants in each Go file of the
// server and its tools that is not a test. internal/tenant is the install's
// own and is left out.
func asksIn(root string) (map[string]int, error) {
	have := map[string]int{}
	for _, top := range []string{"cmd", "internal", "tools"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if rel == "internal/tenant" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 0 {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Tenants" {
						have[rel]++
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return have, nil
}
