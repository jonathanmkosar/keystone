package turn

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"keystone/internal/api"
	"keystone/internal/backup"
	"keystone/internal/knowledge"
	"keystone/internal/knowledge/memory"
	"keystone/internal/knowledge/personmap"
	"keystone/internal/knowledge/portable"
	"keystone/internal/memfile"
	"keystone/settings"
)

// This file is the server side of a copy of a whole memory (P28-01): one
// file to save, sealed under a passphrase or open, and the same file
// brought in. internal/knowledge/portable decides what is in it.
// docs/architecture/memory-copy.md is the whole of it.

// KeyMemoryCopyMaxMB is the largest copy brought in.
const KeyMemoryCopyMaxMB = "knowledge.memory_copy_max_mb"

// MemoryCopyBody asks for a copy: sealed under a passphrase, or open.
type MemoryCopyBody struct {
	// Passphrase seals the file. Nothing keeps it: without it the file
	// cannot be opened again.
	Passphrase string `json:"passphrase,omitempty"`
	// Open asks for a file that is not sealed, for a tool that cannot open
	// a sealed one.
	Open bool `json:"open,omitempty"`
}

// MemoryCopyIn is a sealed copy to bring in.
type MemoryCopyIn struct {
	File       []byte `json:"file"` // base64
	Passphrase string `json:"passphrase"`
}

// copyMaxBytes is the setting, for the routes, which are made before any
// person's settings are read.
func copyMaxBytes() int64 {
	reg, err := settings.Registry()
	if err != nil {
		return 64 << 20
	}
	for _, st := range reg {
		if st.Key == KeyMemoryCopyMaxMB {
			if n, err := strconv.ParseInt(settings.DefaultFor(st), 10, 64); err == nil && n >= 1 && n <= 1024 {
				return n << 20
			}
		}
	}
	return 64 << 20
}

func memoryCopyRoutes(r *Runner) []api.Route {
	const base = api.Prefix + "memory/copy"
	return []api.Route{
		{
			Method: "POST", Path: base, Handle: r.memoryCopy, Body: MemoryCopyBody{},
			Summary: "The person's whole memory as one file to save: each group and whether it is sensitive, each page, each source, the facts with what replaced what, and the profile, in the Portable Memory format. Sealed under the passphrase given, which nothing keeps, or an open zip with open. What was forgotten is not in it.",
		},
		{
			Method: "POST", Path: base + "/in", Handle: r.memoryCopyIn, Body: MemoryCopyIn{}, Reply: portable.Taken{}, MaxBodyBytes: copyMaxBytes()*4/3 + 4096,
			Summary: "Bring in a sealed copy of a memory, as base64 with its passphrase. Nothing here is removed, a page that is newer here stays, and what is here already is not added again. An open copy goes to the import route.",
		},
	}
}

// CopyName is the name a copy is saved under on a day.
func CopyName(now time.Time, open bool) string {
	name := "keystone-memory-" + now.Format("2006-01-02")
	if open {
		return name + ".mem.zip"
	}
	return name + ".ksmem"
}

func (r *Runner) memoryCopy(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body MemoryCopyBody
	if !api.ReadJSON(w, req, &body) {
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	ctx := req.Context()
	least := r.bounded(ctx, c.Store, "backup.passphrase_min_length", 1, 1000, 12)
	switch {
	case body.Open && body.Passphrase != "":
		refused(w, req, "an open copy takes no passphrase")
		return
	case !body.Open && utf8.RuneCountInString(body.Passphrase) < least:
		refused(w, req, "give a passphrase of at least "+strconv.Itoa(least)+" characters")
		return
	}
	now := time.Now()
	b, n, err := portable.Write(ctx, c.Store, ks, r.setting(ctx, c.Store, knowledge.SettingAdapter), now)
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	if n.Empty() {
		api.Error(w, req, http.StatusConflict, "nothing_kept", "nothing is remembered yet, so there is nothing to copy")
		return
	}
	files, err := b.Files()
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	var buf bytes.Buffer
	kind := "application/octet-stream"
	if body.Open {
		kind = "application/zip"
		err = memfile.Zip(&buf, files, now)
	} else {
		err = memfile.Seal(&buf, body.Passphrase, r.bounded(ctx, c.Store, "backup.passphrase_rounds", backup.MinRounds, backup.MaxRounds, 2_000_000), files, now)
	}
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	r.logf("%s %s %s: tenant %s saved a copy of their memory: %d pages, %d sources, %d facts, sealed %t",
		c.RequestID, req.Method, req.URL.Path, c.Store.TenantID(), n.Pages, n.Sources, n.Facts, !body.Open)
	saveFile(w, CopyName(now, body.Open), kind, buf.Bytes())
}

// saveFile answers with a file to save and never a page: nothing in it is
// drawn or run.
func saveFile(w http.ResponseWriter, name, kind string, data []byte) {
	head := w.Header()
	head.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	head.Set("Cache-Control", "no-store")
	head.Set("Content-Type", kind)
	head.Set("Content-Length", strconv.Itoa(len(data)))
	head.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (r *Runner) memoryCopyIn(w http.ResponseWriter, req *http.Request, c api.Call) {
	var body MemoryCopyIn
	if !api.ReadJSON(w, req, &body) {
		return
	}
	ks := r.memoryStore(w, req, c)
	if ks == nil {
		return
	}
	defer ks.Close()
	if !memfile.IsSealed(body.File) {
		refused(w, req, "that is not a sealed copy of a memory")
		return
	}
	files, err := memfile.Unseal(bytes.NewReader(body.File), body.Passphrase, copyMaxBytes()*4)
	if err != nil {
		copyFailed(w, req, err)
		return
	}
	r.takeCopy(w, req, c, ks, files)
}

// takeOpenCopy brings in a zip that is an open copy.
func (r *Runner) takeOpenCopy(w http.ResponseWriter, req *http.Request, c api.Call, ks knowledge.Store, zr *zip.Reader) {
	files, err := memfile.Unzip(zr, copyMaxBytes()*4)
	if err != nil {
		copyFailed(w, req, err)
		return
	}
	r.takeCopy(w, req, c, ks, files)
}

func (r *Runner) takeCopy(w http.ResponseWriter, req *http.Request, c api.Call, ks knowledge.Store, files map[string][]byte) {
	b, err := memfile.Read(files)
	if err != nil {
		copyFailed(w, req, err)
		return
	}
	// It is carried through when the page that sent it is closed.
	ctx := context.WithoutCancel(req.Context())
	name := r.setting(ctx, c.Store, knowledge.SettingAdapter)
	most := r.bounded(ctx, c.Store, personmap.SettingProfileMaxChars, 1, personmap.MaxProfileChars, 4000)
	done, err := portable.Take(ctx, c.Store, ks, name, b, time.Now(), most)
	if errors.Is(err, memfile.ErrDamaged) {
		copyFailed(w, req, err)
		return
	}
	if err != nil {
		r.pageFailed(w, req, c, err)
		return
	}
	r.logf("%s %s %s: tenant %s brought in a copy of a memory: %d pages added, %d changed, %d kept, %d sources, %d facts, %d things skipped",
		c.RequestID, req.Method, req.URL.Path, c.Store.TenantID(), done.Added, done.Changed, done.Kept, done.Sources, done.Facts, len(done.Skipped))
	api.WriteJSON(w, http.StatusOK, done)
}

func copyFailed(w http.ResponseWriter, req *http.Request, err error) {
	words := err.Error()
	if at := strings.IndexByte(words, '\n'); at > 0 {
		words = words[:at]
	}
	switch {
	case errors.Is(err, memfile.ErrPassphrase):
		api.Error(w, req, http.StatusForbidden, "wrong_passphrase", memfile.ErrPassphrase.Error())
	case errors.Is(err, memfile.ErrTooLarge):
		api.Error(w, req, http.StatusRequestEntityTooLarge, "too_large", memfile.ErrTooLarge.Error())
	default:
		refused(w, req, words)
	}
}

// asTaken is an export of Markdown pages in the words of a copy, so the
// import route answers one shape whichever it was sent.
func asTaken(i memory.Imported) portable.Taken {
	return portable.Taken{Added: i.Added, Changed: i.Changed, Same: i.Same, Spaces: i.Spaces, Skipped: i.Skipped}
}
