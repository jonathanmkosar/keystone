package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// A store is named by its own parts alone (P28-02, decision 1125). Waymarks
// is a plug-in: the rest of Keystone speaks to a knowledge store and never
// asks which it is. Its parts are below. Every other file whose code still
// names it is counted, with why; a file that names it more often than its
// line says fails the check, and so does a line that is no longer true, so
// the list only gets shorter. Comments may name it, and so may tests.
var storeParts = []string{
	"internal/knowledge/waymarks/", // the adapter, and what runs an instance for each person
	"internal/knowledge/crossing/", // the way across from the built-in store
	"internal/wikijobs/",           // the jobs a Waymarks is kept by
	"internal/waymarksweb/",        // its own pages, opened inside Keystone
	"internal/tenant/waymarks.go",  // its folder, in a backup and a removal
	"internal/app/waymarks.go",     // where the server starts it
	"tools/tenant/waymarks.go",     // its command
	"tools/verify/",                // the checks, which prove it
	"web/app/src/AdminWaymarks.tsx",
	"web/app/src/MemoryWaymarks.tsx",
	"web/app/src/WaymarksNotice.tsx",
	"web/app/src/WaymarksSettings.tsx",
	"web/app/src/WikiJobs.tsx",
	"web/app/src/memory-waymarks.css",
	"web/app/src/waymarksLink.ts",
	"web/app/src/waymarksMove.ts",
	"web/app/src/waymarksOwn.ts",
	"web/app/src/waymarksTokens.ts",
	"web/app/src/wiki-jobs.css",
	"web/app/src/wikiJobWords.ts",
}

var storeNamed = map[string]struct {
	n   int
	why string
}{
	"cmd/keystone/serve.go":                       {2, "passes its own pages to the API, which no store plugs into yet"},
	"cmd/keystone/stores.go":                      {1, "imports each adapter, which is how a build has one"},
	"internal/app/app.go":                         {8, "starts it and lists its routes; the rest is in internal/app/waymarks.go"},
	"internal/importer/importer.go":               {1, "tells what New Keystone sent there"},
	"internal/importer/importertest/fixture.go":   {2, "New Keystone's own words, in invented data"},
	"internal/importer/source.go":                 {1, "reads a field New Keystone named so"},
	"internal/installsettings/installsettings.go": {1, "the settings only the machine may change, by key"},
	"internal/isolationdrill/api.go":              {1, "the route of its own pages, which takes no id"},
	"internal/tenant/backup.go":                   {23, "a backup holds its folder, and the backup's format says so"},
	"internal/tenant/remove.go":                   {2, "a removed person's folder goes too"},
	"internal/views/views.go":                     {1, "the route of its own pages, by view"},
	"tools/tenant/backup.go":                      {2, "tells whoever restores where the folder it replaced went"},
	"tools/tenant/embedcheck.go":                  {1, "imports the adapter"},
	"tools/tenant/main.go":                        {3, "its command"},
	"tools/tenant/pages.go":                       {1, "imports the adapter"},
	"web/app/src/AdminApp.tsx":                    {4, "has its admin page, as it has Google's"},
	"web/app/src/AdminGoogle.tsx":                 {2, "links to its admin page"},
	"web/app/src/Chat.tsx":                        {3, "shows its notice"},
	"web/app/src/ConnectorSettings.tsx":           {2, "has its card, beside Google's"},
	"web/app/src/Memory.tsx":                      {13, "opens its own pages, and has its card"},
	"web/app/src/SideMenu.tsx":                    {7, "opens its own pages"},
	"web/app/src/memoryCalls.ts":                  {2, "asks where its own pages are"},
	"web/app/src/memoryPages.ts":                  {1, "what each store is called on a screen"},
}

var (
	storeName   = regexp.MustCompile(`(?i)waymarks`)
	commentLine = regexp.MustCompile(`^\s*(//|\*|/\*|\{/\*)`)
)

func checkStoreNames(root string) error {
	have, err := storeNamesIn(root)
	if err != nil {
		return err
	}
	var problems []string
	for file, n := range have {
		if allowed := storeNamed[file].n; n > allowed {
			problems = append(problems, fmt.Sprintf("%s names Waymarks in %d lines of code, and %d are known: ask the store what it can do, or have its adapter say it (decision 1125)", file, n, allowed))
		}
	}
	for file, allowed := range storeNamed {
		if have[file] < allowed.n {
			problems = append(problems, fmt.Sprintf("tools/verify/storenames.go: %s names Waymarks in %d lines now, not %d: lower its line", file, have[file], allowed.n))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("%s", strings.Join(problems, "\n"))
	}
	return nil
}

// storeNamesIn counts the lines of code that name the store in each file of
// the server, its tools and the web app that is neither a test nor one of
// the store's own parts.
func storeNamesIn(root string) (map[string]int, error) {
	have := map[string]int{}
	for _, top := range []string{"cmd", "internal", "tools", "web/app/src"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			switch ext := filepath.Ext(rel); {
			case d.IsDir(), strings.HasSuffix(rel, "_test.go"), ext != ".go" && ext != ".ts" && ext != ".tsx" && ext != ".css":
				return nil
			}
			for _, part := range storeParts {
				if strings.HasPrefix(rel, part) {
					return nil
				}
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if storeName.MatchString(line) && !commentLine.MatchString(line) {
					have[rel]++
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return have, nil
}
