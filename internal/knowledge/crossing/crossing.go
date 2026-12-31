// Package crossing is the way across from Keystone's built-in knowledge
// store to a person's Waymarks (P12-01, decision 1072). A person has one
// store. One who began on the built-in store and then connects Waymarks
// keeps what Keystone remembers by sending it across: each page, and each
// source the memory pass kept from their chats, goes to Waymarks as a
// source, unchanged, under the intake token. Waymarks' own jobs make pages
// from sources, so nothing is written over there, and nothing is taken out
// here: the built-in store is left as it was.
//
// Three things are held to:
//
//   - A sensitive page goes only to a space Waymarks marks sensitive. Its
//     label there is what Keystone reads back with it, and what keeps it
//     from a model that is not local or trusted (fixed rule 3). One that
//     has no such space is held back, and counted.
//   - Nothing is sent twice. What went is remembered with a digest; a
//     second crossing sends only what is new, and what changed since as a
//     source that replaces the first.
//   - Every send is in the person's audit log, with the name and size of
//     what went and never its words.
package crossing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"keystone/internal/audit"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/builtin"
	"keystone/internal/knowledge/waymarks"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// SettingMax is the most pages and sources one crossing sends.
const SettingMax = "knowledge.crossing_max_items"

// Actor is who the audit log names for a send.
const Actor = "memory.crossing"

// The kinds of thing that cross.
const (
	KindPage   = "page"
	KindSource = "source"
)

// How one item fared.
const (
	// OutcomeSent: it went, for the first time.
	OutcomeSent = "sent"
	// OutcomeSentAgain: it changed here since it went, and went again as a
	// source that replaces the first.
	OutcomeSentAgain = "sent_again"
	// OutcomeAlready: it went before and has not changed.
	OutcomeAlready = "already"
	// OutcomeHeld: Keystone did not send it, and Why says why.
	OutcomeHeld = "held"
	// OutcomeFailed: Waymarks refused it or did not answer.
	OutcomeFailed = "failed"
	// OutcomeLeft: it was not tried, because Waymarks stopped answering or
	// a source it cites did not go.
	OutcomeLeft = "left"
)

// stopAfter is how many sends may fail in a row before the rest are left.
const stopAfter = 3

// ErrBusy says a crossing for this person is under way.
var ErrBusy = errors.New("what Keystone remembers is being sent to your Waymarks now: wait for that to end")

// sending holds the id of each tenant whose crossing is under way, so two
// at once never send one item twice.
var sending sync.Map

// Counts say how a person's built-in store stands against their Waymarks.
type Counts struct {
	// Pages and Sources are what the built-in store holds: its pages, and
	// the sources kept from chats that were not withdrawn.
	Pages   int `json:"pages"`
	Sources int `json:"sources"`
	// Sent went across and are unchanged, Changed went and changed since,
	// and Waiting never went. They add up to Pages and Sources together.
	Sent    int `json:"sent"`
	Changed int `json:"changed"`
	Waiting int `json:"waiting"`
}

// Item is one page or source that did not simply go.
type Item struct {
	Kind    string `json:"kind"`
	Space   string `json:"space"`
	Title   string `json:"title"`
	Outcome string `json:"outcome"`
	// Why says, for a person, why it was held or failed.
	Why string `json:"why"`
}

// Report says what one crossing did.
type Report struct {
	// Address is the Waymarks it went to.
	Address   string `json:"address"`
	Sent      int    `json:"sent"`
	SentAgain int    `json:"sent_again"`
	Already   int    `json:"already"`
	Held      int    `json:"held"`
	Failed    int    `json:"failed"`
	Left      int    `json:"left"`
	// Items are what was held, failed or left, each with why.
	Items []Item `json:"items"`
	// More says the crossing sent as many as one may and there is more
	// to send: send again.
	More bool `json:"more"`
}

// item is one thing to send, read from the built-in store.
type item struct {
	kind, id     string
	space, title string
	sensitive    bool
	doc          waymarks.Document
	digest       string
	cites        []string // a page's sources, by the built-in store's ids
}

// maxItems reads the setting.
func maxItems(ctx context.Context, t *tenant.Store) (int, error) {
	reg, err := settings.Registry()
	if err != nil {
		return 0, err
	}
	text, err := tenantsettings.Get(ctx, t, reg, SettingMax)
	if err != nil {
		return 0, fmt.Errorf("the setting %s: %w", SettingMax, err)
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > 100000 {
		return 0, fmt.Errorf("the setting %s is %q, and must be a number from 1 to 100000", SettingMax, text)
	}
	return n, nil
}

// gather reads what the built-in store holds: the sources first, then the
// pages, each in the order of its id, so a crossing that stops goes on
// from the same place.
func gather(ctx context.Context, t *tenant.Store) ([]item, error) {
	store, err := knowledge.Open(ctx, builtin.Name, t)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	entries, err := store.Catalog(ctx)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })

	seen := map[string]bool{}
	var pages, sources []item
	addSource := func(src knowledge.Source) {
		if seen[src.ID] || strings.TrimSpace(src.Text) == "" {
			return
		}
		seen[src.ID] = true
		name := strings.TrimSpace(src.Name)
		if name == "" {
			name = "source " + src.ID
		}
		it := item{kind: KindSource, id: src.ID, space: src.Space, title: name, sensitive: src.Label != knowledge.LabelNormal,
			doc: waymarks.Document{Space: src.Space, Name: name, Origin: originOf(src.Origin, "a source"), Dated: dateOf(src.Dated), Text: src.Text}}
		it.digest = digestOf(it.space, it.title, src.Origin, src.Text)
		sources = append(sources, it)
	}
	for _, e := range entries {
		page, err := store.ReadPage(ctx, e.ID)
		if errors.Is(err, knowledge.ErrNotFound) {
			continue // removed since the catalog was read
		}
		if err != nil {
			return nil, err
		}
		title := strings.TrimSpace(page.Title)
		if title == "" {
			title = page.Path
		}
		text := "# " + title + "\n\n" + strings.TrimSpace(page.Body) + "\n"
		it := item{kind: KindPage, id: page.ID, space: page.Space, title: title, sensitive: page.Label != knowledge.LabelNormal, cites: page.Sources,
			doc: waymarks.Document{Space: page.Space, Name: page.Path + ".md", Origin: originOf("", "the page "+page.Space+"/"+page.Path), Dated: dateOf(page.Updated), Text: text}}
		it.digest = digestOf(it.space, page.Path, title, page.Kind, page.Body)
		pages = append(pages, it)
		// What a page cites crosses too, as a source of its own. A source
		// the person withdrew is not among a page's sources.
		for _, id := range page.Sources {
			if seen[id] {
				continue
			}
			src, err := store.ReadSource(ctx, id)
			if errors.Is(err, knowledge.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			addSource(src)
		}
	}
	// The sources no page cites yet: what the memory pass kept from chats
	// and no compile run has filed. Uncited returns the withdrawn ones
	// too, and they stay here.
	uncited, err := builtin.Uncited(ctx, t, 1<<30)
	if err != nil {
		return nil, err
	}
	withdrawn, err := knowledge.Withdrawn(ctx, t, builtin.Name)
	if err != nil {
		return nil, err
	}
	for _, src := range uncited {
		if !withdrawn[src.ID] {
			addSource(src)
		}
	}
	sort.SliceStable(sources, func(i, j int) bool { return sources[i].id < sources[j].id })
	return append(sources, pages...), nil
}

// originOf says where a crossed source came from, in Waymarks' origin.
func originOf(had, what string) string {
	if had = strings.TrimSpace(had); had != "" {
		return had + ", by way of Keystone's built-in memory"
	}
	return "Keystone's built-in memory, " + what
}

var dated = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// dateOf keeps the day of a date or a time, or nothing.
func dateOf(text string) string { return dated.FindString(strings.TrimSpace(text)) }

func digestOf(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:%s,", len(p), p)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func init() { knowledge.RegisterCopies(both) }

// both lists what crossed, by the ids of the store that is read beside the
// main one, so a person whose memory is in both is told each thing once
// (P28-03).
func both(ctx context.Context, t *tenant.Store, main, other string) (map[string]string, error) {
	back := main == builtin.Name && other == waymarks.Name
	if !back && (main != waymarks.Name || other != builtin.Name) {
		return nil, nil
	}
	rows, err := t.DB().QueryContext(ctx, "SELECT kind, item_id, source_id FROM knowledge_crossed")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var kind, here, there string
		if err := rows.Scan(&kind, &here, &there); err != nil {
			return nil, err
		}
		if back {
			out[knowledge.Key(knowledge.HitSource, there)] = here // everything arrives there as a source
		} else {
			out[knowledge.Key(kind, here)] = there
		}
	}
	return out, rows.Err()
}

// crossed is one row of knowledge_crossed.
type crossed struct{ digest, sourceID string }

func readCrossed(ctx context.Context, t *tenant.Store, address string) (map[string]crossed, error) {
	rows, err := t.DB().QueryContext(ctx, "SELECT kind, item_id, digest, source_id FROM knowledge_crossed WHERE address = ?", address)
	if err != nil {
		return nil, fmt.Errorf("reading what has crossed: %w", err)
	}
	defer rows.Close()
	out := map[string]crossed{}
	for rows.Next() {
		var kind, id string
		var c crossed
		if err := rows.Scan(&kind, &id, &c.digest, &c.sourceID); err != nil {
			return nil, err
		}
		out[kind+" "+id] = c
	}
	return out, rows.Err()
}

// State counts what the built-in store holds against what has crossed to
// the Waymarks at address. It calls no Waymarks. With no address nothing
// has crossed.
func State(ctx context.Context, t *tenant.Store, address string) (Counts, error) {
	items, err := gather(ctx, t)
	if err != nil {
		return Counts{}, err
	}
	had := map[string]crossed{}
	if address != "" {
		if had, err = readCrossed(ctx, t, address); err != nil {
			return Counts{}, err
		}
	}
	out := Counts{}
	for _, it := range items {
		if it.kind == KindPage {
			out.Pages++
		} else {
			out.Sources++
		}
		switch c, ok := had[it.kind+" "+it.id]; {
		case !ok:
			out.Waiting++
		case c.digest == it.digest:
			out.Sent++
		default:
			out.Changed++
		}
	}
	return out, nil
}

// sourceMark is a citation in a page's text: [[source:s12]].
var sourceMark = regexp.MustCompile(`\s?\[\[source:([^\]|]+)(\|[^\]]*)?\]\]`)

// recite puts Waymarks' ids into a page's citations. A mark for a source
// that crossed gets the id Waymarks gave it; a mark for one that did not is
// taken out, since its number would mean another source there.
func recite(text string, ids map[string]string) string {
	return sourceMark.ReplaceAllStringFunc(text, func(mark string) string {
		m := sourceMark.FindStringSubmatch(mark)
		there, ok := ids[strings.TrimSpace(m[1])]
		if !ok {
			return ""
		}
		lead := ""
		if strings.HasPrefix(mark, " ") || strings.HasPrefix(mark, "\n") || strings.HasPrefix(mark, "\t") {
			lead = mark[:1]
		}
		return lead + "[[source:" + there + m[2] + "]]"
	})
}

// Send sends what has not crossed, and what changed since it did, to the
// person's Waymarks. requestID ties each send's audit entries to the call
// that asked for it. It returns ErrUnavailable, with nothing sent, when
// Waymarks is not set up or does not say which of its spaces are sensitive,
// and ErrBusy while another crossing of the same person is under way.
func Send(ctx context.Context, t *tenant.Store, requestID string) (Report, error) {
	if _, busy := sending.LoadOrStore(t.TenantID(), true); busy {
		return Report{}, ErrBusy
	}
	defer sending.Delete(t.TenantID())
	in, err := waymarks.OpenIntake(ctx, t)
	if err != nil {
		return Report{}, err
	}
	defer in.Close()
	out := Report{Address: in.Address(), Items: []Item{}}
	there, err := in.Spaces(ctx)
	if err != nil {
		return out, err
	}
	limit, err := maxItems(ctx, t)
	if err != nil {
		return out, err
	}
	items, err := gather(ctx, t)
	if err != nil {
		return out, err
	}
	had, err := readCrossed(ctx, t, out.Address)
	if err != nil {
		return out, err
	}
	ids := map[string]string{} // a built-in source's id to Waymarks' id for it
	for key, c := range had {
		if id, ok := strings.CutPrefix(key, KindSource+" "); ok {
			ids[id] = c.sourceID
		}
	}

	note := func(it item, outcome, why string) {
		out.Items = append(out.Items, Item{Kind: it.kind, Space: it.space, Title: it.title, Outcome: outcome, Why: why})
	}
	failedInARow, tried := 0, 0
	missing := map[string]bool{} // sources that did not go this time, and may the next
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		before, crossedBefore := had[it.kind+" "+it.id]
		if crossedBefore && before.digest == it.digest {
			out.Already++
			if it.sensitive && there[it.space] == knowledge.LabelNormal {
				// Marked sensitive here after it went. It cannot be taken
				// back with a token that only adds, so the person is told.
				note(it, OutcomeAlready, fmt.Sprintf("It is sensitive here now, and went before it was marked. Your Waymarks holds it in %q, which it does not mark sensitive. Mark that space sensitive in Waymarks now.", it.space))
			}
			continue
		}
		if failedInARow >= stopAfter {
			if it.kind == KindSource {
				missing[it.id] = true
			}
			out.Left++
			note(it, OutcomeLeft, "Not tried: Waymarks stopped answering. Send again when it is back.")
			continue
		}
		// Fixed rule 3: a sensitive page keeps its label across. It goes
		// only where Waymarks itself says the space is sensitive, read
		// under Keystone's reader, which is the token recall reads with.
		if it.sensitive && there[it.space] != knowledge.LabelSensitive {
			out.Held++
			note(it, OutcomeHeld, fmt.Sprintf("It is sensitive here, and your Waymarks has no sensitive space named %q that Keystone's reader is let into. In Waymarks, mark that space sensitive and name it in the grants of keystone-reader and keystone-intake, then send again.", it.space))
			continue
		}
		if it.kind == KindPage && slices.ContainsFunc(it.cites, func(id string) bool { return missing[id] }) {
			// Sent now, it would lose that citation for good.
			out.Left++
			note(it, OutcomeLeft, "Not tried: a source it cites did not go. Send again.")
			continue
		}
		if tried >= limit {
			out.More = true
			break
		}
		tried++
		doc := it.doc
		if it.kind == KindPage {
			doc.Text = recite(doc.Text, ids)
		}
		if crossedBefore {
			doc.Replaces = before.sourceID
		}
		id, label, err := send(ctx, t, in, requestID, doc)
		if crossedBefore && (errors.Is(err, knowledge.ErrNotFound) || errors.Is(err, knowledge.ErrInvalid)) {
			// The source it would replace is gone, or was replaced by
			// someone else: it goes as a source of its own.
			doc.Replaces = ""
			id, label, err = send(ctx, t, in, requestID, doc)
		}
		switch {
		case id != "": // It is there, whatever was said after.
		case errors.Is(err, knowledge.ErrInvalid):
			failedInARow = 0
			out.Held++
			note(it, OutcomeHeld, "Waymarks would not take it: "+reason(err))
			continue
		case ctx.Err() != nil:
			return out, ctx.Err()
		default:
			if it.kind == KindSource {
				missing[it.id] = true
			}
			failedInARow++
			out.Failed++
			note(it, OutcomeFailed, "Waymarks refused it or did not answer: "+reason(err))
			continue
		}
		failedInARow = 0
		// Remembered even when the person has gone: it is there.
		if _, err := t.DB().ExecContext(context.WithoutCancel(ctx), `INSERT INTO knowledge_crossed(address, kind, item_id, digest, source_id, sent_at) VALUES(?, ?, ?, ?, ?, ?)
			ON CONFLICT(address, kind, item_id) DO UPDATE SET digest = excluded.digest, source_id = excluded.source_id, sent_at = excluded.sent_at`,
			out.Address, it.kind, it.id, it.digest, id, time.Now().UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
			return out, fmt.Errorf("it was sent, and could not be remembered as sent: %w", err)
		}
		if err != nil {
			return out, err
		}
		if it.kind == KindSource {
			ids[it.id] = id
		}
		if crossedBefore {
			out.SentAgain++
		} else {
			out.Sent++
		}
		if it.sensitive && label != knowledge.LabelSensitive {
			// The space was sensitive a moment ago and Waymarks no longer
			// marks it. It is there now; the person is told at once, and
			// nothing more that is sensitive goes there.
			there[it.space] = label
			note(it, OutcomeSent, fmt.Sprintf("It went, and Waymarks no longer marks the space %q sensitive. Mark it sensitive in Waymarks now.", it.space))
		}
	}
	return out, nil
}

// reason is an error's words for a person, without the store's own lead.
func reason(err error) string {
	text := err.Error()
	for _, lead := range []string{knowledge.ErrInvalid.Error() + ": ", knowledge.ErrUnavailable.Error() + ": ", knowledge.ErrNotFound.Error() + ": "} {
		text = strings.TrimPrefix(text, lead)
	}
	return text
}

// send sends one document, with its two entries in the person's audit log:
// what went by name and size, never its words.
func send(ctx context.Context, t *tenant.Store, in *waymarks.Intake, requestID string, doc waymarks.Document) (string, knowledge.Label, error) {
	sent, _ := json.Marshal(map[string]any{"space": doc.Space, "name": doc.Name, "chars": len([]rune(doc.Text)), "replaces": doc.Replaces})
	entry := audit.Entry{Kind: audit.KindTool, RequestID: requestID, Actor: Actor, Action: "waymarks_add_source", Outcome: audit.OutcomeStarted, Sent: string(sent)}
	if _, err := audit.Append(context.WithoutCancel(ctx), t, entry); err != nil {
		return "", "", fmt.Errorf("the send could not be recorded, so it was not made: %w", err)
	}
	began := time.Now()
	id, label, err := in.Send(ctx, doc)
	entry.Sent, entry.DurationMS, entry.Outcome = "", time.Since(began).Milliseconds(), audit.OutcomeOK
	received := map[string]string{"source_id": id, "label": string(label)}
	if err != nil {
		entry.Outcome = audit.OutcomeError
		if errors.Is(err, knowledge.ErrInvalid) || errors.Is(err, knowledge.ErrNotFound) {
			entry.Outcome = audit.OutcomeRefused
		}
		received = map[string]string{"error": err.Error()}
	}
	raw, _ := json.Marshal(received)
	entry.Received = string(raw)
	if _, aerr := audit.Append(context.WithoutCancel(ctx), t, entry); aerr != nil && err == nil {
		return id, label, fmt.Errorf("it was sent, and its end could not be recorded: %w", aerr)
	}
	return id, label, err
}
