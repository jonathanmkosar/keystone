package memory

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"keystone/internal/knowledge"
)

// This file writes a person's pages out (P6-13): the other half of
// ReadExport and Import. docs/architecture/memory-pages.md describes it,
// and decision 1038 says what is written and what is not.

// ExportFolder is the one folder around everything in a written export.
// ReadExport takes one such folder off, so a store with only topics is not
// read back as pages about the person.
const ExportFolder = "keystone-memory"

// Exported says what writing an export did.
type Exported struct {
	// Pages is how many pages were written.
	Pages int
	// Spaces are the spaces they came from, in order.
	Spaces []string
	// Left are pages that could not be written as a file, and why.
	Left []Skipped
}

// WriteExport writes every page of a store to w as a zip of Markdown
// files, in the shape ReadExport reads: each page a file with its title and
// opening line between two lines of three hyphens, then the rest of its
// words. A page about the person is at the top, the pages of topics, areas
// and people are in folders of those names, a project's pages are under
// projects, and any other space is a folder of its own name.
//
// Every space is written, the sensitive ones too: the export goes to the
// person, and is theirs to keep safe. What the memory pass kept from chats
// and no page cites yet is not a page, and is not written.
func WriteExport(ctx context.Context, ks knowledge.Store, w io.Writer) (Exported, error) {
	out := Exported{Spaces: []string{}}
	entries, err := ks.Catalog(ctx)
	if err != nil {
		return out, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Space != entries[j].Space {
			return entries[i].Space < entries[j].Space
		}
		return entries[i].Path < entries[j].Path
	})
	zw := zip.NewWriter(w)
	taken := map[string]bool{}
	spaces := map[string]bool{}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		p, err := ks.ReadPage(ctx, e.ID)
		if err != nil {
			return out, err
		}
		name := FileOf(p.Space, p.Path, p.Kind)
		switch {
		case name == "":
			out.Left = append(out.Left, Skipped{File: p.Space + "/" + p.Path, Why: "its place cannot be a file's name"})
			continue
		case taken[strings.ToLower(name)]:
			out.Left = append(out.Left, Skipped{File: name, Why: "another page is written under that name"})
			continue
		}
		taken[strings.ToLower(name)] = true
		head := &zip.FileHeader{Name: ExportFolder + "/" + name, Method: zip.Deflate}
		if when, err := time.Parse(time.RFC3339, p.Updated); err == nil {
			head.Modified = when.UTC()
		}
		f, err := zw.CreateHeader(head)
		if err != nil {
			return out, err
		}
		if _, err := io.WriteString(f, PageFile(p.Title, p.Kind, p.Body)); err != nil {
			return out, err
		}
		out.Pages++
		if !spaces[p.Space] {
			spaces[p.Space] = true
			out.Spaces = append(out.Spaces, p.Space)
		}
	}
	return out, zw.Close()
}

// FileOf says where a page is written in an export, so that place reads it
// back into the same space at the same path. An empty name means the page's
// space or path cannot be a file's name.
func FileOf(space, where, kind string) string {
	parts := append([]string{space}, strings.Split(where, "/")...)
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || part != strings.TrimSpace(part) || strings.ContainsAny(part, `\`) {
			return ""
		}
	}
	file := where + ".md"
	switch {
	case space == SpaceYou && !strings.Contains(where, "/"):
		return file
	case KindOfSpace(space) != "":
		return space + "/" + file
	case strings.EqualFold(space, "projects"), KindOfSpace(strings.ToLower(space)) != "":
		// A space whose name is one of the export's own folders, in other
		// letters, would be read back as that folder.
		return ""
	case kind == KindProject, projectKind(where) == kind && kind != "":
		return path.Join("projects", space, file)
	}
	return space + "/" + file
}

// projectKind is the kind place gives a page of a project by the folder it
// is in there: people/marek is a person. A page straight in the project has
// none of these.
func projectKind(where string) string {
	folder, _, in := strings.Cut(where, "/")
	if !in {
		return ""
	}
	return KindOfSpace(strings.ToLower(folder))
}

// PageFile is a page as a file of an export: its title, opening line and
// kind up front, then the rest of its words. A kind that is not one plain
// word is left out, and the page's folder says its kind when it is read.
func PageFile(title, kind, body string) string {
	lead, rest := knowledge.SplitLead(body)
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", strconv.Quote(title))
	if lead != "" {
		fmt.Fprintf(&b, "description: %s\n", strconv.Quote(lead))
	}
	if plainKind(kind) {
		fmt.Fprintf(&b, "kind: %s\n", kind)
	}
	b.WriteString("---\n")
	if rest != "" {
		b.WriteString("\n" + rest + "\n")
	}
	return b.String()
}
