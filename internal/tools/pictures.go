package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"keystone/internal/seam"
)

// Pictures (P7-13). A tool may give the model images beside the text it
// returns, with Input.Show. The registry never writes an image into a
// result: the caller keeps its bytes with the chat (Call.Keep), and the
// result names what was kept. So the stream, the chat record and the audit
// log hold a picture's name and never its bytes.

// Picture is an image a tool returned.
type Picture struct {
	// Data is the image as the tool gave it. What type it is, and whether
	// it is an image at all, is for the caller to find out.
	Data []byte
}

// errNotHere is a picture nobody is there to keep.
var errNotHere = errors.New("here")

// shown returns the blocks that stand for a tool's pictures in its result: an
// image that names what was kept, or a line that says why there is none.
func (c Call) shown(ctx context.Context, pictures []Picture) []seam.Block {
	var out []seam.Block
	for _, p := range pictures {
		b, err := c.keep(ctx, p)
		if err != nil {
			why := ": " + strings.TrimSuffix(err.Error(), ".")
			if errors.Is(err, errNotHere) {
				why = " here"
			}
			b = seam.Block{Type: seam.BlockText, Text: fmt.Sprintf("[An image was returned, and it cannot be shown%s.]", why)}
		}
		out = append(out, b)
	}
	return out
}

func (c Call) keep(ctx context.Context, p Picture) (b seam.Block, err error) {
	if c.Keep == nil {
		return b, errNotHere
	}
	// An image comes from outside and is read to be kept. One that breaks
	// its reader costs the picture and not the server.
	defer func() {
		if recover() != nil {
			err = errors.New("it could not be read")
		}
	}()
	if b, err = c.Keep(ctx, p); err != nil {
		return b, err
	}
	if b.Type != seam.BlockImage || b.Ref == "" || len(b.Data) != 0 {
		return b, errNotHere // it would put the bytes in the record
	}
	return b, nil
}
