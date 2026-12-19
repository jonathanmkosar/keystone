package memory

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"keystone/internal/knowledge"
)

// This file is the pages a person keeps in their knowledge store by hand
// (P6-09): a page written or changed on the Memory screen, and a folder of
// Markdown pages brought in whole, such as the memory another assistant
// exported. It speaks the store interface alone, and asks for WritePage.
// docs/architecture/memory-pages.md is the whole of it.

// The settings of a person's own pages, in settings/knowledge.json.
const (
	SettingPageMaxChars      = "knowledge.memory_page_max_chars"
	SettingPageTitleMaxChars = "knowledge.memory_page_title_max_chars"
	SettingImportMaxPages    = "knowledge.memory_import_max_pages"
	SettingImportCapitals    = "knowledge.memory_import_capitals"
)

// The spaces and kinds an export's own folders become. A page at the top of
// the export is about the person.
const (
	SpaceYou    = "you"
	SpaceTopics = "topics"
	SpaceAreas  = "areas"
	SpacePeople = "people"

	KindYou     = "you"
	KindTopic   = "topic"
	KindArea    = "area"
	KindPerson  = "person"
	KindProject = "project"
)

// KindOfSpace is the kind of a page written into one of the spaces an
// export's own folders become. A page of any other space has no kind.
func KindOfSpace(space string) string {
	switch space {
	case SpaceYou:
		return KindYou
	case SpaceTopics:
		return KindTopic
	case SpaceAreas:
		return KindArea
	case SpacePeople:
		return KindPerson
	}
	return ""
}

// ErrTooLarge means a page, or an export, is larger than the settings allow.
var ErrTooLarge = errors.New("memory: too large")

// ErrTaken means a new page's title makes the path of a page that is there.
var ErrTaken = errors.New("memory: a page is already there")

// Limits bound a page a person writes and an export they bring in.
type Limits struct {
	// PageMaxChars is the longest page, its opening line and body together.
	PageMaxChars int
	// TitleMaxChars is the longest title.
	TitleMaxChars int
	// ImportMaxPages is the most pages one export may hold.
	ImportMaxPages int
	// Capitals are words written in their own way in a title made from a
	// file's name, such as API or iOS.
	Capitals []string
}

// ReadLimits reads the limits from the settings, through get. A value that
// does not read as a number within its bounds gives way to the default, and
// is named in problems for the log.
func ReadLimits(get func(key string) string) (lim Limits, problems []string) {
	number := func(key string, least, most, fallback int) int {
		n, err := strconv.Atoi(strings.TrimSpace(get(key)))
		if err != nil || n < least || n > most {
			problems = append(problems, fmt.Sprintf("the setting %s does not read as a number from %d to %d, so %d is used", key, least, most, fallback))
			return fallback
		}
		return n
	}
	lim.PageMaxChars = number(SettingPageMaxChars, 200, 500000, 20000)
	lim.TitleMaxChars = number(SettingPageTitleMaxChars, 10, 500, 120)
	lim.ImportMaxPages = number(SettingImportMaxPages, 1, 10000, 500)
	lim.Capitals = strings.Fields(get(SettingImportCapitals))
	return lim, problems
}

// Draft is a page as a person writes it: a title, an opening line that says
// what the page is, and the rest.
type Draft struct {
	Title   string
	Summary string
	Body    string
}

// clean checks a draft against the limits and gives it back tidied: the
// title and opening line on one line each, the body's line ends plain.
func clean(d Draft, lim Limits) (Draft, error) {
	d.Title = strings.Join(strings.Fields(d.Title), " ")
	d.Summary = strings.Join(strings.Fields(d.Summary), " ")
	d.Body = strings.TrimSpace(strings.ReplaceAll(d.Body, "\r\n", "\n"))
	switch {
	case d.Title == "":
		return d, fmt.Errorf("%w: a page needs a title", knowledge.ErrInvalid)
	case utf8.RuneCountInString(d.Title) > lim.TitleMaxChars:
		return d, fmt.Errorf("%w: the title is longer than %d characters", ErrTooLarge, lim.TitleMaxChars)
	case d.Summary == "" && d.Body == "":
		return d, fmt.Errorf("%w: a page needs some words", knowledge.ErrInvalid)
	case !utf8.ValidString(d.Title) || !utf8.ValidString(d.Summary) || !utf8.ValidString(d.Body) || strings.ContainsRune(d.Body, 0):
		return d, fmt.Errorf("%w: the page is not text", knowledge.ErrInvalid)
	}
	if d.Summary != "" && knowledge.Lead(d.Summary) != d.Summary {
		return d, fmt.Errorf("%w: the opening line is plain words, not a heading or a list", knowledge.ErrInvalid)
	}
	if n := utf8.RuneCountInString(knowledge.JoinLead(d.Summary, d.Body)); n > lim.PageMaxChars {
		return d, fmt.Errorf("%w: the page is %d characters, and the longest is %d", ErrTooLarge, n, lim.PageMaxChars)
	}
	return d, nil
}

// Slug makes a page's path from its title: lower-case words joined by
// hyphens. A title with no letter or digit has none.
func Slug(title string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			gap = false
			b.WriteRune(r)
		default:
			gap = true
		}
	}
	return b.String()
}

// NewPage writes a page of the person's own into a space. Its path is its
// title's Slug, and a page that is there already is not replaced: ErrTaken.
func NewPage(ctx context.Context, ks knowledge.Store, space, kind string, d Draft, lim Limits) (knowledge.Page, error) {
	if !ks.Capabilities().WritePage {
		return knowledge.Page{}, knowledge.ErrNotSupported
	}
	d, err := clean(d, lim)
	if err != nil {
		return knowledge.Page{}, err
	}
	space = strings.TrimSpace(space)
	slug := Slug(d.Title)
	if slug == "" {
		return knowledge.Page{}, fmt.Errorf("%w: the title needs a letter or a digit", knowledge.ErrInvalid)
	}
	entries, err := ks.Catalog(ctx)
	if err != nil {
		return knowledge.Page{}, err
	}
	for _, e := range entries {
		if e.Space == space && e.Path == slug {
			return knowledge.Page{}, fmt.Errorf("%w: %q in %s", ErrTaken, e.Title, space)
		}
	}
	return ks.WritePage(ctx, knowledge.NewPage{Space: space, Path: slug, Title: d.Title, Kind: kind, Body: knowledge.JoinLead(d.Summary, d.Body)})
}

// ChangePage replaces a page's title, opening line and body. Its space,
// path, kind and the sources it cites stay.
func ChangePage(ctx context.Context, ks knowledge.Store, id string, d Draft, lim Limits) (knowledge.Page, error) {
	if !ks.Capabilities().WritePage {
		return knowledge.Page{}, knowledge.ErrNotSupported
	}
	d, err := clean(d, lim)
	if err != nil {
		return knowledge.Page{}, err
	}
	old, err := ks.ReadPage(ctx, id)
	if err != nil {
		return knowledge.Page{}, err
	}
	return ks.WritePage(ctx, knowledge.NewPage{
		Space: old.Space, Path: old.Path, Title: d.Title, Kind: old.Kind,
		Body: knowledge.JoinLead(d.Summary, d.Body), Sources: old.Sources,
	})
}

// ExportPage is one page read from an export, placed.
type ExportPage struct {
	// File is the page's file in the export.
	File  string `json:"file"`
	Space string `json:"space"`
	Path  string `json:"path"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	// Body is the page whole: its opening line, then the rest.
	Body string `json:"-"`
}

// Skipped is one file of an export that was not read as a page, and why.
type Skipped struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

// ReadExport reads a zip of Markdown pages, such as the memory export of
// another assistant: each page a file with a name and a description between
// two lines of three hyphens, then its words.
//
// Where a page sits says where it goes. A page at the top is about the
// person (space "you"). The folders topics, areas and people become spaces
// of those names. Each folder of projects becomes a space of its own name.
// Any other folder becomes a space of its name. A file that is no Markdown
// page, or too long, is skipped with the reason; an export with more pages
// than the limit, or with a file outside its own folder, is refused whole.
func ReadExport(zr *zip.Reader, lim Limits) ([]ExportPage, []Skipped, error) {
	type file struct {
		name string
		f    *zip.File
	}
	var files []file
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			continue
		}
		if path.IsAbs(name) || name != path.Clean(name) || strings.HasPrefix(name, "../") {
			return nil, nil, fmt.Errorf("%w: the export holds a file outside its own folder", knowledge.ErrInvalid)
		}
		if base := path.Base(name); strings.HasPrefix(base, ".") || strings.HasPrefix(name, "__MACOSX/") {
			continue // what a file manager leaves behind
		}
		files = append(files, file{name, f})
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("%w: the export holds no file", knowledge.ErrInvalid)
	}
	// One folder around everything is the export's own wrapping.
	if top, _, in := strings.Cut(files[0].name, "/"); in {
		wrapped := true
		for _, f := range files {
			if !strings.HasPrefix(f.name, top+"/") {
				wrapped = false
				break
			}
		}
		if wrapped {
			for i := range files {
				files[i].name = strings.TrimPrefix(files[i].name, top+"/")
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })

	var pages []ExportPage
	var skipped []Skipped
	taken := map[string]string{}
	for _, f := range files {
		skip := func(why string) { skipped = append(skipped, Skipped{File: f.name, Why: why}) }
		if !strings.EqualFold(path.Ext(f.name), ".md") {
			skip("not a Markdown file")
			continue
		}
		if len(pages) >= lim.ImportMaxPages {
			return nil, nil, fmt.Errorf("%w: the export holds more than %d pages", ErrTooLarge, lim.ImportMaxPages)
		}
		// A character is at most four bytes, so a file past this is too long.
		if f.f.UncompressedSize64 > uint64(lim.PageMaxChars)*4+4096 {
			skip(fmt.Sprintf("longer than %d characters", lim.PageMaxChars))
			continue
		}
		rc, err := f.f.Open()
		if err != nil {
			skip("it could not be read")
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, int64(lim.PageMaxChars)*4+4097))
		rc.Close()
		if err != nil {
			skip("it could not be read")
			continue
		}
		space, where, kind := place(f.name)
		if space == "" {
			skip("its folder's name cannot be a group's name")
			continue
		}
		name, description, said, body := frontMatter(string(raw))
		if said != "" {
			// An export Keystone wrote says each page's kind, so a page
			// comes back as the kind it was.
			kind = said
		}
		title := name
		if title == "" || title == Slug(title) || strings.ContainsRune(title, '_') {
			// A name that is a file's name, such as dev-tooling, is made a title.
			if title == "" {
				title = strings.TrimSuffix(path.Base(f.name), path.Ext(f.name))
			}
			title = titled(title, lim.Capitals)
		}
		d, err := clean(Draft{Title: title, Summary: openingLine(description), Body: body}, lim)
		if err != nil {
			skip(strings.TrimPrefix(strings.TrimPrefix(err.Error(), knowledge.ErrInvalid.Error()+": "), ErrTooLarge.Error()+": "))
			continue
		}
		if first, twice := taken[space+"\x00"+where]; twice {
			skip("it lands where " + first + " does")
			continue
		}
		taken[space+"\x00"+where] = f.name
		pages = append(pages, ExportPage{File: f.name, Space: space, Path: where, Title: d.Title, Kind: kind, Body: knowledge.JoinLead(d.Summary, d.Body)})
	}
	if len(pages) == 0 {
		return nil, skipped, fmt.Errorf("%w: the export holds no Markdown page", knowledge.ErrInvalid)
	}
	return pages, skipped, nil
}

// place says where a file of an export goes: its space, its path there and
// its kind. An empty space means its folder cannot name one.
func place(name string) (space, where, kind string) {
	parts := strings.Split(strings.TrimSuffix(name, path.Ext(name)), "/")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" || parts[i] == "." || parts[i] == ".." {
			return "", "", ""
		}
	}
	kindOf := func(folder string) string {
		switch strings.ToLower(folder) {
		case SpaceTopics:
			return KindTopic
		case SpaceAreas:
			return KindArea
		case SpacePeople:
			return KindPerson
		}
		return ""
	}
	switch {
	case len(parts) == 1:
		return SpaceYou, parts[0], KindYou
	case strings.EqualFold(parts[0], "projects") && len(parts) >= 3:
		kind = KindProject
		if len(parts) > 3 {
			if k := kindOf(parts[2]); k != "" {
				kind = k
			}
		}
		return parts[1], strings.Join(parts[2:], "/"), kind
	case kindOf(parts[0]) != "":
		return strings.ToLower(parts[0]), strings.Join(parts[1:], "/"), kindOf(parts[0])
	}
	return parts[0], strings.Join(parts[1:], "/"), ""
}

// frontMatter reads the name, the description and the kind between a
// file's two opening lines of three hyphens, and gives the rest. A file
// with none is all body. A kind that is not one plain word is not read.
func frontMatter(text string) (name, description, kind, body string) {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", "", "", text
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return "", "", "", text
	}
	for _, line := range lines[1:end] {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && value[0] == '"' {
			if plain, err := strconv.Unquote(value); err == nil {
				value = plain
			}
		} else if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' {
			value = strings.ReplaceAll(value[1:len(value)-1], "''", "'")
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "name", "title":
			if name == "" || strings.EqualFold(strings.TrimSpace(key), "title") {
				name = strings.TrimSpace(value)
			}
		case "description", "summary":
			description = strings.TrimSpace(value)
		case "kind":
			if plainKind(value) {
				kind = value
			}
		}
	}
	return name, description, kind, strings.Join(lines[end+1:], "\n")
}

// kindMaxChars is the longest kind an export's page may say. A kind is a
// word such as topic or person, in the store's own words.
const kindMaxChars = 40

// plainKind reports whether a kind is one plain word: letters, digits,
// hyphens and underscores, and not too long.
func plainKind(kind string) bool {
	if kind == "" || len(kind) > kindMaxChars {
		return false
	}
	for _, r := range kind {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// openingLine makes a description fit to open a page: one line of plain
// words. One that would read as a heading or a list item loses its mark.
func openingLine(description string) string {
	line := strings.Join(strings.Fields(description), " ")
	for line != "" && knowledge.Lead(line) != line {
		_, size := utf8.DecodeRuneInString(line)
		line = strings.TrimSpace(line[size:])
	}
	return line
}

// titled makes a title of a file's name: dev-tooling is Dev Tooling. A word
// among the capitals is written their way.
func titled(name string, capitals []string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || unicode.IsSpace(r) })
	for i, w := range words {
		own := false
		for _, c := range capitals {
			if strings.EqualFold(w, c) {
				words[i], own = c, true
				break
			}
		}
		if own {
			continue
		}
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	return strings.Join(words, " ")
}

// Imported says what bringing an export in did.
type Imported struct {
	// Added, Changed and Same count the pages that were new, that replaced
	// a page with other words, and that were there already as they are.
	Added   int `json:"added"`
	Changed int `json:"changed"`
	Same    int `json:"same"`
	// Spaces are the spaces the pages went to, in order.
	Spaces []string `json:"spaces"`
	// Skipped are the files that were not brought in.
	Skipped []Skipped `json:"skipped"`
}

// Import writes an export's pages into the store. A page already at the
// same space and path is replaced and keeps its id, so bringing the same
// export in twice changes nothing. The pages land in spaces as the store
// labels them: a space that is new is a normal one.
func Import(ctx context.Context, ks knowledge.Store, pages []ExportPage, skipped []Skipped) (Imported, error) {
	out := Imported{Spaces: []string{}, Skipped: skipped}
	if out.Skipped == nil {
		out.Skipped = []Skipped{}
	}
	if !ks.Capabilities().WritePage {
		return out, knowledge.ErrNotSupported
	}
	entries, err := ks.Catalog(ctx)
	if err != nil {
		return out, err
	}
	there := map[string]string{}
	for _, e := range entries {
		there[e.Space+"\x00"+e.Path] = e.ID
	}
	spaces := map[string]bool{}
	for _, p := range pages {
		var before knowledge.Page
		id, had := there[p.Space+"\x00"+p.Path]
		if had {
			if before, err = ks.ReadPage(ctx, id); err != nil {
				return out, err
			}
		}
		np := knowledge.NewPage{Space: p.Space, Path: p.Path, Title: p.Title, Kind: p.Kind, Body: p.Body, Sources: before.Sources}
		after, err := ks.WritePage(ctx, np)
		if err != nil {
			if errors.Is(err, knowledge.ErrInvalid) {
				out.Skipped = append(out.Skipped, Skipped{File: p.File, Why: "the store would not take it"})
				continue
			}
			return out, err
		}
		switch {
		case !had:
			out.Added++
		case after.Revision != before.Revision:
			out.Changed++
		default:
			out.Same++
		}
		if !spaces[p.Space] {
			spaces[p.Space] = true
			out.Spaces = append(out.Spaces, p.Space)
		}
	}
	sort.Strings(out.Spaces)
	return out, nil
}
