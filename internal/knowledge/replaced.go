package knowledge

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"keystone/internal/tenant"
)

// Replaced facts (P22-06). A store keeps what it was told; it does not know
// that a later fact took an earlier one's place. Keystone's own ledger does
// (memory_facts in watch.db, internal/knowledge/facts), and every store Open
// hands back is read through it, whatever the adapter: a source whose facts
// were all replaced is left out of a search, and anything else that carries
// a replaced fact comes back saying so. The store's own words are never
// changed. docs/architecture/facts.md describes it.

// Replaced is one fact that is no longer so.
type Replaced struct {
	// Fact is what was so. Now is what is so instead, empty when that may
	// not be said here, because it is in a sensitive space.
	Fact, Now string
	// Since is the day it stopped being so, as 2026-12-30.
	Since string

	sensitive bool
}

// Line says it for a model or a person.
func (r Replaced) Line() string {
	line := fmt.Sprintf("No longer so since %s: %q.", r.Since, r.Fact)
	if r.Now == "" {
		return line + " What replaced it is in a sensitive space."
	}
	return line + fmt.Sprintf(" Now: %q.", r.Now)
}

// ReplacedLines are the lines of a list, each on its own line with a line
// end before it, or nothing.
func ReplacedLines(list []Replaced) string {
	var b strings.Builder
	for _, r := range list {
		b.WriteString("\n" + r.Line())
	}
	return b.String()
}

// replacedFacts is what the ledger says of one adapter's sources.
type replacedFacts struct {
	facts map[string][]Replaced // by source
	whole map[string]bool       // sources with no fact left that is so
}

func readReplaced(ctx context.Context, t *tenant.Store, adapter string) (replacedFacts, error) {
	out := replacedFacts{facts: map[string][]Replaced{}, whole: map[string]bool{}}
	has, err := t.HasWatch()
	if err != nil || !has {
		return out, err
	}
	db, err := t.Watch()
	if err != nil {
		return out, err
	}
	type row struct {
		source, words, until string
		by                   int64
		sensitive            bool
	}
	rows, err := db.QueryContext(ctx, "SELECT id, CASE WHEN adapter = ? THEN source_id ELSE '' END, words, true_until, replaced_by, sensitive FROM memory_facts ORDER BY id", adapter)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	all, order := map[int64]row{}, []int64{}
	for rows.Next() {
		var id int64
		var r row
		if err := rows.Scan(&id, &r.source, &r.words, &r.until, &r.by, &r.sensitive); err != nil {
			return out, err
		}
		all[id] = r
		order = append(order, id)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	left := map[string]int{}
	for _, id := range order {
		r := all[id]
		if r.source == "" {
			continue
		}
		if r.by == 0 {
			left[r.source]++
			continue
		}
		// What replaced it may have been replaced since: say what is so now.
		now, seen := r.by, map[int64]bool{id: true}
		for all[now].by != 0 && !seen[now] {
			seen[now] = true
			now = all[now].by
		}
		is := Replaced{Fact: r.words, Since: r.until, sensitive: r.sensitive}
		if n, ok := all[now]; ok && (!n.sensitive || r.sensitive) {
			is.Now = n.words
		}
		out.facts[r.source] = append(out.facts[r.source], is)
	}
	for source := range out.facts {
		out.whole[source] = left[source] == 0
	}
	return out, nil
}

// of returns the replaced facts of some sources that may be said beside
// something with this label.
func (r replacedFacts) of(label Label, sources ...string) []Replaced {
	var out []Replaced
	for _, id := range sources {
		for _, f := range r.facts[id] {
			if f.sensitive && !label.Sensitive() {
				continue // a sensitive fact is not carried into an ordinary space
			}
			out = append(out, f)
		}
	}
	return out
}

// outdated leaves out of a search's hits the sources with nothing left that
// is so, and says of the others which of their facts are not.
func (r replacedFacts) outdated(hits []Hit) []Hit {
	if len(r.facts) == 0 {
		return hits
	}
	hits = slices.DeleteFunc(hits, func(h Hit) bool { return h.Type == HitSource && r.whole[h.ID] })
	for i, h := range hits {
		if h.Type == HitSource {
			hits[i].Replaced = r.of(h.Label, h.ID)
		}
	}
	return hits
}
