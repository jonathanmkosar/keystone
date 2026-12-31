// Package memfile is the file a person's memory travels in: a bundle in
// the Portable Memory format, version 1.2, which is open (MIT) and which
// other assistants' tools read.
//
// A bundle is a folder of plain files: a manifest, one file of records for
// each kind of thing, the deletions, and the checksums of them all. It goes
// as one file in one of two forms. Sealed, under a key made from a
// passphrase, the same way a backup is (internal/backup), because the
// format itself is not encrypted. Or open, as a zip, for a tool that
// cannot open a sealed one.
//
// This package knows the container and not what is in it: what a record
// means is internal/knowledge/portable's.
// docs/architecture/memory-copy.md describes both.
package memfile

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"keystone/internal/backup"
)

const (
	// Format is the version of the format written.
	Format = "1.2.0"
	// SpecURL is where the format is described.
	SpecURL = "https://github.com/MacPaw/portable-memory/blob/main/Spec/portable-memory-spec.md"
	// Folder is the one folder around everything in the file.
	Folder = "keystone-memory.mem"
	// Stamp is how the format writes a time: UTC, whole seconds.
	Stamp = "2006-01-02T15:04:05Z"

	manifestFile   = "manifest.json"
	checksumsFile  = "CHECKSUMS"
	signatureFile  = "manifest.sig"
	tombstonesFile = "audit/tombstones.jsonl"
	logFile        = "audit/log.jsonl"

	maxFiles = 1000
)

var (
	// ErrNotBundle says the file is not a copy of anyone's memory.
	ErrNotBundle = errors.New("that is not a copy of a memory")
	// ErrDamaged says it is one, and a file in it was changed or is missing.
	ErrDamaged = errors.New("the copy is damaged: something in it was changed or is missing")
	// ErrTooLarge says it holds more than may be read.
	ErrTooLarge = errors.New("the copy is larger than may be brought in")
	// ErrPassphrase says the passphrase is wrong.
	ErrPassphrase = errors.New("the passphrase does not open this copy")
)

var kindName = regexp.MustCompile(`^items/([A-Za-z][A-Za-z0-9._-]{0,63})\.jsonl$`)

// Tombstone is one deletion that travels with the bundle: what is gone is
// never brought in again from it.
type Tombstone struct {
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetID"`
}

// Bundle is what a file holds: records by kind, each one a JSON object.
type Bundle struct {
	Format    string
	Generator string
	Created   time.Time
	Items     map[string][]json.RawMessage
	Gone      []Tombstone
	// Capabilities are the optional parts of the format the writer keeps to.
	Capabilities []string
	// Scopes are the ids of the spaces the records name.
	Scopes []string
	// From and To are the days its episodes cover.
	From, To time.Time
}

// Add puts a record under a kind.
func (b *Bundle) Add(kind string, record any) error {
	raw, err := Canonical(record)
	if err != nil {
		return err
	}
	if b.Items == nil {
		b.Items = map[string][]json.RawMessage{}
	}
	b.Items[kind] = append(b.Items[kind], raw)
	return nil
}

type fileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

type coverage struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type manifest struct {
	Format             string         `json:"format"`
	SpecURL            string         `json:"specURL,omitempty"`
	Generator          string         `json:"generator"`
	ConformanceLevel   string         `json:"conformanceLevel"`
	CreatedAt          string         `json:"createdAt"`
	ExportMode         string         `json:"exportMode"`
	Coverage           *coverage      `json:"coverage,omitempty"`
	Scopes             []string       `json:"scopes,omitempty"`
	SchemaVersion      int            `json:"schemaVersion"`
	EmbeddingModel     string         `json:"embeddingModel"`
	EmbeddingDim       int            `json:"embeddingDim"`
	EmbeddingsIncluded bool           `json:"embeddingsIncluded"`
	Capabilities       []string       `json:"capabilities"`
	Counts             map[string]int `json:"counts"`
	Files              []fileEntry    `json:"files"`
	BundleDigest       string         `json:"bundleDigest,omitempty"`
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Files writes a bundle out as the format's files, by path.
func (b Bundle) Files() (map[string][]byte, error) {
	out := map[string][]byte{}
	counts := map[string]int{}
	for kind, records := range b.Items {
		if len(records) == 0 {
			continue
		}
		name := "items/" + kind + ".jsonl"
		if !kindName.MatchString(name) {
			return nil, fmt.Errorf("%q cannot be a kind of record", kind)
		}
		var buf bytes.Buffer
		for _, r := range records {
			buf.Write(r)
			buf.WriteByte('\n')
		}
		out[name], counts[kind] = buf.Bytes(), len(records)
	}
	m := manifest{
		Format: Format, SpecURL: SpecURL, Generator: b.Generator, ConformanceLevel: "L0", CreatedAt: b.Created.UTC().Format(Stamp),
		ExportMode: "full", SchemaVersion: 1, Capabilities: append([]string{}, b.Capabilities...), Counts: counts, Files: []fileEntry{},
		Scopes: append([]string{}, b.Scopes...),
	}
	sort.Strings(m.Scopes)
	if !b.From.IsZero() {
		m.Coverage = &coverage{From: b.From.UTC().Format(Stamp), To: b.To.UTC().Format(Stamp)}
	}
	paths := make([]string, 0, len(out))
	for p := range out {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var sums strings.Builder
	for _, p := range paths {
		m.Files = append(m.Files, fileEntry{Path: p, SHA256: digest(out[p]), Bytes: len(out[p])})
		sums.WriteString(digest(out[p]) + "  " + p + "\n")
	}
	out[checksumsFile] = []byte(sums.String())
	m.BundleDigest = digest(out[checksumsFile])
	raw, err := Canonical(m)
	if err != nil {
		return nil, err
	}
	out[manifestFile] = raw
	return out, nil
}

// Read checks a bundle's files against its manifest and its checksums, and
// gives what is in them. Nothing is given from one that does not check: a
// copy is taken whole or not at all.
func Read(files map[string][]byte) (Bundle, error) {
	raw, ok := files[manifestFile]
	if !ok {
		return Bundle{}, ErrNotBundle
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Bundle{}, fmt.Errorf("%w: its manifest does not read", ErrNotBundle)
	}
	if major, _, _ := strings.Cut(m.Format, "."); major != "1" {
		return Bundle{}, fmt.Errorf("%w: it is version %q of the format, and this reads version 1", ErrNotBundle, cut(m.Format))
	}
	if m.BundleDigest != "" && digest(files[checksumsFile]) != m.BundleDigest {
		return Bundle{}, ErrDamaged
	}
	listed := map[string]bool{}
	for _, f := range m.Files {
		data, ok := files[f.Path]
		if !ok || digest(data) != f.SHA256 {
			return Bundle{}, fmt.Errorf("%w: %s", ErrDamaged, cut(f.Path))
		}
		listed[f.Path] = true
	}
	for name := range files {
		if listed[name] || name == manifestFile || name == checksumsFile || name == signatureFile {
			continue
		}
		// A file the manifest does not vouch for is not passed over in silence.
		return Bundle{}, fmt.Errorf("%w: %s is not in its manifest", ErrDamaged, cut(name))
	}
	b := Bundle{Format: m.Format, Generator: m.Generator, Items: map[string][]json.RawMessage{}, Capabilities: m.Capabilities, Scopes: m.Scopes}
	b.Created, _ = time.Parse(time.RFC3339, m.CreatedAt)
	for _, f := range m.Files {
		switch at := kindName.FindStringSubmatch(f.Path); {
		case at != nil:
			records, err := lines(files[f.Path])
			if err != nil {
				return Bundle{}, fmt.Errorf("%w: %s: %w", ErrDamaged, cut(f.Path), err)
			}
			b.Items[at[1]] = records
		case f.Path == tombstonesFile:
			records, err := lines(files[f.Path])
			if err != nil {
				return Bundle{}, fmt.Errorf("%w: %s: %w", ErrDamaged, cut(f.Path), err)
			}
			for _, r := range records {
				var t Tombstone
				if err := json.Unmarshal(r, &t); err != nil {
					return Bundle{}, fmt.Errorf("%w: a deletion in it does not read", ErrDamaged)
				}
				b.Gone = append(b.Gone, t)
			}
		case f.Path == logFile || strings.HasPrefix(f.Path, "embeddings/"):
			// The other tool's own log, and vectors of its own model: both
			// are made again here and not carried over.
		}
	}
	return b, nil
}

// cut keeps a name from another's file short enough to say.
func cut(s string) string {
	s = strings.ToValidUTF8(s, "")
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

// Zip writes a bundle's files as one open zip.
func Zip(w io.Writer, files map[string][]byte, when time.Time) error {
	zw := zip.NewWriter(w)
	for _, name := range names(files) {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: Folder + "/" + name, Method: zip.Deflate, Modified: when.UTC()})
		if err != nil {
			return err
		}
		if _, err := f.Write(files[name]); err != nil {
			return err
		}
	}
	return zw.Close()
}

// Unzip reads a zip of a bundle, with the bundle at its top or in its one
// folder. A zip with no manifest is ErrNotBundle. most is the most bytes
// all of it may hold.
func Unzip(zr *zip.Reader, most int64) (map[string][]byte, error) {
	g := newGather(most)
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") || strings.HasPrefix(f.Name, "__MACOSX/") || path.Base(f.Name) == ".DS_Store" {
			continue
		}
		if !f.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: it holds something that is not a plain file", ErrNotBundle)
		}
		r, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrDamaged, cut(f.Name))
		}
		err = g.take(f.Name, r)
		r.Close()
		if err != nil {
			return nil, err
		}
	}
	return g.files()
}

// IsBundle says whether a zip is a bundle, without reading what is in it.
func IsBundle(zr *zip.Reader) bool {
	for _, f := range zr.File {
		if f.Name == manifestFile || strings.Count(f.Name, "/") == 1 && path.Base(f.Name) == manifestFile {
			return true
		}
	}
	return false
}

// Seal writes a bundle's files sealed under a passphrase. rounds is how
// many times the passphrase is worked over, as for a backup.
func Seal(w io.Writer, passphrase string, rounds int, files map[string][]byte, when time.Time) error {
	bw, err := backup.Create(w, passphrase, rounds)
	if err != nil {
		return err
	}
	for _, name := range names(files) {
		if err := bw.File(Folder+"/"+name, int64(len(files[name])), when.UTC(), bytes.NewReader(files[name])); err != nil {
			return err
		}
	}
	return bw.Close()
}

// IsSealed says whether a file starts as a sealed one does.
func IsSealed(b []byte) bool { return bytes.HasPrefix(b, []byte("KSB1")) }

// Unseal opens a sealed file.
func Unseal(r io.Reader, passphrase string, most int64) (map[string][]byte, error) {
	br, err := backup.Open(r, passphrase)
	if err != nil {
		return nil, unsealed(err)
	}
	g := newGather(most)
	for {
		e, err := br.Next()
		if errors.Is(err, io.EOF) {
			return g.files()
		}
		if err != nil {
			return nil, unsealed(err)
		}
		if e.Dir {
			continue
		}
		if !strings.HasPrefix(e.Name, Folder+"/") {
			// A backup of a whole person is sealed the same way.
			return nil, fmt.Errorf("%w: it is another sealed file of Keystone's, such as a backup", ErrNotBundle)
		}
		if err := g.take(e.Name, br); err != nil {
			return nil, err
		}
	}
}

func unsealed(err error) error {
	switch {
	case errors.Is(err, backup.ErrPassphrase):
		return ErrPassphrase
	case errors.Is(err, backup.ErrDamaged):
		return ErrDamaged
	}
	return fmt.Errorf("%w: %w", ErrNotBundle, err)
}

func names(files map[string][]byte) []string {
	out := make([]string, 0, len(files))
	for name := range files {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// gather takes the files of an archive in, within bounds.
type gather struct {
	left int64
	got  map[string][]byte
}

func newGather(most int64) *gather { return &gather{left: most, got: map[string][]byte{}} }

func (g *gather) take(name string, r io.Reader) error {
	if strings.Contains(name, `\`) || !validPath(name) {
		return fmt.Errorf("%w: a file in it has a name that leads elsewhere", ErrNotBundle)
	}
	if len(g.got) >= maxFiles {
		return ErrTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(r, g.left+1))
	if err != nil {
		if e := unsealed(err); !errors.Is(e, ErrNotBundle) {
			return e
		}
		return fmt.Errorf("%w: %s", ErrDamaged, cut(name))
	}
	if g.left -= int64(len(data)); g.left < 0 {
		return ErrTooLarge
	}
	if _, twice := g.got[name]; twice {
		return fmt.Errorf("%w: it holds one file twice", ErrNotBundle)
	}
	g.got[name] = data
	return nil
}

func validPath(name string) bool {
	return name != "" && path.Clean(name) == name && !path.IsAbs(name) && name != ".." && !strings.HasPrefix(name, "../")
}

// files takes the one folder around a bundle off, when there is one.
func (g *gather) files() (map[string][]byte, error) {
	if _, ok := g.got[manifestFile]; ok {
		return g.got, nil
	}
	folder := ""
	for name := range g.got {
		first, _, in := strings.Cut(name, "/")
		if !in || folder != "" && first != folder {
			return nil, ErrNotBundle
		}
		folder = first
	}
	out := make(map[string][]byte, len(g.got))
	for name, data := range g.got {
		out[strings.TrimPrefix(name, folder+"/")] = data
	}
	if _, ok := out[manifestFile]; !ok {
		return nil, ErrNotBundle
	}
	return out, nil
}
