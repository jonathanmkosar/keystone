package turn

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"keystone/internal/api"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/memory"
	"keystone/internal/memfile"
	"keystone/internal/tenant"
)

// This file is the server side of a person's own pages (P6-09): reading one
// page whole, writing, changing and removing one, bringing in an export of
// Markdown pages, and writing one out (P6-13). internal/knowledge/memory decides what each does; here
// the settings are read and the store is opened.
// docs/architecture/memory-pages.md is the whole of it.

// MemoryPageView is one page, whole, as the Memory screen shows it.
type MemoryPageView struct {
	ID        string `json:"id"`
	Space     string `json:"space"`
	Sensitive bool   `json:"sensitive"`
	Path      string `json:"path"`
	Title     string `json:"title"`
	Kind      string `json:"kind,omitempty"`
	// Summary is the page's opening line, and Body the rest of its words.
	Summary string `json:"summary"`
	Body    string `json:"body"`
	// Updated is when the page last changed, when the store says.
	Updated string `json:"updated,omitempty"`
	// Sources counts the sources the page cites.
	Sources int `json:"sources"`
	// CanChange says the store takes a changed page and removes one.
	CanChange bool `json:"can_change"`
}

// MemoryPageDraft is the body of a change to a page.
type MemoryPageDraft struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

// MemoryPageNew is the body of a new page: a draft and the space it goes to.
type MemoryPageNew struct {
	Space   string `json:"space"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
}

// MemoryPageGone answers the removal of a page.
type MemoryPageGone struct {
	Removed bool `json:"removed"`
}

func pageView(p knowledge.Page, caps knowledge.Capabilities) MemoryPageView {
	lead, rest := knowledge.SplitLead(p.Body)
	return MemoryPageView{
		ID: p.ID, Space: p.Space, Sensitive: p.Label.Sensitive(), Path: p.Path, Title: p.Title, Kind: p.Kind,
		Summary: lead, Body: rest, Updated: p.Updated, Sources: len(p.Sources), CanChange: caps.WritePage,
	}
}

// pageLimits reads the bounds of a person's own pages from the settings.
func (r *Runner) pageLimits(ctx context.Context, s *tenant.Store) memory.Limits {
	lim, problems := memory.ReadLimits(func(key string) string { return r.setting(ctx, s, key) })
	for _, p := range problems {
		r.logf("turns: tenant %s: %s", s.TenantID(), p)
	}
	return lim
}

// memoryStore opens the person's store for a call about their pages, or
// answers the call and returns nil.
func (r *Runner) memoryStore(w http.ResponseWriter, req *http.Request, c api.Call) knowledge.Store {
	if err := r.setup(); err != nil {
		r.answer(w, req, c, err)
		return nil
	}
	ctx, s := req.Context(), c.Store
	name := r.setting(ctx, s, knowledge.SettingAdapter)
	if name == "" || name == knowledge.None {
		api.Error(w, req, http.StatusConflict, "no_store", "there is no knowledge store, so there are no pages; choose one in Settings, under Knowledge store")
		return nil
	}
	ks, err := knowledge.Open(ctx, name, s)
	if err != nil {
		r.logf("%s %s %s: the knowledge store did not open: %v", c.RequestID, req.Method, req.URL.Path, err)
		api.Error(w, req, http.StatusServiceUnavailable, "unavailable", "the knowledge store did not open")
		return nil
	}
	return ks
}

// pageFailed answers a call about a page that ended in err.
func (r *Runner) pageFailed(w http.ResponseWriter, req *http.Request, c api.Call, err error) {
	switch {
	case errors.Is(err, knowledge.ErrNotFound):
		api.Error(w, req, http.StatusNotFound, "not_found", "there is no such page; read the Memory screen again")
	case errors.Is(err, memory.ErrTaken):
		api.Error(w, req, http.StatusConflict, "taken", "a page of that title is already in that group; change that page, or give this one another title")
	case errors.Is(err, memory.ErrTooLarge):
		api.Error(w, req, http.StatusRequestEntityTooLarge, "too_large", errWords(err, memory.ErrTooLarge))
	case errors.Is(err, knowledge.ErrInvalid):
		refused(w, req, errWords(err, knowledge.ErrInvalid))
	case errors.Is(err, knowledge.ErrNotSupported):
		api.Error(w, req, http.StatusConflict, "cannot_change", "your knowledge store writes its own pages and takes none from here")
	case errors.Is(err, knowledge.ErrUnavailable):
		r.logf("%s %s %s: %v", c.RequestID, req.Method, req.URL.Path, err)
		api.Error(w, req, http.StatusServiceUnavailable, "unavailable", "the knowledge store could not be reached, so nothing was changed")
	default:
		r.answer(w, req, c, err)
	}
}

// errWords gives an error's own words, without the kind in front of them.
func errWords(err, kind error) string {
	text := err.Error()
	if at := strings.Index(text, kind.Error()+": "); at >= 0 {
		return text[at+len(kind.Error())+2:]
	}
	return text
}

func (r *Runner) memoryPage(w http.ResponseWriter, req *http.Request, c api.Call) {
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	ctx, id := req.Context(), req.PathValue("id")
	caps := ks.Capabilities()
	if _, _, elsewhere := knowledge.Elsewhere(id); elsewhere {
		// A page of another store the person holds things in, to read only (P28-03).
		all, err := r.openStores(ctx, c.Store, r.setting(ctx, c.Store, knowledge.SettingAdapter))
		if err != nil {
			r.pageFailed(w, req, c, err)
			return
		}
		defer all.Close()
		ks, caps = all, knowledge.Capabilities{}
	}
	p, err := ks.ReadPage(ctx, id)
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, pageView(p, caps))
}

func (r *Runner) memoryPageNew(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body MemoryPageNew
	if !api.ReadJSON(w, req, &body) {
		return
	}
	space := strings.TrimSpace(body.Space)
	if space == "" {
		refused(w, req, "give space: the group the page goes in")
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	ctx := req.Context()
	p, err := memory.NewPage(ctx, ks, space, memory.KindOfSpace(space), memory.Draft{Title: body.Title, Summary: body.Summary, Body: body.Body}, r.pageLimits(ctx, c.Store))
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusCreated, pageView(p, ks.Capabilities()))
}

func (r *Runner) memoryPageChange(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body MemoryPageDraft
	if !api.ReadJSON(w, req, &body) {
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	ctx := req.Context()
	p, err := memory.ChangePage(ctx, ks, req.PathValue("id"), memory.Draft{Title: body.Title, Summary: body.Summary, Body: body.Body}, r.pageLimits(ctx, c.Store))
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, pageView(p, ks.Capabilities()))
}

func (r *Runner) memoryPageRemove(w http.ResponseWriter, req *http.Request, c api.Call) {
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	if err := ks.RemovePage(req.Context(), req.PathValue("id")); err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, MemoryPageGone{Removed: true})
}

// memoryImport takes a zip as the request body. The server's own limit on
// a body bounds it.
func (r *Runner) memoryImport(w http.ResponseWriter, req *http.Request, c api.Call) {
	raw, err := io.ReadAll(req.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			api.Error(w, req, http.StatusRequestEntityTooLarge, "too_large", "the export is larger than a request may be")
			return
		}
		refused(w, req, "the export could not be read")
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		refused(w, req, "that is not a zip file: send the export as it was downloaded")
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	ctx := req.Context()
	if memfile.IsBundle(zr) { // a copy of a whole memory (P28-01)
		r.takeOpenCopy(w, req, c, ks, zr)
		return
	}
	if !ks.Capabilities().WritePage {
		r.pageFailed(w, req, c, knowledge.ErrNotSupported)
		return
	}
	pages, skipped, err := memory.ReadExport(zr, r.pageLimits(ctx, c.Store))
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	out, err := memory.Import(ctx, ks, pages, skipped)
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	r.logf("%s %s %s: tenant %s brought in an export: %d pages added, %d changed, %d the same, %d files skipped",
		c.RequestID, req.Method, req.URL.Path, c.Store.TenantID(), out.Added, out.Changed, out.Same, len(out.Skipped))
	api.WriteJSON(w, http.StatusOK, asTaken(out))
}

// ExportName is the name a person's export is saved under on a day.
func ExportName(now time.Time) string {
	return "keystone-memory-" + now.Format("2006-01-02") + ".zip"
}

// memoryExport answers GET /memory/export: every page of the person's
// store as a zip of Markdown files to save, the shape the import reads. It
// is made whole before the first byte is sent, so a store that fails
// halfway answers with an error and not with half a file.
func (r *Runner) memoryExport(w http.ResponseWriter, req *http.Request, c api.Call) {
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	var buf bytes.Buffer
	done, err := memory.WriteExport(req.Context(), ks, &buf)
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	if done.Pages == 0 {
		api.Error(w, req, http.StatusConflict, "no_pages", "there are no pages to save yet")
		return
	}
	for _, left := range done.Left {
		r.logf("%s %s %s: a page was left out of the export: %s", c.RequestID, req.Method, req.URL.Path, left.Why)
	}
	r.logf("%s %s %s: tenant %s saved an export of %d pages from %d spaces, %d left out",
		c.RequestID, req.Method, req.URL.Path, c.Store.TenantID(), done.Pages, len(done.Spaces), len(done.Left))
	saveFile(w, ExportName(time.Now()), "application/zip", buf.Bytes())
}
