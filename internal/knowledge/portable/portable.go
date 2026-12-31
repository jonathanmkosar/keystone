// Package portable is a person's whole memory as one file to keep or to
// move with (P28-01): each space and its label, each page, each source,
// the ledger of facts with what replaced what, and the profile. It is
// written in the Portable Memory format (internal/memfile), so another
// assistant's tools read the parts they know, and Keystone reads all of it
// back.
//
// What Keystone keeps that the format has no place for travels in one
// field of its own, x-keystone, which the format says a reader leaves be.
//
// docs/architecture/memory-copy.md describes it, and decision 1124 says
// what was weighed.
package portable

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	"keystone/internal/knowledge"
	"keystone/internal/knowledge/facts"
	"keystone/internal/knowledge/memory"
	"keystone/internal/knowledge/personmap"
	"keystone/internal/memfile"
	"keystone/internal/tenant"
)

// Generator is who the file says wrote it.
const Generator = "keystone/1"

// The kinds of record written.
const (
	kindSpace  = "context"
	kindPage   = "resource"
	kindWords  = "chunk"
	kindSource = "episode"
	kindFact   = "fact"
	kindCore   = "core"

	profileID = "core_profile"
	day       = "2006-01-02"
)

type spaceRecord struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Archived  bool     `json:"archived"`
	CreatedAt string   `json:"createdAt"`
	Own       spaceOwn `json:"x-keystone"`
}

type spaceOwn struct {
	Space     string `json:"space"`
	Sensitive bool   `json:"sensitive"`
}

type pageRecord struct {
	ID          string   `json:"id"`
	URI         string   `json:"uri"`
	MimeType    string   `json:"mimeType"`
	ContentHash string   `json:"contentHash"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	Created     string   `json:"created"`
	Modified    string   `json:"modified"`
	ContextID   string   `json:"contextID,omitempty"`
	Own         *pageOwn `json:"x-keystone,omitempty"`
}

type pageOwn struct {
	Space   string   `json:"space"`
	Path    string   `json:"path"`
	Kind    string   `json:"kind,omitempty"`
	Sources []string `json:"sources,omitempty"`
}

type wordsRecord struct {
	ID          string `json:"id"`
	ResourceID  string `json:"resourceID"`
	Position    int    `json:"position"`
	Text        string `json:"text"`
	Sensitivity string `json:"sensitivity"`
}

type sourceRecord struct {
	ID              string            `json:"id"`
	EventTime       string            `json:"eventTime"`
	MentionTime     string            `json:"mentionTime"`
	IngestionTime   string            `json:"ingestionTime"`
	SourceType      string            `json:"sourceType"`
	Actors          []string          `json:"actors"`
	Summary         string            `json:"summary"`
	Details         string            `json:"details"`
	Sensitivity     string            `json:"sensitivity"`
	Metadata        map[string]string `json:"metadata"`
	ContextID       string            `json:"contextID,omitempty"`
	Categories      []string          `json:"categories"`
	Importance      float64           `json:"importance"`
	Confidence      float64           `json:"confidence"`
	LifecycleState  string            `json:"lifecycleState"`
	ExtractionState string            `json:"extractionState"`
	AccessCount     int               `json:"accessCount"`
	Pinned          bool              `json:"pinned"`
	VaultRefs       []string          `json:"vaultRefs"`
	Own             *sourceOwn        `json:"x-keystone,omitempty"`
}

type sourceOwn struct {
	Space  string `json:"space"`
	Origin string `json:"origin,omitempty"`
	Dated  string `json:"dated,omitempty"`
	// Facts are the facts of a source Keystone kept, one by one, and Added
	// when it did.
	Facts []string `json:"facts,omitempty"`
	Added string   `json:"added,omitempty"`
}

type factRecord struct {
	ID           string   `json:"id"`
	EpisodeID    string   `json:"episodeID"`
	Subject      string   `json:"subject"`
	Predicate    string   `json:"predicate"`
	Object       string   `json:"object"`
	Text         string   `json:"text"`
	ValidFrom    string   `json:"tValidFrom"`
	ValidTo      string   `json:"tValidTo,omitempty"`
	SupersededBy string   `json:"supersededBy,omitempty"`
	Confidence   float64  `json:"confidence"`
	Importance   float64  `json:"importance"`
	CreatedAt    string   `json:"createdAt"`
	ClaimClass   string   `json:"claimClass,omitempty"`
	Own          *factOwn `json:"x-keystone,omitempty"`
}

type factOwn struct {
	Space     string `json:"space,omitempty"`
	SaidIn    string `json:"said_in"`
	Ref       string `json:"ref,omitempty"`
	Stated    bool   `json:"stated"`
	Sensitive bool   `json:"sensitive"`
	Seen      string `json:"seen"`
	From      string `json:"from,omitempty"`
	Until     string `json:"until,omitempty"`
	SameAs    string `json:"same_as,omitempty"`
}

type coreRecord struct {
	ID         string `json:"id"`
	Content    string `json:"content"`
	CharBudget int    `json:"charBudget"`
	Version    int    `json:"version"`
}

// id names a thing by what it is, so the same thing has the same id in
// every copy, and bringing a copy in twice changes nothing.
func id(kind string, parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return kind + hex.EncodeToString(h.Sum(nil))[:24]
}

func sourceID(s knowledge.Source) string {
	return id("ep_", s.Space, s.Name, s.Origin, s.Dated, s.Text)
}

func pageID(space, path string) string { return id("res_", space, path) }

func sensitivity(l knowledge.Label) string {
	if l.Sensitive() {
		return "high"
	}
	return "low"
}

// dayOf reads a day or a time at the front of a text, in UTC.
func dayOf(text string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t.UTC(), true
	}
	if len(text) >= len(day) {
		if t, err := time.Parse(day, text[:len(day)]); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Counts say what a copy holds.
type Counts struct {
	Pages    int
	Sources  int
	Facts    int
	Spaces   int
	HasWords bool // a profile
}

// Empty says there is nothing to copy.
func (c Counts) Empty() bool { return c.Pages+c.Sources+c.Facts == 0 && !c.HasWords }

// Write gathers a person's whole memory. ks is their store as
// knowledge.Open gave it, so what they asked to forget is not in it, and
// adapter its name.
func Write(ctx context.Context, s *tenant.Store, ks knowledge.Store, adapter string, now time.Time) (memfile.Bundle, Counts, error) {
	b := memfile.Bundle{Generator: Generator, Created: now, Capabilities: []string{"bitemporal", "ext"}}
	var n Counts
	made := now.UTC().Format(memfile.Stamp)
	spaces := map[string]bool{} // each space, and whether it is sensitive
	see := func(name string, l knowledge.Label) string {
		if name == "" {
			return ""
		}
		spaces[name] = spaces[name] || l.Sensitive()
		return id("ctx_", name)
	}

	entries, err := ks.Catalog(ctx)
	if err != nil {
		return b, n, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Space < entries[j].Space || entries[i].Space == entries[j].Space && entries[i].Path < entries[j].Path
	})
	pages := make([]knowledge.Page, 0, len(entries))
	var cited []string
	for _, e := range entries {
		p, err := ks.ReadPage(ctx, e.ID)
		if errors.Is(err, knowledge.ErrNotFound) {
			continue // removed since the catalog was read
		}
		if err != nil {
			return b, n, err
		}
		pages, cited = append(pages, p), append(cited, p.Sources...)
	}

	passes, _, err := memory.Remembered(ctx, s, 0)
	if err != nil {
		return b, n, err
	}
	ledger, err := facts.All(ctx, s, adapter)
	if err != nil {
		return b, n, err
	}
	kept := map[string]memory.Pass{}
	for _, p := range passes {
		kept[p.SourceID] = p
	}
	ids, err := sourceIDs(ctx, ks, cited, passes, ledger)
	if err != nil {
		return b, n, err
	}
	as := map[string]string{} // the store's id of a source, to the copy's
	have := map[string]bool{}
	for _, one := range ids {
		src, err := ks.ReadSource(ctx, one)
		if errors.Is(err, knowledge.ErrNotFound) {
			continue
		}
		if err != nil {
			return b, n, err
		}
		to := sourceID(src)
		as[one] = to
		if have[to] {
			continue // the very same source, twice
		}
		have[to] = true
		own := &sourceOwn{Space: src.Space, Origin: src.Origin, Dated: src.Dated}
		took := now
		if p, ok := kept[one]; ok {
			own.Facts, own.Added, took = p.Facts, p.Created.UTC().Format(time.RFC3339Nano), p.Created
		}
		when, ok := dayOf(src.Dated)
		if !ok {
			when = took
		}
		if b.From.IsZero() || when.Before(b.From) {
			b.From = when
		}
		if when.After(b.To) {
			b.To = when
		}
		at := when.UTC().Format(memfile.Stamp)
		if err := b.Add(kindSource, sourceRecord{
			ID: to, EventTime: at, MentionTime: at, IngestionTime: took.UTC().Format(memfile.Stamp), SourceType: "text", Actors: []string{},
			Summary: src.Name, Details: src.Text, Sensitivity: sensitivity(src.Label), Metadata: map[string]string{}, ContextID: see(src.Space, src.Label),
			Categories: []string{}, Importance: 0.5, Confidence: 1, LifecycleState: "HOT", ExtractionState: "done", VaultRefs: []string{}, Own: own,
		}); err != nil {
			return b, n, err
		}
		n.Sources++
	}

	for _, p := range pages {
		own := &pageOwn{Space: p.Space, Path: p.Path, Kind: p.Kind}
		for _, c := range p.Sources {
			if to := as[c]; to != "" {
				own.Sources = append(own.Sources, to)
			}
		}
		modified := made
		if t, ok := dayOf(p.Updated); ok {
			modified = t.Format(memfile.Stamp)
		}
		sum := sha256.Sum256([]byte(p.Body))
		to := pageID(p.Space, p.Path)
		if err := b.Add(kindPage, pageRecord{
			ID: to, URI: "keystone:" + p.Space + "/" + p.Path, MimeType: "text/markdown", ContentHash: hex.EncodeToString(sum[:]), Title: p.Title,
			Summary: knowledge.Lead(p.Body), Created: modified, Modified: modified, ContextID: see(p.Space, p.Label), Own: own,
		}); err != nil {
			return b, n, err
		}
		if err := b.Add(kindWords, wordsRecord{ID: id("chk_", to), ResourceID: to, Text: p.Body, Sensitivity: sensitivity(p.Label)}); err != nil {
			return b, n, err
		}
		n.Pages++
	}

	rows := map[int64]string{}
	for _, f := range ledger {
		if f.SourceID != "" && as[f.SourceID] == "" {
			continue // its source was forgotten, or the store has lost it
		}
		rows[f.ID] = id("fact_", f.SaidIn, f.Ref, as[f.SourceID], f.Words)
	}
	for _, f := range ledger {
		to, ok := rows[f.ID]
		if !ok {
			continue
		}
		from, ok := dayOf(f.From)
		if !ok {
			from = f.Seen
		}
		r := factRecord{
			ID: to, EpisodeID: as[f.SourceID], Predicate: "states", Object: f.Words, Text: f.Words, ValidFrom: from.UTC().Format(memfile.Stamp),
			SupersededBy: rows[f.By], Confidence: 1, Importance: 0.5, CreatedAt: f.Seen.UTC().Format(memfile.Stamp), ClaimClass: "observed",
			Own: &factOwn{Space: f.Space, SaidIn: f.SaidIn, Ref: f.Ref, Stated: f.Stated, Sensitive: f.Sensitive,
				Seen: f.Seen.UTC().Format(time.RFC3339Nano), From: f.From, Until: f.Until, SameAs: rows[f.SameAs]},
		}
		if f.Stated {
			r.ClaimClass = "asserted"
		}
		if t, ok := dayOf(f.Until); ok {
			r.ValidTo = t.Format(memfile.Stamp)
		}
		if err := b.Add(kindFact, r); err != nil {
			return b, n, err
		}
		n.Facts++
	}

	profile, err := personmap.ReadProfile(ctx, s)
	if err != nil {
		return b, n, err
	}
	if profile.Text != "" {
		n.HasWords = true
		if err := b.Add(kindCore, coreRecord{ID: profileID, Content: profile.Text, CharBudget: personmap.MaxProfileChars, Version: 1}); err != nil {
			return b, n, err
		}
	}

	names := make([]string, 0, len(spaces))
	for name := range spaces {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		b.Scopes = append(b.Scopes, id("ctx_", name))
		if err := b.Add(kindSpace, spaceRecord{ID: id("ctx_", name), Label: name, CreatedAt: made, Own: spaceOwn{Space: name, Sensitive: spaces[name]}}); err != nil {
			return b, n, err
		}
	}
	n.Spaces = len(names)
	return b, n, nil
}

// sourceIDs lists the sources a copy holds: all of them from a store that
// says, and else those its pages cite and those Keystone put there.
func sourceIDs(ctx context.Context, ks knowledge.Store, cited []string, passes []memory.Pass, ledger []facts.Fact) ([]string, error) {
	if ks.Capabilities().ListSources {
		return ks.Sources(ctx)
	}
	for i := len(passes) - 1; i >= 0; i-- { // the oldest first
		cited = append(cited, passes[i].SourceID)
	}
	for _, f := range ledger {
		cited = append(cited, f.SourceID)
	}
	seen := map[string]bool{"": true}
	return slices.DeleteFunc(cited, func(id string) bool {
		was := seen[id]
		seen[id] = true
		return was
	}), nil
}

// each reads every record of a kind that was not deleted.
func each[T any](b memfile.Bundle, kind string, do func(T) error) error {
	for _, raw := range b.Items[kind] {
		var head struct {
			ID string `json:"id"`
		}
		var r T
		if json.Unmarshal(raw, &head) != nil || json.Unmarshal(raw, &r) != nil {
			return memfile.ErrDamaged
		}
		if gone(b, kind, head.ID) {
			continue
		}
		if err := do(r); err != nil {
			return err
		}
	}
	return nil
}

func gone(b memfile.Bundle, kind, id string) bool {
	return slices.ContainsFunc(b.Gone, func(t memfile.Tombstone) bool { return t.TargetKind == kind && t.TargetID == id })
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
