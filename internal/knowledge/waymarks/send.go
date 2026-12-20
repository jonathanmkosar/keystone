package waymarks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"

	"keystone/internal/knowledge"
	"keystone/internal/tenant"
)

// Sending a whole text to Waymarks as a source (P12-01, decision 1072).
// AddSource takes facts, and writes them as a list. A page a person kept in
// another store is not a list of facts: it goes across as it is written,
// one source for each, so Waymarks keeps it unchanged and its jobs can cite
// it. This is what the way across from the built-in store uses
// (internal/knowledge/crossing).
//
// It is not part of knowledge.Store: no other store takes a text this way,
// and nothing but the crossing sends one.

// Document is one text to send as a source.
type Document struct {
	// Space is where it goes. A space Waymarks does not hold yet is made
	// by Waymarks, as a normal one.
	Space string
	// Name is the source's name, such as garden/beds.md.
	Name string
	// Origin says where it came from, and Dated when it is from, as
	// 2026-12-20, or empty.
	Origin string
	Dated  string
	// Text is the source, whole, as Markdown.
	Text string
	// Replaces is the id of a source this one corrects, or empty. Waymarks
	// keeps both and marks the old one as replaced. It must be in the same
	// space and not replaced already.
	Replaces string
}

// Intake sends documents to one tenant's Waymarks, under the intake token.
// It reads which spaces are sensitive under the reader, because the intake
// token reads nothing.
type Intake struct{ s *store }

// OpenIntake opens a tenant's Waymarks for sending. It needs what the
// store needs, and the intake token as well.
func OpenIntake(ctx context.Context, t *tenant.Store) (*Intake, error) {
	opened, err := open(ctx, t)
	if err != nil {
		return nil, err
	}
	s := opened.(*store)
	if s.intake == "" {
		_ = s.Close()
		return nil, notSetUp("the tenant has no secret named %s, the token Keystone adds sources with", SecretIntake)
	}
	return &Intake{s: s}, nil
}

// Address is the instance's address, as Keystone calls it.
func (i *Intake) Address() string { return i.s.base }

// Close lets go of the connections.
func (i *Intake) Close() error { return i.s.Close() }

// Spaces returns the label of every space the reader can read. A sensitive
// space the reader's grant does not name is not among them.
func (i *Intake) Spaces(ctx context.Context) (map[string]knowledge.Label, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return i.s.labels(ctx, i.s.reader)
}

// Send adds one document as a source and returns Waymarks' id for it and
// the label of the space it went to, as Waymarks marked its answer.
func (i *Intake) Send(ctx context.Context, d Document) (id string, label knowledge.Label, err error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	switch {
	case strings.TrimSpace(d.Space) == "":
		return "", "", fmt.Errorf("%w: a source needs a space", knowledge.ErrInvalid)
	case strings.TrimSpace(d.Name) == "":
		return "", "", fmt.Errorf("%w: a source needs a name", knowledge.ErrInvalid)
	case strings.TrimSpace(d.Text) == "":
		return "", "", fmt.Errorf("%w: a source needs its text", knowledge.ErrInvalid)
	}
	replaces := ""
	if d.Replaces != "" {
		n, ok := numberOf(d.Replaces)
		if !ok {
			return "", "", fmt.Errorf("%w: %q is not a source's id", knowledge.ErrInvalid, d.Replaces)
		}
		replaces = idOf(n)
	}
	row, r, err := i.s.postSource(ctx, [][2]string{
		{"space", d.Space}, {"name", d.Name}, {"media_type", factsMediaType},
		{"origin", d.Origin}, {"dated", d.Dated}, {"text", d.Text}, {"replaces", replaces},
	}, "page.md", d.Text)
	if err != nil {
		// A source to replace that is gone, erased or already replaced is
		// the caller's to send again without it.
		var refused *refusal
		if replaces != "" && errors.As(err, &refused) && (refused.status == http.StatusNotFound || refused.status == http.StatusGone) {
			return "", "", fmt.Errorf("%w: %s", knowledge.ErrNotFound, refused.message)
		}
		return "", "", settle(err, false)
	}
	return idOf(row.ID), labelOf(r.sensitive), nil
}

// postSource sends one source: the fields first and the file last, as
// Waymarks reads them. A field with no value is left out.
func (s *store) postSource(ctx context.Context, fields [][2]string, fileName, contents string) (sourceRow, reply, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, field := range fields {
		if field[1] == "" {
			continue
		}
		if err := form.WriteField(field[0], field[1]); err != nil {
			return sourceRow{}, reply{}, fmt.Errorf("%w: %v", knowledge.ErrInvalid, err)
		}
	}
	file, err := form.CreateFormFile("file", fileName)
	if err == nil {
		_, err = file.Write([]byte(contents))
	}
	if err == nil {
		err = form.Close()
	}
	if err != nil {
		return sourceRow{}, reply{}, fmt.Errorf("%w: %v", knowledge.ErrInvalid, err)
	}
	var row sourceRow
	r, err := s.into(ctx, request{token: s.intake, method: http.MethodPost, path: "/v1/sources",
		body: body.Bytes(), contentType: form.FormDataContentType()}, &row)
	if err != nil {
		return sourceRow{}, reply{}, err
	}
	if row.ID < 1 {
		return sourceRow{}, reply{}, unavailable("answered a new source with no id")
	}
	return row, r, nil
}
