package waymarks

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// Waymarks' own search finds only what holds every word it is given, and
// the last word also as the start of a longer one. A knowledge store finds
// what holds any word of the query (knowledge.Query), which is what recall
// needs: a message is a sentence, and no page holds every word of it. So a
// search of more than one word is asked of Waymarks once whole and once
// for each word, and the answers are put together here (decision 1008).

// searchWords cuts a query into the words Waymarks would search for: at
// anything that is not a letter, a digit or an accent mark, each word once
// whatever its case, in the order they come, and no more than most. A word
// of accent marks alone holds nothing to look for.
func searchWords(text string, most int) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
	}) {
		if strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) < 0 {
			continue
		}
		key := strings.ToLower(w)
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(out) == most {
			break
		}
		out = append(out, w)
	}
	return out
}

// byWords searches Waymarks by words. A query of one word, or any query
// with knowledge.waymarks_search_any_words at 0, is one call: Waymarks'
// own search. Otherwise the whole query and each of its first words are
// searched side by side, and a page or source found by any of them is one
// row, best first.
//
// Waymarks' score is a sum over the words that matched, so the score of a
// row here is the sum of its scores for each word alone: what a search for
// any of the words would have given it. A row the whole query found keeps
// that score when it is the higher, which it is when the row was too far
// down each word's own list to be seen there.
//
// The reply returned is marked sensitive when any answer was. An error of
// any call is the search's error, the whole query's first.
func (s *store) byWords(ctx context.Context, text, space string, limit int) ([]hitRow, reply, error) {
	one := func(q string) ([]hitRow, reply, error) {
		query := url.Values{"q": {q}, "limit": {strconv.Itoa(limit)}}
		if space != "" {
			query.Set("space", space)
		}
		var rows []hitRow
		r, err := s.get(ctx, s.reader, "/v1/search", query, &rows)
		return rows, r, err
	}
	var words []string
	if s.anyWords > 0 {
		words = searchWords(text, s.anyWords)
	}
	if len(words) < 2 {
		return one(text)
	}

	type answer struct {
		rows []hitRow
		r    reply
		err  error
	}
	answers := make([]answer, len(words)+1) // the whole query, then each word
	var wg sync.WaitGroup
	for i := range answers {
		q := text
		if i > 0 {
			q = words[i-1]
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := &answers[i]
			a.rows, a.r, a.err = one(q)
		}()
	}
	wg.Wait()

	type key struct {
		kind string
		id   int64
	}
	type found struct {
		row    hitRow  // as the best of its answers gave it
		best   float64 // that answer's score
		whole  float64 // its score for the whole query, or 0
		summed float64 // its scores for each word, added
	}
	all := map[key]*found{}
	var order []key
	var out reply
	for i, a := range answers {
		if a.err != nil {
			return nil, reply{}, a.err
		}
		out.sensitive = out.sensitive || a.r.sensitive
		for _, row := range a.rows {
			k := key{row.Kind, row.ID}
			f := all[k]
			if f == nil {
				f = &found{row: row, best: row.Score}
				all[k] = f
				order = append(order, k)
			} else if row.Score > f.best {
				f.row, f.best = row, row.Score
			}
			if i == 0 {
				f.whole = row.Score
			} else {
				f.summed += row.Score
			}
		}
	}
	rows := make([]hitRow, 0, len(order))
	for _, k := range order {
		f := all[k]
		f.row.Score = max(f.whole, f.summed)
		rows = append(rows, f.row)
	}
	// Best first. A tie falls back to kind and id, as Waymarks' own does,
	// so the order is the same every time.
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.ID < b.ID
	})
	return rows, out, nil
}
