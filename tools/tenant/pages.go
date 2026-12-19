package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"text/tabwriter"

	"keystone/internal/knowledge"
	_ "keystone/internal/knowledge/builtin" // the built-in store
	"keystone/internal/knowledge/memory"
	_ "keystone/internal/knowledge/waymarks" // named so its refusal is the store's own
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/settings"
)

// The pages command (P6-09) brings an export of Markdown pages into one
// tenant's knowledge store, as the Memory screen's Import does, and writes
// a tenant's pages out as one (P6-13), as its Export does.

const pagesUsage = "tenant pages check <export.zip>   (reads the export and says where each page would go; opens no tenant)\n" +
	"       tenant pages import <tenant-id> <export.zip>\n" +
	"       tenant pages export <tenant-id> <new-file.zip>   (writes every page out; sensitive ones too, not encrypted)"

var errPagesUsage = errors.New("usage: " + pagesUsage)

func pagesMain(in *tenant.Install, args []string) {
	err := runPages(in, args, os.Stdout)
	if errors.Is(err, errPagesUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runPages(in *tenant.Install, args []string, out io.Writer) error {
	reg, err := settings.Registry()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 2 && args[0] == "check":
		// The registry's defaults: no tenant is opened, so none of its own
		// values are read.
		lim, _ := memory.ReadLimits(func(key string) string {
			st, _ := settings.Lookup(reg, key)
			return st.Default
		})
		pages, skipped, err := readExport(args[1], lim)
		if err != nil {
			return err
		}
		listExport(out, pages, skipped)
		fmt.Fprintf(out, "\n%d pages would be brought in, and %d files skipped. Nothing was written.\n", len(pages), len(skipped))
		return nil
	case len(args) == 3 && (args[0] == "import" || args[0] == "export"):
	default:
		return errPagesUsage
	}

	id, file := args[1], args[2]
	s, err := in.Store(id)
	if err != nil {
		return err
	}
	defer s.Close()
	ctx := context.Background()
	get := func(key string) string {
		v, err := tenantsettings.Get(ctx, s, reg, key)
		if err != nil {
			return ""
		}
		return v
	}
	lim, problems := memory.ReadLimits(get)
	for _, p := range problems {
		fmt.Fprintln(out, "Note: "+p)
	}
	adapter := get(knowledge.SettingAdapter)
	if (adapter == "" || adapter == knowledge.None) && args[0] == "export" {
		return fmt.Errorf("tenant %s has no knowledge store, so it has no pages to write out", id)
	}
	if adapter == "" || adapter == knowledge.None {
		return fmt.Errorf("tenant %s has no knowledge store, so there is nowhere to put pages; set %s to built-in first:\n  tenant setting set %s %s built-in",
			id, knowledge.SettingAdapter, id, knowledge.SettingAdapter)
	}
	ks, err := knowledge.Open(ctx, adapter, s)
	if err != nil {
		return err
	}
	defer ks.Close()
	if args[0] == "export" {
		return writeExport(ctx, ks, id, file, out)
	}
	if !ks.Capabilities().WritePage {
		return fmt.Errorf("tenant %s keeps its knowledge in %s, which writes its own pages and takes none from here", id, adapter)
	}
	pages, skipped, err := readExport(file, lim)
	if err != nil {
		return err
	}
	done, err := memory.Import(ctx, ks, pages, skipped)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Brought into tenant %s: %d pages added, %d changed, %d there already as they are.\n", id, done.Added, done.Changed, done.Same)
	if len(done.Spaces) > 0 {
		fmt.Fprintf(out, "Groups: %d.\n", len(done.Spaces))
	}
	for _, sk := range done.Skipped {
		fmt.Fprintf(out, "Skipped %s: %s\n", sk.File, sk.Why)
	}
	return nil
}

// writeExport writes a tenant's pages to a new file. A file that is there
// is left alone, and a file that could not be finished is taken away. It
// prints counts and never a page's title or words.
func writeExport(ctx context.Context, ks knowledge.Store, id, file string, out io.Writer) error {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s is already there, and is left as it is; name a new file", file)
		}
		return err
	}
	done, err := memory.WriteExport(ctx, ks, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && done.Pages == 0 {
		err = fmt.Errorf("tenant %s has no pages to write out", id)
	}
	if err != nil {
		os.Remove(file)
		return err
	}
	fmt.Fprintf(out, "Wrote %d pages of tenant %s from %d groups to %s.\n", done.Pages, id, len(done.Spaces), file)
	for _, left := range done.Left {
		fmt.Fprintf(out, "Left out one page: %s\n", left.Why)
	}
	fmt.Fprintln(out, "The file holds sensitive groups too and is not encrypted: keep it where you keep private things.")
	return nil
}

func readExport(file string, lim memory.Limits) ([]memory.ExportPage, []memory.Skipped, error) {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return nil, nil, fmt.Errorf("%s is not a zip file that can be read: %w", file, err)
	}
	defer zr.Close()
	return memory.ReadExport(&zr.Reader, lim)
}

// listExport prints where each page would go. It prints titles and places
// and never a page's words.
func listExport(out io.Writer, pages []memory.ExportPage, skipped []memory.Skipped) {
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].Space < pages[j].Space })
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "GROUP\tTITLE\tKIND\tFILE")
	for _, p := range pages {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.Space, p.Title, p.Kind, p.File)
	}
	w.Flush()
	for _, sk := range skipped {
		fmt.Fprintf(out, "Skipped %s: %s\n", sk.File, sk.Why)
	}
}
