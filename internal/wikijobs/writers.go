package wikijobs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"keystone/internal/tenant"
)

// Who wrote in the person's Waymarks (P12-01, decision 1073). The cutover
// to Waymarks is done when only Keystone's own agents write there for the
// person: an older program that still holds a token shows up as a writer of
// its own. Waymarks records every call and every change in its audit log,
// and nobody can change that log, so it is read there and not here.
// tools/tenant has the command, "tenant waymarks writers".

// auditPage is how many entries one call asks for, the most Waymarks gives.
const auditPage = 1000

// itself is the name Waymarks writes its own work under, such as the page
// of rules a new instance starts with. No principal has it.
const itself = "core"

// Writer is one principal that wrote in Waymarks.
type Writer struct {
	Name string
	// Kind is person or agent, and Tool the program Waymarks was told it
	// is. Both are empty when Waymarks no longer lists it.
	Kind, Tool string
	// Keystone says it is one of the agents the one-step setup makes, and
	// Title what it does there.
	Keystone bool
	Title    string
	// Waymarks says it is Waymarks itself, and no agent of anybody's.
	Waymarks bool
	// Did counts what it wrote, by Waymarks' name for the action.
	Did map[string]int
	// Outside are the actions among them that one of Keystone's agents has
	// no work doing, such as a page written by the reader.
	Outside []string
	// Spaces are where it wrote, and First and Last when.
	Spaces      []string
	First, Last time.Time
}

// WritersReport is who wrote in one Waymarks since a time.
type WritersReport struct {
	Address string
	Since   time.Time // zero means from the start of the log
	Entries int       // how many entries were read
	Writers []Writer
}

// OnlyKeystone says somebody wrote, and only Keystone's agents, each within
// its own work. What Waymarks wrote itself is nobody's. With no write of
// Keystone's at all nothing is shown, so it is false.
func (r WritersReport) OnlyKeystone() bool {
	wrote := false
	for _, w := range r.Writers {
		if w.Waymarks {
			continue
		}
		if !w.Keystone || len(w.Outside) > 0 {
			return false
		}
		wrote = true
	}
	return wrote
}

// notWriting are the actions that change nothing a person would read in
// the wiki: calls, reads, batches (each page in one has an entry of its
// own), and an administrator's work. A name ending in a dot stands for all
// that begin with it. Any other action counts as a write, one this list
// has never heard of included.
var notWriting = []string{"api.", "page.read", "batch.", "principal.", "grant.", "token.", "setting.", "space.", "session.", "password.", "passkey.", "backup.", "question."}

func writes(action string) bool {
	return !slices.ContainsFunc(notWriting, func(n string) bool {
		return action == n || strings.HasSuffix(n, ".") && strings.HasPrefix(action, n)
	})
}

// within says an action is the work of one of Keystone's agents, from the
// grant the setup gives it. The embedder's grant holds write_pages because
// Waymarks asks that of whoever writes a vector; it writes no page.
func within(j Job, action string) bool {
	if j.Name == TokenEmbedder {
		return action == "vector.put"
	}
	has := func(acts ...string) bool {
		grant, _ := parseGrant(j.Grant)
		return slices.ContainsFunc(grant, func(e grantEntry) bool {
			return slices.ContainsFunc(acts, func(a string) bool { return slices.Contains(e.Actions, a) })
		})
	}
	switch {
	case action == "source.add":
		return has("add_sources")
	case action == "page.delete":
		return has("delete_pages")
	case action == "page.erase":
		return false
	case strings.HasPrefix(action, "page."), action == "issue.fix":
		return has("write_pages")
	case action == "issue.close":
		return has("close_issues")
	case strings.HasPrefix(action, "issue."):
		return has("raise_issues", "close_issues")
	}
	return false
}

// Writers reads the audit log of the person's Waymarks under an
// administrator's token, newest first back to since, and says who wrote.
// The token is used for these reads and is not kept. Waymarks leaves out
// the entries of a sensitive space the administrator is not let into.
func Writers(ctx context.Context, s *tenant.Store, adminToken string, since time.Time) (WritersReport, error) {
	c, err := dial(ctx, s, strings.TrimSpace(adminToken))
	if err != nil {
		return WritersReport{}, err
	}
	out := WritersReport{Address: c.base, Since: since}
	if c.token == "" {
		return out, errors.New("give an administrator's Waymarks token")
	}
	if err := checkAdmin(ctx, c); err != nil {
		return out, err
	}
	var principals []struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Tool string `json:"tool"`
	}
	if _, err := c.into(ctx, http.MethodGet, "/v1/principals", nil, nil, &principals); err != nil {
		return out, fmt.Errorf("the list of agents: %w", err)
	}

	ours := map[string]Job{}
	for _, j := range kept() {
		ours[j.Principal] = j
	}
	by := map[string]*Writer{}
	before := int64(0)
read:
	for {
		q := url.Values{"limit": {strconv.Itoa(auditPage)}}
		if before > 0 {
			q.Set("before", strconv.FormatInt(before, 10))
		}
		var page []struct {
			ID      int64  `json:"id"`
			At      string `json:"at"`
			Actor   string `json:"actor"`
			Action  string `json:"action"`
			Outcome string `json:"outcome"`
			Space   string `json:"space"`
		}
		if _, err := c.into(ctx, http.MethodGet, "/v1/audit", q, nil, &page); err != nil {
			return out, fmt.Errorf("the audit log: %w", err)
		}
		for _, e := range page {
			if e.ID < 1 || before > 0 && e.ID >= before {
				return out, errors.New("Waymarks' audit log did not come newest first, so it cannot be read through")
			}
			before = e.ID
			at, err := time.Parse(time.RFC3339, e.At)
			if err != nil {
				return out, fmt.Errorf("the entry %d of Waymarks' audit log has no time Keystone can read", e.ID)
			}
			if at.Before(since) {
				break read
			}
			out.Entries++
			if e.Outcome != "ok" || !writes(e.Action) {
				continue
			}
			w := by[e.Actor]
			if w == nil {
				j, keystone := ours[e.Actor]
				w = &Writer{Name: e.Actor, Keystone: keystone, Title: j.Title, Did: map[string]int{}, Last: at}
				by[e.Actor] = w
			}
			w.First = at
			w.Did[e.Action]++
			if w.Keystone && w.Did[e.Action] == 1 && !within(ours[e.Actor], e.Action) {
				w.Outside = append(w.Outside, e.Action)
			}
			if e.Space != "" && !slices.Contains(w.Spaces, e.Space) {
				w.Spaces = append(w.Spaces, e.Space)
			}
		}
		if len(page) < auditPage {
			break
		}
	}
	for _, p := range principals {
		if w := by[p.Name]; w != nil {
			w.Kind, w.Tool = p.Kind, p.Tool
		}
	}
	if w := by[itself]; w != nil && w.Kind == "" {
		w.Waymarks = true
	}
	for _, w := range by {
		sort.Strings(w.Outside)
		sort.Strings(w.Spaces)
		out.Writers = append(out.Writers, *w)
	}
	sort.Slice(out.Writers, func(i, j int) bool { return out.Writers[i].Name < out.Writers[j].Name })
	return out, nil
}
