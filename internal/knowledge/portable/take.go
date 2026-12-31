package portable

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/facts"
	"keystone/internal/knowledge/memory"
	"keystone/internal/knowledge/personmap"
	"keystone/internal/memfile"
	"keystone/internal/tenant"
)

// Where the memory of another assistant goes: what it marks as anything but
// low goes to a space that is sensitive.
const (
	SpaceBrought        = "brought in"
	SpaceBroughtPrivate = "brought in, private"
)

// Taken says what bringing a copy in did.
type Taken struct {
	// Added, Changed and Same count the pages that were new, that were older
	// here, and that were the same.
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Same    int `json:"same"`
	// Kept counts the pages that changed here since the copy was made. They
	// stay as they are here.
	Kept int `json:"kept"`
	// Sources counts what was kept from chats, mail and letters that was
	// new, and Facts the lines of the ledger that were.
	Sources int `json:"sources"`
	Facts   int `json:"facts"`
	// Profile says the copy's profile was taken, as there was none here.
	Profile bool `json:"profile"`
	// Spaces are the groups something new went to.
	Spaces  []string         `json:"spaces"`
	Skipped []memory.Skipped `json:"skipped"`
}

func (t *Taken) skip(what, why string) {
	t.Skipped = append(t.Skipped, memory.Skipped{File: what, Why: why})
}

func (t *Taken) went(space string) {
	if !slices.Contains(t.Spaces, space) {
		t.Spaces = append(t.Spaces, space)
	}
}

// page is a page of a copy, put together from its records.
type page struct {
	new      knowledge.NewPage
	modified time.Time
}

// source is a source of a copy.
type source struct {
	id    string
	new   knowledge.NewSource
	facts []string
	added time.Time
}

// Take brings a copy into a person's store. Nothing here is removed, a page
// that is newer here stays, and what is here already is not added again, so
// a copy that stopped halfway can be brought in once more. profileMax is
// the longest a profile may be.
//
// Fixed rule 3 holds through it: a space the copy marks sensitive is marked
// so here before anything goes in, and a sensitive thing goes nowhere that
// is not.
func Take(ctx context.Context, s *tenant.Store, ks knowledge.Store, adapter string, b memfile.Bundle, now time.Time, profileMax int) (Taken, error) {
	out := Taken{Spaces: []string{}, Skipped: []memory.Skipped{}}
	caps := ks.Capabilities()
	if !caps.AddSource && !caps.WritePage {
		return out, knowledge.ErrNotSupported
	}
	in, err := read(b, now, &out)
	if err != nil {
		return out, err
	}

	private, err := settleSpaces(ctx, s, ks, adapter, in.sensitive)
	if err != nil {
		return out, err
	}
	held := map[string]int{}
	mayHold := func(space string) bool {
		if in.sensitive[space] && !private[space] {
			held[space]++
			return false
		}
		return true
	}

	// The sources that are here already, by what they are.
	here, hidden := map[string]string{}, map[string]bool{}
	ids, err := localSources(ctx, s, ks, adapter)
	if err != nil {
		return out, err
	}
	for _, one := range ids {
		src, err := ks.ReadSource(ctx, one)
		if errors.Is(err, knowledge.ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		here[sourceID(src)] = one
		hidden[one] = src.Label.Sensitive()
	}

	changedHere := 0
	for _, src := range in.sources {
		if here[src.id] != "" || !mayHold(src.new.Space) {
			continue
		}
		pass := memory.Pass{Facts: src.facts, Created: src.added}
		var was *memory.Pass
		if len(src.facts) > 0 {
			if was, err = memory.BroughtBefore(ctx, s, src.id, pass); errors.Is(err, memory.ErrChangedHere) {
				changedHere++
				continue
			} else if err != nil {
				return out, err
			}
		}
		if !caps.AddSource {
			out.skip(src.new.Name, "your knowledge store takes no sources")
			continue
		}
		added, err := ks.AddSource(ctx, src.new)
		if errors.Is(err, knowledge.ErrInvalid) {
			out.skip(cmp.Or(src.new.Name, "a source"), "your knowledge store does not take it")
			continue
		}
		if err != nil {
			return out, err
		}
		here[src.id] = added.ID
		hidden[added.ID] = in.sensitive[src.new.Space] || added.Label.Sensitive()
		if len(src.facts) > 0 {
			pass.SourceID, pass.Space, pass.Sensitive = added.ID, added.Space, hidden[added.ID]
			if err := memory.Brought(ctx, s, src.id, was, pass); err != nil {
				return out, err
			}
		}
		out.Sources++
		out.went(added.Space)
	}

	if changedHere > 0 {
		out.skip(fmt.Sprintf("%s kept from chats", things(changedHere)), "you corrected or forgot it here since the copy was made")
	}

	if err := takePages(ctx, ks, in, here, mayHold, &out); err != nil {
		return out, err
	}

	// A fact whose source did not come in has nothing to stand on.
	at, list := map[string]int64{}, []facts.Fact{}
	for _, f := range in.facts {
		f.fact.Adapter = ""
		if f.source != "" {
			if f.fact.SourceID = here[f.source]; f.fact.SourceID == "" {
				continue
			}
			f.fact.Adapter = adapter
			f.fact.Sensitive = f.fact.Sensitive || hidden[f.fact.SourceID]
		}
		list = append(list, f.fact)
		at[f.id] = int64(len(list))
	}
	i := 0
	for _, f := range in.facts {
		if at[f.id] == 0 {
			continue
		}
		list[i].By, list[i].SameAs = at[f.by], at[f.same]
		i++
	}
	if out.Facts, err = facts.Bring(ctx, s, list); err != nil {
		return out, err
	}

	if in.profile != "" {
		mine, err := personmap.ReadProfile(ctx, s)
		if err != nil {
			return out, err
		}
		switch {
		case mine.Text == "":
			if _, err := personmap.SetProfile(ctx, s, in.profile, profileMax); err != nil {
				out.skip("the profile", "it is longer than a profile may be here")
			} else {
				out.Profile = true
			}
		case mine.Text != in.profile:
			out.skip("the profile", "you have one here, and it stays")
		}
	}
	for _, space := range sorted(held) {
		out.skip(space, fmt.Sprintf("%s: it is marked sensitive in the copy, and your knowledge store has no such group marked so", things(held[space])))
	}
	sort.Strings(out.Spaces)
	return out, nil
}

func takePages(ctx context.Context, ks knowledge.Store, in copied, here map[string]string, mayHold func(string) bool, out *Taken) error {
	if len(in.pages) == 0 {
		return nil
	}
	if !ks.Capabilities().WritePage {
		out.skip("the pages", fmt.Sprintf("your knowledge store writes its own pages, so %s stayed in the copy", things(len(in.pages))))
		return nil
	}
	entries, err := ks.Catalog(ctx)
	if err != nil {
		return err
	}
	have := map[string]string{}
	for _, e := range entries {
		have[pageID(e.Space, e.Path)] = e.ID
	}
	for _, p := range in.pages {
		if !mayHold(p.new.Space) {
			continue
		}
		var cites []string
		for _, c := range p.new.Sources {
			if to := here[c]; to != "" && !slices.Contains(cites, to) {
				cites = append(cites, to)
			}
		}
		p.new.Sources = cites
		changed := false
		if mine := have[pageID(p.new.Space, p.new.Path)]; mine != "" {
			was, err := ks.ReadPage(ctx, mine)
			if err != nil {
				return err
			}
			if was.Title == p.new.Title && was.Kind == p.new.Kind && was.Body == p.new.Body {
				out.Same++
				continue
			}
			// Times travel in whole seconds.
			if mineAt, ok := dayOf(was.Updated); !ok || !p.modified.After(mineAt.Truncate(time.Second)) {
				out.Kept++
				continue
			}
			changed = true
		}
		if _, err := ks.WritePage(ctx, p.new); errors.Is(err, knowledge.ErrInvalid) {
			out.skip(p.new.Space+"/"+p.new.Path, "your knowledge store does not take it")
			continue
		} else if err != nil {
			return err
		}
		if changed {
			out.Changed++
		} else {
			out.Added++
		}
		out.went(p.new.Space)
	}
	return nil
}

// settleSpaces marks each space the copy says is sensitive, and returns the
// ones that are so here.
func settleSpaces(ctx context.Context, s *tenant.Store, ks knowledge.Store, adapter string, want map[string]bool) (map[string]bool, error) {
	is := map[string]bool{}
	if ks.Capabilities().SetLabel {
		for _, space := range sorted(want) {
			if !want[space] {
				continue
			}
			if err := ks.SetLabel(ctx, space, knowledge.LabelSensitive); errors.Is(err, knowledge.ErrInvalid) {
				continue // no such name is taken here; what would go there is held back
			} else if err != nil {
				return nil, err
			}
			if err := facts.Label(ctx, s, adapter, space, true); err != nil {
				return nil, err
			}
			is[space] = true
		}
		return is, nil
	}
	entries, err := ks.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		is[e.Space] = is[e.Space] || e.Label.Sensitive()
	}
	return is, nil
}

func localSources(ctx context.Context, s *tenant.Store, ks knowledge.Store, adapter string) ([]string, error) {
	if ks.Capabilities().ListSources {
		return ks.Sources(ctx)
	}
	passes, _, err := memory.Remembered(ctx, s, 0)
	if err != nil {
		return nil, err
	}
	ledger, err := facts.All(ctx, s, adapter)
	if err != nil {
		return nil, err
	}
	return sourceIDs(ctx, ks, nil, passes, ledger)
}

type copiedFact struct {
	id, source, by, same string
	fact                 facts.Fact
}

// copied is a copy, read.
type copied struct {
	sensitive map[string]bool
	sources   []source
	pages     []page
	facts     []copiedFact
	profile   string
}

// low says a mark of the format is one for anybody's eyes. Every other
// mark, and one not known, reads as sensitive.
func low(mark string) bool {
	switch strings.ToLower(mark) {
	case "low", "normal", "none", "public":
		return true
	}
	return false
}

func read(b memfile.Bundle, now time.Time, out *Taken) (copied, error) {
	in := copied{sensitive: map[string]bool{}}
	from := cmp.Or(oneLine(b.Generator), "another assistant")
	mark := func(space string, sensitive bool) { in.sensitive[space] = in.sensitive[space] || sensitive }
	other := func(sensitive bool) string {
		if sensitive {
			mark(SpaceBroughtPrivate, true)
			return SpaceBroughtPrivate
		}
		mark(SpaceBrought, false)
		return SpaceBrought
	}

	if err := each(b, kindSpace, func(r spaceRecord) error {
		if r.Own.Space != "" {
			mark(r.Own.Space, r.Own.Sensitive)
		}
		return nil
	}); err != nil {
		return in, err
	}

	inSource := map[string]bool{}
	err := each(b, kindSource, func(r struct {
		sourceRecord
		DeletedAt string `json:"deletedAt"`
	}) error {
		if r.DeletedAt != "" {
			return nil
		}
		inSource[r.ID] = true
		when, ok := dayOf(r.EventTime)
		if !ok {
			when = now
		}
		if o := r.Own; o != nil && o.Space != "" {
			mark(o.Space, !low(r.Sensitivity))
			added, ok := dayOf(o.Added)
			if !ok {
				added = when
			}
			in.sources = append(in.sources, source{id: r.ID, facts: o.Facts, added: added,
				new: knowledge.NewSource{Space: o.Space, Name: r.Summary, Origin: o.Origin, Dated: o.Dated, Text: r.Details}})
			return nil
		}
		if words := oneLine(cmp.Or(r.Details, r.Summary)); words != "" {
			in.sources = append(in.sources, brought(other(!low(r.Sensitivity)), from, words, when))
		}
		return nil
	})
	if err != nil {
		return in, err
	}

	words := map[string][]wordsRecord{}
	if err := each(b, kindWords, func(r wordsRecord) error {
		words[r.ResourceID] = append(words[r.ResourceID], r)
		return nil
	}); err != nil {
		return in, err
	}
	paths := map[string]bool{}
	if err := each(b, kindPage, func(r pageRecord) error {
		parts := words[r.ID]
		sort.SliceStable(parts, func(i, j int) bool { return parts[i].Position < parts[j].Position })
		private := false
		texts := make([]string, len(parts))
		for i, w := range parts {
			texts[i], private = w.Text, private || !low(w.Sensitivity)
		}
		when, _ := dayOf(r.Modified)
		if o := r.Own; o != nil && o.Space != "" {
			mark(o.Space, private)
			in.pages = append(in.pages, page{modified: when, new: knowledge.NewPage{Space: o.Space, Path: o.Path, Title: r.Title, Kind: o.Kind, Body: strings.Join(texts, ""), Sources: o.Sources}})
			return nil
		}
		body := strings.TrimSpace(strings.Join(texts, "\n\n"))
		if body == "" {
			body = strings.TrimSpace(r.Summary)
		}
		if body == "" {
			return nil // a file the other assistant only points at
		}
		title := cmp.Or(oneLine(r.Title), "A page brought in")
		slug := cmp.Or(memory.Slug(title), "page")
		for n := 2; paths[slug]; n++ {
			slug = fmt.Sprintf("%s-%d", cmp.Or(memory.Slug(title), "page"), n)
		}
		paths[slug] = true
		in.pages = append(in.pages, page{modified: when, new: knowledge.NewPage{Space: other(private), Path: slug, Title: title, Body: body}})
		return nil
	}); err != nil {
		return in, err
	}

	if err := each(b, kindFact, func(r struct {
		factRecord
		PrunedAt string `json:"prunedAt"`
	}) error {
		if gone(b, kindSource, r.EpisodeID) || r.PrunedAt != "" {
			return nil
		}
		from2, _ := dayOf(r.ValidFrom)
		if o := r.Own; o != nil && (o.SaidIn == facts.InChat || o.SaidIn == facts.InMail) {
			seen, ok := dayOf(o.Seen)
			if !ok {
				seen = now
			}
			in.facts = append(in.facts, copiedFact{id: r.ID, source: r.EpisodeID, by: r.SupersededBy, same: o.SameAs, fact: facts.Fact{
				Words: r.Text, Space: o.Space, SaidIn: o.SaidIn, Ref: o.Ref, Stated: o.Stated, Sensitive: o.Sensitive, Seen: seen, From: o.From, Until: o.Until}})
			return nil
		}
		// Another assistant's fact stands in the memory it was drawn from,
		// when that is here too. One no longer so is not brought.
		if inSource[r.EpisodeID] || r.ValidTo != "" {
			return nil
		}
		if words := oneLine(r.Text); words != "" {
			// The format gives a fact no mark of its own.
			in.sources = append(in.sources, brought(other(true), from, words, from2))
		}
		return nil
	}); err != nil {
		return in, err
	}

	if err := each(b, kindCore, func(r coreRecord) error {
		if r.ID == profileID {
			in.profile = strings.TrimSpace(r.Content)
		} else if words := oneLine(r.Content); words != "" {
			in.sources = append(in.sources, brought(other(true), from, words, now))
		}
		return nil
	}); err != nil {
		return in, err
	}

	for _, kind := range sorted(b.Items) {
		if !slices.Contains([]string{kindSpace, kindSource, kindPage, kindWords, kindFact, kindCore}, kind) {
			out.skip(kind, fmt.Sprintf("Keystone keeps nothing of that kind, so %s stayed in the copy", things(len(b.Items[kind]))))
		}
	}
	return in, nil
}

// brought is one memory of another assistant as a source of one fact.
func brought(space, from, words string, when time.Time) source {
	name := words
	if utf8.RuneCountInString(name) > 60 {
		name = strings.TrimSpace(string([]rune(name)[:59])) + "…"
	}
	n := knowledge.NewSource{Space: space, Name: name, Origin: "brought in from " + from, Facts: []knowledge.Fact{{Text: words}}}
	if !when.IsZero() {
		n.Dated = when.Format(day)
	}
	s := source{new: n, facts: []string{words}, added: when}
	s.id = sourceID(knowledge.Source{Space: n.Space, Name: n.Name, Origin: n.Origin, Dated: n.Dated, Text: n.Words()})
	return s
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func things(n int) string {
	if n == 1 {
		return "1 thing"
	}
	return fmt.Sprintf("%d things", n)
}
