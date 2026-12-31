// Package knowledge is the door to a tenant's knowledge store: the long-term
// memory a person chooses. Waymarks is one store, the built-in store is
// another, and a person may have none.
//
// Everything outside the adapters speaks the Store interface and the plain
// types in this file. An adapter translates them to and from one store.
// Callers ask a store's Capabilities and never its type.
//
// Every piece of content carries its space and that space's Label, because
// content from a sensitive space reaches only models the registry marks
// local or trusted. That is fixed rule 3 in the plan.
package knowledge

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// The errors a store answers with. An adapter wraps them, so test with
// errors.Is.
var (
	// ErrNotFound means the store holds no page or source with that id.
	ErrNotFound = errors.New("knowledge: not found")
	// ErrNotSupported means the store lacks the capability the call needs.
	// Ask Capabilities first.
	ErrNotSupported = errors.New("knowledge: this store does not support that")
	// ErrInvalid means the call itself is wrong, such as a source with no
	// facts or a vector of the wrong size.
	ErrInvalid = errors.New("knowledge: invalid")
	// ErrStale means a vector was made from a revision that is no longer the
	// page's own. Read the page again.
	ErrStale = errors.New("knowledge: the page has changed")
	// ErrUnavailable means the store could not be reached. A chat carries on
	// without it.
	ErrUnavailable = errors.New("knowledge: the store is unavailable")
)

// Label says whether a space is sensitive.
type Label string

const (
	LabelNormal    Label = "normal"
	LabelSensitive Label = "sensitive"
)

// Sensitive reports whether content under this label is limited to models
// marked local or trusted. Every label but LabelNormal is, so a label an
// adapter left empty reads as sensitive.
func (l Label) Sensitive() bool { return l != LabelNormal }

// Capabilities says which optional calls a store supports. They do not
// change while the store is open.
type Capabilities struct {
	// AddSource: the store takes new sources through AddSource.
	AddSource bool
	// CatalogMarker: the store can say cheaply whether its catalog changed.
	CatalogMarker bool
	// VectorSearch: Search takes a query vector and searches by meaning.
	VectorSearch bool
	// PageVectors: the store lists the pages that need a vector and takes
	// one through PutVector.
	PageVectors bool
	// RemoveSource: the store removes a source for good through
	// RemoveSource (P6-07). A store that keeps every source unchanged, as
	// Waymarks does for anyone but its owner, does not have it.
	RemoveSource bool
	// WritePage: the store takes a page a person wrote or brought in, and
	// removes one, through WritePage and RemovePage (P6-09). A store whose
	// pages are written only by its own jobs, as Waymarks' are, does not
	// have it.
	WritePage bool
	// SetLabel: the store lets a person mark a space normal or sensitive,
	// through SetLabel (P6-11). A store that labels its own spaces, as
	// Waymarks does, does not have it.
	SetLabel bool
	// ListSources: the store says which sources it holds, through Sources
	// (P28-01), so a copy of a memory can hold the ones no page cites. A
	// store that lists its pages only does not have it.
	ListSources bool
}

// Entry is one page in the catalog.
type Entry struct {
	ID    string
	Space string
	Label Label
	// Path is where the page sits inside its space, as the store names it.
	Path  string
	Title string
	// Kind is what the page is about, such as project or account, in the
	// store's own words. It may be empty.
	Kind string
	// Summary is the page's opening line, when the page opens with a line
	// of plain words (Lead). A store that cannot give it cheaply leaves it
	// empty.
	Summary string
	// Updated is when the page last changed, as RFC 3339 in UTC. A store
	// that does not say leaves it empty.
	Updated string
}

// Page is one page, whole.
type Page struct {
	ID    string
	Space string
	Label Label
	Path  string
	Title string
	Kind  string
	Body  string
	// Revision changes whenever the page changes. It means something only
	// to the store that gave it.
	Revision string
	// Sources are the ids of the sources the page cites.
	Sources []string
	// Updated is when the page last changed, as RFC 3339 in UTC. A store
	// that does not say leaves it empty.
	Updated string
	// Replaced are facts of the sources the page cites that are no longer
	// so (P22-06). Open fills it in; it is never part of the page's words.
	Replaced []Replaced
}

// NewPage is a page to write: one a person wrote or brought in, or one a
// job compiled from sources.
type NewPage struct {
	// Space is where the page goes. A space the store does not hold yet is
	// made, as a normal space.
	Space string
	// Path is where the page sits in its space: words joined by "/", such
	// as garden/beds.
	Path  string
	Title string
	// Kind is what the page is about, such as project. It may be empty.
	Kind string
	// Body is the page's Markdown.
	Body string
	// Sources are the ids of the sources the page cites, in order.
	Sources []string
}

// Lead is a page's opening line: its first paragraph, when that is plain
// words and not a heading, a list, a table, a quotation or code. It is what
// a list of pages shows under each title. A body that opens with anything
// else has none.
func Lead(body string) string {
	lead, _ := SplitLead(body)
	return lead
}

// SplitLead gives a page's opening line (Lead) and the rest of its body.
func SplitLead(body string) (lead, rest string) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	var words []string
	at := 0
	for at < len(lines) {
		t := strings.TrimSpace(lines[at])
		if t == "" {
			if len(words) > 0 {
				break
			}
			at++
			continue
		}
		if !plainOpening(t) {
			if len(words) == 0 {
				return "", strings.TrimSpace(body)
			}
			break
		}
		words = append(words, t)
		at++
	}
	return strings.Join(words, " "), strings.TrimSpace(strings.Join(lines[at:], "\n"))
}

// JoinLead puts an opening line back in front of the rest of a body.
func JoinLead(lead, rest string) string {
	lead, rest = strings.Join(strings.Fields(lead), " "), strings.TrimSpace(strings.ReplaceAll(rest, "\r\n", "\n"))
	switch {
	case lead == "":
		return rest
	case rest == "":
		return lead
	}
	return lead + "\n\n" + rest
}

// plainOpening reports whether a line is plain words: not a heading, a list
// item, a table row, a quotation, a rule or the start of code.
func plainOpening(t string) bool {
	switch t[0] {
	case '#', '|', '>', '`', '~':
		return false
	case '-', '*', '+':
		if len(t) == 1 || t[1] == ' ' || t[1] == t[0] {
			return false
		}
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(t) && (t[i] == '.' || t[i] == ')') && t[i+1] == ' ' {
		return false
	}
	return true
}

// Source is one thing that was brought into the store and is kept unchanged.
type Source struct {
	ID    string
	Space string
	Label Label
	Name  string
	// Origin says where it came from. For facts from a chat it points back
	// to that chat.
	Origin string
	// Dated is the source's own date, such as 2026-03-31. It may be empty.
	Dated string
	// Text is the words of the source. For a source added with facts it
	// holds the text of every fact.
	Text string
	// Replaced are its facts that are no longer so (P22-06). Open fills it in.
	Replaced []Replaced
}

// Fact is one durable statement.
type Fact struct {
	Text string
}

// NewSource is a source to add: a name, where it came from, and its facts.
type NewSource struct {
	// Space is where it goes. A space the store does not hold yet is made,
	// as a normal space.
	Space  string
	Name   string
	Origin string
	Dated  string
	Facts  []Fact
	// Text is the source's words as they stand, for one that is a letter or
	// a note and not a list of facts. A source with a text keeps it to the
	// letter, and its facts are not looked at.
	Text string
}

// Words is what the source is stored as: its text, or its facts one to a
// line as a Markdown list.
func (n NewSource) Words() string {
	if n.Text != "" {
		return n.Text
	}
	var text strings.Builder
	for _, f := range n.Facts {
		text.WriteString("- " + strings.TrimSpace(f.Text) + "\n")
	}
	return text.String()
}

// CheckNewSource reports whether a source can be added: it needs a space, a
// name and at least one fact, and no fact may be blank. Every adapter calls
// it first, so all of them refuse the same things.
func CheckNewSource(n NewSource) error {
	if strings.TrimSpace(n.Space) == "" {
		return fmt.Errorf("%w: a source needs a space", ErrInvalid)
	}
	if strings.TrimSpace(n.Name) == "" {
		return fmt.Errorf("%w: a source needs a name", ErrInvalid)
	}
	if n.Text != "" {
		if strings.TrimSpace(n.Text) == "" {
			return fmt.Errorf("%w: a source needs some words", ErrInvalid)
		}
		return nil
	}
	if len(n.Facts) == 0 {
		return fmt.Errorf("%w: a source needs at least one fact", ErrInvalid)
	}
	for i, f := range n.Facts {
		if strings.TrimSpace(f.Text) == "" {
			return fmt.Errorf("%w: fact %d is blank", ErrInvalid, i+1)
		}
	}
	return nil
}

// Query is one search.
type Query struct {
	// Text is plain words, not a query language. A page or source that
	// holds any one of them is found; no store asks for every word.
	Text string
	// Vector is the same question as a vector, and Model is the embedding
	// model it came from. Only a store with VectorSearch takes them.
	Vector []float32
	Model  string
	// Space limits the search to one space. Empty searches every space.
	Space string
	// Limit is the most hits wanted. Zero or less leaves it to the store.
	Limit int
}

// The two things a search can find.
const (
	HitPage   = "page"
	HitSource = "source"
)

// Hit is one page or source a search found.
type Hit struct {
	// Type is HitPage or HitSource. ID is read with ReadPage or ReadSource
	// to match.
	Type  string
	ID    string
	Space string
	Label Label
	// Path is the page's path. A source has none.
	Path string
	// Title is the page's title or the source's name.
	Title string
	// Snippet is a few words around the match. It may be empty.
	Snippet string
	// Score is higher for a better match. Its scale is the store's own, so
	// a relevance threshold is set for each adapter.
	Score float64
	// Replaced are a source's facts that are no longer so (P22-06). Open
	// fills it in.
	Replaced []Replaced
	// Passed says the hit cleared the relevance bar of the store it is from,
	// where that is not the main one (P28-03), so its score is not held to
	// the main store's.
	Passed bool
}

// PageNeed is a page that has no vector, or whose vector is older than the
// page.
type PageNeed struct {
	PageID string
	Space  string
	Label  Label
	Title  string
	// Stale is true when the page has a vector from an earlier revision.
	Stale bool
}

// PageVector is the vector an embedding model made from one revision of a
// page.
type PageVector struct {
	PageID string
	// Revision is the Revision of the Page the vector was made from.
	Revision string
	Model    string
	Vector   []float32
}

// Store is one tenant's knowledge store. A handle is opened for one tenant
// and has no way to name another.
//
// Every call takes a context. A supported call whose context is done returns
// the context's error. An id means something only to the store that gave it,
// and only as a page id or as a source id.
//
// What every adapter promises is checked by the suite in the knowledgetest
// package, and an adapter's tests must run it.
type Store interface {
	// Capabilities says which of the optional calls below work.
	Capabilities() Capabilities

	// Catalog lists every page, ordered by space and then by path. A store
	// with no pages returns an empty list.
	Catalog(ctx context.Context) ([]Entry, error)

	// Search finds pages and sources, best first. A query with no text and
	// no vector finds nothing, and so does a space the store does not hold.
	// A query with a vector needs VectorSearch.
	Search(ctx context.Context, q Query) ([]Hit, error)

	// ReadPage returns one page by id, or ErrNotFound.
	ReadPage(ctx context.Context, id string) (Page, error)

	// ReadSource returns one source by id, or ErrNotFound.
	ReadSource(ctx context.Context, id string) (Source, error)

	// AddSource stores a new source and returns it as stored. It can then
	// be read and searched. Needs AddSource.
	AddSource(ctx context.Context, n NewSource) (Source, error)

	// CatalogMarker returns a short text that is the same while the catalog
	// is the same, and differs once a page is added, removed, renamed or
	// moved, or a space's label changes. It may also change when nothing in
	// the catalog did. Needs CatalogMarker.
	CatalogMarker(ctx context.Context) (string, error)

	// VectorsNeeded lists pages with no vector of the embedding model named,
	// or a stale one. A vector of another model counts as none (P6-08), so
	// when the model changes every page is listed again. An empty model
	// takes a vector of any model. Limit is the most wanted, and zero or
	// less leaves it to the store. Needs PageVectors.
	VectorsNeeded(ctx context.Context, model string, limit int) ([]PageNeed, error)

	// PutVector stores the vector made from one revision of a page. It
	// returns ErrStale when that revision is no longer the page's own, and
	// ErrInvalid for a vector the store cannot take. Needs PageVectors.
	PutVector(ctx context.Context, v PageVector) error

	// RemoveSource takes a source out of the store for good: it can no
	// longer be read or found, and a page that cited it no longer does. The
	// page itself stays. It returns ErrNotFound for an id the store does not
	// hold. Needs RemoveSource.
	RemoveSource(ctx context.Context, id string) error

	// WritePage adds a page, or replaces the page already at that space
	// and path, which keeps its id. It returns ErrInvalid for a page with
	// no title, a bad space or path, or a source the store does not hold.
	// Needs WritePage.
	WritePage(ctx context.Context, p NewPage) (Page, error)

	// RemovePage takes a page out of the store for good. The sources it
	// cited stay. It returns ErrNotFound for an id the store does not
	// hold. Needs WritePage.
	RemovePage(ctx context.Context, id string) error

	// SetLabel marks a space normal or sensitive, whether or not it holds
	// anything yet. Everything read from the space afterwards carries the
	// new label, and the catalog's marker moves. It returns ErrInvalid for
	// a bad space or a label that is neither. Needs SetLabel.
	SetLabel(ctx context.Context, space string, label Label) error

	// Sources returns the id of every source the store holds, oldest
	// first. Needs ListSources.
	Sources(ctx context.Context) ([]string, error)

	// Close lets go of whatever the handle holds.
	Close() error
}
