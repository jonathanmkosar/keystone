package research

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/artifacts"
	"github.com/jonathanmkosar/keystone/internal/chat"
	"github.com/jonathanmkosar/keystone/internal/research/cite"
	"github.com/jonathanmkosar/keystone/internal/seam"
	"github.com/jonathanmkosar/keystone/internal/tenant"
	"github.com/jonathanmkosar/keystone/internal/tenantsettings"
	"github.com/jonathanmkosar/keystone/internal/turn"
	"github.com/jonathanmkosar/keystone/internal/usage"
)

// Follow-ups on a report (P8-09). In a chat with a finished report, the
// verdict's kind question gains a fourth choice, extend. A follow-up sorted
// so shows the card, as any start does, for a task that extends the report:
// an ordinary research task with at most research.extend_parts parts and a
// budget of research.extend_budget_usd, whose plan is made from the report
// and the follow-up, whose parts research what the report does not answer,
// and whose report step writes one new section. Keystone then writes the new
// version of the same artifact:
//
//   - the report's text, as the version it started from had it, up to its
//     list of sources;
//   - the new section, its citations checked: a source the report cited
//     keeps its number, a new source gets the next number in the order the
//     section first cites it, and a number that names neither is taken out;
//   - the list of sources: the report's own lines as they were, then the new
//     ones;
//   - "About this report": its lines as they were, and one more saying what
//     changed and when.
//
// A follow-up answered from the report is an ordinary turn: every turn of a
// chat with a finished report carries it (internal/turn/followups.go).
//
// docs/architecture/research-mode.md, "Follow-ups on a report", is the
// contract.

// The settings this file reads, in settings/agents.json.
const (
	// KeyExtendParts is the most parts a task that extends a report has
	// (install).
	KeyExtendParts = "research.extend_parts"
	// KeyExtendBudget is the budget of a task that extends a report, in US
	// dollars (tenant).
	KeyExtendBudget = "research.extend_budget_usd"
	// KeyExtendPlanPrompt and KeyExtendReportPrompt are the instructions of
	// its plan step and its report step (install).
	KeyExtendPlanPrompt   = "research.extend_plan_prompt"
	KeyExtendReportPrompt = "research.extend_report_prompt"
)

// extension is what makes a task one that extends a report.
type extension struct {
	// extends is the task whose report it builds on, artifactID the report's
	// artifact, version the version read when the task started, title its
	// title and base its text.
	extends    string
	artifactID string
	version    int
	title      string
	base       string
	// baseQuestion is the question of the task it builds on.
	baseQuestion string
	// planPrompt and reportPrompt are the settings, read when the task is.
	planPrompt   string
	reportPrompt string
}

// extendStart is what makes a task one that extends a report, given to
// Start.
type extendStart struct {
	extends, artifactID, title, base string
	version, parts                   int
}

// write keeps the extension's columns on the task's row, inside Start's
// transaction, before the task can be worked. Nothing for any other task.
func (e *extendStart) write(ctx context.Context, tx *sql.Tx, id string) error {
	if e == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, "UPDATE research SET extends = ?, extend_artifact_id = ?, extend_version = ?, extend_title = ?, extend_base = ? WHERE id = ?",
		e.extends, e.artifactID, e.version, e.title, e.base, id)
	return err
}

// extended reads a task's extension, when it is one, with the settings its
// steps are written with. The columns are read here, by a query of their
// own, so the task's scan is the same for every task.
func (r *Runner) extended(ctx context.Context, s *tenant.Store, j row) (row, error) {
	var e extension
	err := s.DB().QueryRowContext(ctx, `SELECT r.extends, r.extend_artifact_id, r.extend_version, r.extend_title, r.extend_base,
		COALESCE((SELECT b.question FROM research b WHERE b.id = r.extends), '')
		FROM research r WHERE r.id = ?`, j.ID).Scan(&e.extends, &e.artifactID, &e.version, &e.title, &e.base, &e.baseQuestion)
	if errors.Is(err, sql.ErrNoRows) {
		return j, errNoResearch
	}
	if err != nil {
		return j, err
	}
	if e.extends == "" && e.artifactID == "" {
		j.ext = nil
		return j, nil
	}
	reg, err := registry()
	if err != nil {
		return j, err
	}
	for key, into := range map[string]*string{KeyExtendPlanPrompt: &e.planPrompt, KeyExtendReportPrompt: &e.reportPrompt} {
		v, err := tenantsettings.Get(ctx, s, reg, key)
		if err != nil {
			return j, err
		}
		if *into = strings.TrimSpace(v); *into == "" {
			return j, fmt.Errorf("%s cannot be empty: it tells the step what it is", key)
		}
	}
	j.ext = &e
	return j, nil
}

// ReportOf returns a chat's finished report: the newest task of the chat
// that is done and whose report is an artifact of that chat, read at its
// newest version. A held task's report kept in its own chat is not one. It
// is turn.ReportFollowUps' first half.
func (r *Runner) ReportOf(ctx context.Context, s *tenant.Store, chatID string) (turn.ChatReport, bool) {
	var id, artifactID string
	err := s.DB().QueryRowContext(ctx, `SELECT id, artifact_id FROM research WHERE chat_id = ? AND status = 'done' AND artifact_id <> ''
		AND artifact_chat_id = chat_id ORDER BY seq DESC LIMIT 1`, chatID).Scan(&id, &artifactID)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
			r.logf("research: reading the report of chat %s: %v", chatID, err)
		}
		return turn.ChatReport{}, false
	}
	a, err := artifacts.Get(ctx, s, artifactID)
	if err != nil || a.ChatID != chatID {
		return turn.ChatReport{}, false // deleted by the person, or never of this chat
	}
	_, content, err := artifacts.Content(ctx, s, a.ID, a.Latest)
	if err != nil {
		r.logf("research: reading report %s of chat %s: %v", a.ID, chatID, err)
		return turn.ChatReport{}, false
	}
	return turn.ChatReport{ResearchID: id, ArtifactID: a.ID, Version: a.Latest, Title: a.Title, Content: content, Sensitive: a.Sensitive}, true
}

// Extend makes a task for the card shown in place of a turn's reply, that
// extends the chat's report. It is turn.ReportFollowUps' second half.
func (r *Runner) Extend(ctx context.Context, s *tenant.Store, o turn.ResearchOffer) (string, error) {
	rep, ok := r.ReportOf(ctx, s, o.ChatID)
	if !ok {
		return "", fmt.Errorf("%w: this chat has no finished report to extend", errInvalid)
	}
	j, err := r.startExtension(ctx, s, o.ChatID, o.RequestID, o.Actor, o.Question, rep,
		&cardStart{offer: turn.OfferCard, turnID: o.TurnID, verdictID: o.VerdictID, probability: o.Probability})
	return j.ID, err
}

// openExtendCard is "Extend the report instead": the card for a reply whose
// verdict sorted its message as extend, below the reply. OpenCard calls it
// once it knows the card is not made yet.
func (r *Runner) openExtendCard(ctx context.Context, s *tenant.Store, chatID, startedRequest, actor string, o turn.ResearchOffered) (Research, bool, error) {
	rep, ok := r.ReportOf(ctx, s, chatID)
	if !ok {
		return Research{}, false, fmt.Errorf("%w: this chat has no finished report to extend", errInvalid)
	}
	asked, err := chat.GetMessage(s, chatID, o.UserMessageID)
	if err != nil {
		return Research{}, false, err
	}
	j, err := r.startExtension(ctx, s, chatID, startedRequest, actor, seam.Text(seam.Message{Role: asked.Role, Blocks: asked.Blocks}), rep,
		&cardStart{offer: turn.OfferAction, turnID: o.TurnID, verdictID: o.VerdictID, probability: o.Probability})
	if err != nil {
		return Research{}, false, err
	}
	if err := turn.SetResearchOffered(ctx, s, o.VerdictID, j.ID); err != nil {
		r.logf("research: keeping task %s with the verdict it was offered on: %v", j.ID, err)
	}
	return j, true, nil
}

// startExtension starts a task for the card that extends rep, with the
// person's budget for one and the install's most parts.
func (r *Runner) startExtension(ctx context.Context, s *tenant.Store, chatID, startedRequest, actor, question string, rep turn.ChatReport, c *cardStart) (Research, error) {
	reg, err := registry()
	if err != nil {
		return Research{}, err
	}
	raw, err := tenantsettings.Get(ctx, s, reg, KeyExtendParts)
	if err != nil {
		return Research{}, err
	}
	parts, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || parts < 1 || parts > 12 {
		return Research{}, fmt.Errorf("%s must be a whole number from 1 to 12, not %q", KeyExtendParts, raw)
	}
	raw, err = tenantsettings.Get(ctx, s, reg, KeyExtendBudget)
	if err != nil {
		return Research{}, err
	}
	usd, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return Research{}, fmt.Errorf("%s: %w", KeyExtendBudget, err)
	}
	return r.Start(ctx, s, chatID, startedRequest, actor, StartBody{Question: question, BudgetUSD: &usd, card: c,
		extend: &extendStart{extends: rep.ResearchID, artifactID: rep.ArtifactID, title: rep.Title, base: rep.Content, version: rep.Version, parts: parts}})
}

// CardExtends is the report a card's task extends, as the routes show it.
type CardExtends struct {
	// ResearchID is the task whose report it builds on, ArtifactID the
	// report, Version the version it builds on and Title its title.
	ResearchID string `json:"research_id"`
	ArtifactID string `json:"artifact_id"`
	Version    int    `json:"version"`
	Title      string `json:"title"`
	// Parts is the most parts the task may have: Edit plan holds to it.
	Parts int `json:"parts"`
}

// withExtendCard fills the card of a task that extends a report: what it
// extends, and why in its own words.
func withExtendCard(j row, c *Card) {
	if j.ext == nil || c == nil {
		return
	}
	c.Extends = &CardExtends{ResearchID: j.ext.extends, ArtifactID: j.ext.artifactID, Version: j.ext.version, Title: j.ext.title, Parts: j.maxParts}
	switch j.cardOffer {
	case turn.OfferCard:
		c.Why = fmt.Sprintf("Suggested because Auto read your message as a follow-up the report “%s” does not answer yet, %d%% sure. What it finds goes into the same report, as a new version.",
			j.ext.title, int(math.Round(j.cardProbability*100)))
	default:
		c.Why = fmt.Sprintf("Opened from “Extend the report instead” below the reply. What it finds goes into the report “%s”, as a new version.", j.ext.title)
	}
}

// The report as Keystone writes it (compose): its list of sources and its
// "About this report" are sections of their own, at the end.
var (
	sourcesSection = regexp.MustCompile(`^##\s+Sources\s*$`)
	aboutSection   = regexp.MustCompile(`^##\s+About this report\s*$`)
	sourceLine     = regexp.MustCompile(`^(\d{1,4})\.\s+\[((?:\\.|[^\]\\])*)\]\(([^)\s]*)\)(.*)$`)
)

// baseSource is one line of the list of sources of the report a task
// extends, kept as it was written.
type baseSource struct {
	src  cite.Source
	line string
}

// split is the report a task extends, read as Keystone wrote it: its text up
// to the list of sources, that list, and the lines of "About this report".
// A report whose list was taken out is all text, with no sources.
type split struct {
	body    string
	sources []baseSource
	about   []string
	// last is the highest number the report uses: of its sources, or of a
	// citation in its text. A new source is numbered after it.
	last int
}

func splitReport(report string) split {
	lines := strings.Split(strings.ReplaceAll(report, "\r\n", "\n"), "\n")
	at := -1
	for i, l := range lines {
		if sourcesSection.MatchString(strings.TrimSpace(l)) {
			at = i
		}
	}
	var out split
	if at < 0 {
		out.body = strings.TrimSpace(report)
	} else {
		out.body = strings.TrimSpace(strings.Join(lines[:at], "\n"))
		inAbout := false
		for _, l := range lines[at+1:] {
			t := strings.TrimSpace(l)
			switch {
			case aboutSection.MatchString(t):
				inAbout = true
			case strings.HasPrefix(t, "## "):
				inAbout = false
			case inAbout && strings.HasPrefix(t, "- "):
				out.about = append(out.about, strings.TrimSpace(t[2:]))
			case !inAbout:
				m := sourceLine.FindStringSubmatch(t)
				if m == nil {
					continue
				}
				n, _ := strconv.Atoi(m[1])
				title := strings.NewReplacer(`\[`, "[", `\]`, "]", `\\`, `\`).Replace(m[2])
				address := strings.NewReplacer("%28", "(", "%29", ")", "%20", " ", "%3C", "<", "%3E", ">").Replace(m[3])
				out.sources = append(out.sources, baseSource{src: cite.Source{N: n, Title: title, URL: address,
					Fetched: !strings.Contains(m[4], "search result's extract")}, line: t})
			}
		}
	}
	for _, b := range out.sources {
		out.last = max(out.last, b.src.N)
	}
	for _, n := range cite.Numbers(out.body) {
		out.last = max(out.last, n)
	}
	return out
}

// continueNumbers gives the sources a task's parts read the numbers of the
// report it extends: a source the report cites keeps its number, and a new
// one is numbered after the report's last, in the order the parts read
// them. The findings are rewritten to those numbers. The list it returns is
// the report's sources, then the new ones; a report's source read again by
// a part carries that part. Any other task's are given back as they are.
func continueNumbers(j row, sources []cite.Source, findings []finding) ([]cite.Source, []finding) {
	if j.ext == nil {
		return sources, findings
	}
	base := splitReport(j.ext.base)
	all := make([]cite.Source, 0, len(base.sources)+len(sources))
	at := map[string]int{} // a source's address, as a link writes it, to its place in all
	for _, b := range base.sources {
		if _, ok := at[linkAddress(b.src.URL)]; ok {
			continue
		}
		at[linkAddress(b.src.URL)] = len(all)
		all = append(all, b.src)
	}
	to := map[int]int{}
	next := base.last
	for _, src := range sources {
		key := linkAddress(src.URL)
		if i, ok := at[key]; ok {
			if all[i].Part == 0 {
				all[i].Part = src.Part
			}
			all[i].Fetched = all[i].Fetched || src.Fetched
			to[src.N] = all[i].N
			continue
		}
		next++
		to[src.N] = next
		src.N = next
		at[key] = len(all)
		all = append(all, src)
	}
	out := make([]finding, len(findings))
	for i, f := range findings {
		f.text, _ = cite.Remap(f.text, to)
		out[i] = f
	}
	return all, out
}

// extendPlanMessage is the message of the plan step of a task that extends
// a report.
func extendPlanMessage(j row) string {
	base := splitReport(j.ext.base)
	return fill(j.ext.planPrompt, j) + "\n\nThe report so far, “" + j.ext.title + "”:\n\n" + base.body + "\n\nThe follow-up question:\n" + j.Question
}

// extendPartContext is what each part of a task that extends a report is
// given beside its own task.
func extendPartContext(c Config, j row) string {
	out := fill(c.PartBrief, j) + "\n\nThe research question:\n" + j.Question
	if q := strings.TrimSpace(j.ext.baseQuestion); q != "" {
		out += "\n\nIt follows up a report that answered: " + strings.Join(strings.Fields(q), " ")
	}
	return out
}

// extendWriteMessage is the message of the report step of a task that
// extends a report: the prompt, the follow-up, the report so far, what each
// part found, and the sources, the report's own first.
func extendWriteMessage(j row, findings []finding, sources []cite.Source) string {
	base := splitReport(j.ext.base)
	var b strings.Builder
	b.WriteString(fill(j.ext.reportPrompt, j))
	b.WriteString("\n\nThe follow-up question:\n" + j.Question)
	b.WriteString("\n\nThe report so far, “" + j.ext.title + "”:\n\n" + base.body)
	b.WriteString("\n\nWhat the parts of this research pass found:")
	for _, f := range findings {
		fmt.Fprintf(&b, "\n\nPart %d of %d, “%s” (%s):\n", f.position, len(findings), f.title, statusWords(f))
		switch {
		case f.held:
			b.WriteString("It was sent content from a sensitive space, so what it found stays in its own chat and is not given here.")
		case f.text != "":
			b.WriteString(f.text)
		default:
			b.WriteString("It found nothing.")
		}
		if f.why != "" && !f.held {
			b.WriteString("\n(" + f.why + ")")
		}
	}
	if len(sources) == 0 {
		b.WriteString("\n\nNo source was read, and the report cites none. Write only what the findings say, say plainly that no source backs it, and cite nothing.")
		return b.String()
	}
	b.WriteString("\n\nThe sources, by number: the report's own first, then the ones this pass read:")
	for _, src := range sources {
		where := ""
		if src.N <= base.last {
			where = " (in the report already)"
		}
		fmt.Fprintf(&b, "\n\n[%d] %s%s\n%s", src.N, src.Title, where, src.URL)
	}
	return b.String()
}

// composeExtension makes the new version of the report a task extends, from
// the section a model wrote or Keystone put together: the report's text as
// it started from, the section with its citations checked, the list of
// sources continued, and "About this report" with what changed and when. It
// returns the report as saved, and the sources this pass read.
func composeExtension(j row, body string, read []cite.Source, about []string, earlier, summaryChars int) (composed, []cite.Source) {
	base := splitReport(j.ext.base)
	section := stripSources(strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n")))
	heading, section := sectionHeading(section, j.Title)

	byN := map[int]cite.Source{}
	for _, src := range read {
		byN[src.N] = src
	}
	inBase := map[int]bool{}
	for _, b := range base.sources {
		inBase[b.src.N] = true
	}
	var added []cite.Source
	renumber := map[int]int{}
	section, _, dropped := cite.Rewrite(section, func(n int) (int, bool) {
		if to, ok := renumber[n]; ok {
			return to, true
		}
		src, ok := byN[n]
		switch {
		case !ok:
			return 0, false
		case inBase[n]:
			renumber[n] = n
		default:
			src.N = base.last + len(added) + 1
			added = append(added, src)
			renumber[n] = src.N
		}
		return renumber[n], true
	})

	var b strings.Builder
	if base.body != "" {
		b.WriteString(base.body + "\n\n")
	}
	b.WriteString(section)
	b.WriteString("\n\n## Sources\n\n")
	if len(base.sources) == 0 && len(added) == 0 {
		b.WriteString("This report cites no source.\n")
	}
	cited := make([]cite.Source, 0, len(base.sources)+len(added))
	for _, s := range base.sources {
		b.WriteString(s.line + "\n")
		cited = append(cited, s.src)
	}
	for _, src := range added {
		fmt.Fprintf(&b, "%d. [%s](%s)", src.N, linkText(src.Title), linkAddress(src.URL))
		if !src.Fetched {
			b.WriteString(" (read as a search result's extract)")
		}
		b.WriteString("\n")
		cited = append(cited, src)
	}
	var passRead []cite.Source
	for _, src := range read {
		if src.Part > 0 {
			passRead = append(passRead, src)
		}
	}
	lines := append([]string{}, base.about...)
	lines = append(lines, changeLine(j, heading, len(j.Plan), len(passRead), added))
	lines = append(lines, about...)
	n := len(dropped) + earlier
	if n > 0 {
		lines = append(lines, fmt.Sprintf("In that pass, %s named no source that was read, and %s taken out.", count(n, "citation", "citations"), wasWere(n)))
	}
	b.WriteString("\n## About this report\n\n")
	for _, l := range lines {
		b.WriteString("- " + l + "\n")
	}
	return composed{report: b.String(), summary: summaryOf(section, summaryChars), cited: cited, dropped: n}, passRead
}

// sectionHeading makes sure the new section opens with a heading of the
// report's own level, and returns its words: the model's own heading, or
// the task's title over what it wrote, with its headings a level down.
func sectionHeading(section, title string) (string, string) {
	first, rest, _ := strings.Cut(section, "\n")
	if h, ok := strings.CutPrefix(strings.TrimSpace(first), "## "); ok && !summaryHeading.MatchString(strings.TrimSpace(first)) {
		return strings.TrimSpace(h), section
	}
	if h, ok := strings.CutPrefix(strings.TrimSpace(first), "# "); ok {
		return strings.TrimSpace(h), "## " + strings.TrimSpace(h) + "\n" + rest
	}
	lines := strings.Split(section, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "## ") {
			lines[i] = "#" + l
		}
	}
	return title, "## " + title + "\n\n" + strings.Join(lines, "\n")
}

// changeLine is the line under "About this report" that says what a task
// that extended it changed, and when.
func changeLine(j row, heading string, parts, read int, added []cite.Source) string {
	at := time.Now().UTC()
	if j.Ended != nil {
		at = j.Ended.UTC()
	}
	news := "no new source"
	switch len(added) {
	case 0:
	case 1:
		news = fmt.Sprintf("1 new source, numbered %d", added[0].N)
	default:
		news = fmt.Sprintf("%d new sources, numbered %d to %d", len(added), added[0].N, added[len(added)-1].N)
	}
	return fmt.Sprintf("Extended on %s, from the follow-up “%s”: research of %s, which read %s, added the section “%s” to version %d, citing %s.",
		at.Format("2 January 2006"), strings.Join(strings.Fields(j.Question), " "), count(parts, "part", "parts"), count(read, "source", "sources"), heading, j.ext.version, news)
}

// extendNoteText is what the note of a task that extends a report says in
// the chat it was started from. pass says what it found may be written
// there.
func extendNoteText(j row, pass bool) string {
	report := j.ext.title
	switch j.stored {
	case StatusDone:
		if !pass {
			return fmt.Sprintf("Research “%s” is done. It was sent content from a sensitive space, so what it found stays in its own chat, and the report “%s” here is not changed: this chat may reach a model that may not read it.", j.Title, report)
		}
		base := splitReport(j.ext.base)
		added := 0
		for _, src := range j.Sources {
			if src.N > base.last {
				added++
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Research “%s” is done, and the report “%s” is brought up to date with what it found.", j.Title, report)
		if j.AtBudget {
			b.WriteString(" " + budgetLine(j, j.SpentMicros))
		}
		if j.Summary != "" {
			b.WriteString("\n\n" + j.Summary)
		}
		fmt.Fprintf(&b, "\n\nThe new version is saved in this chat, in the artifact “%s”, with the change noted under “About this report”. Its new section cites %s new to the report, of the %s this research read",
			report, count(added, "source", "sources"), count(j.SourcesRead, "source", "sources"))
		if j.Dropped > 0 {
			fmt.Fprintf(&b, "; %s that named no source that was read %s taken out", count(j.Dropped, "citation", "citations"), wasWere(j.Dropped))
		}
		fmt.Fprintf(&b, ". It spent %s of its budget of %s.", usage.Dollars(j.SpentMicros), usage.Dollars(j.BudgetMicros))
		if j.Notice != "" {
			b.WriteString("\n\n" + j.Notice)
		}
		return b.String()
	case StatusStopped:
		return fmt.Sprintf("Research “%s” was stopped before it wrote anything, so the report “%s” is not changed. Its own chat and its parts' chats have what it did.", j.Title, report)
	}
	why := "It failed."
	if j.Error != nil && j.Error.Message != "" {
		why = j.Error.Message
	}
	return fmt.Sprintf("Research “%s” did not finish, so the report “%s” is not changed. %s Its own chat and its parts' chats have what it did.", j.Title, report, why)
}

// saveVersion keeps a task's report as the next version of the report it
// extends, once: a version of that artifact already written for the task's
// request id is it. When that artifact is gone, the report is saved as a
// new one in the chat.
func (r *Runner) saveVersion(ctx context.Context, s *tenant.Store, j row, chatID string) (string, error) {
	versions, err := artifacts.Versions(ctx, s, j.ext.artifactID)
	switch {
	case err == nil:
		for _, v := range versions {
			if v.RequestID == j.requestID {
				return j.ext.artifactID, nil
			}
		}
		content := j.report
		a, _, err := artifacts.Update(ctx, s, r.o.Artifacts, chatID, j.ext.artifactID, artifacts.Change{Content: &content}, j.requestID)
		if err == nil {
			return a.ID, nil
		}
		if !errors.Is(err, artifacts.ErrNotFound) {
			return "", err
		}
	case !errors.Is(err, artifacts.ErrNotFound):
		return "", err
	}
	a, _, err := artifacts.Create(ctx, s, r.o.Artifacts, chatID, artifacts.Draft{Type: artifacts.KindMarkdown, Title: j.ext.title, Content: j.report}, j.requestID)
	return a.ID, err
}
