package connectors

import (
	"encoding/base64"
	"fmt"
	"slices"

	"keystone/internal/mcp"
	"keystone/internal/tools"
)

// showImages gives the images of a result to show, at most MaxImages of them
// (P7-13), and returns the result with a line of text where each one was, and
// how many were given. Nothing is believed of an image here: what the server
// calls it is not passed on, and whoever keeps it finds out what it is.
func (o Options) showImages(r mcp.CallResult, redact func(string) string, show func(tools.Picture)) (mcp.CallResult, int) {
	if show == nil || o.MaxImages < 1 {
		return r, 0 // ResultText names them
	}
	r.Content = slices.Clone(r.Content)
	shown := 0
	for i, c := range r.Content {
		if c.Type != "image" {
			continue
		}
		said := ""
		data, err := base64.StdEncoding.DecodeString(c.Data)
		switch {
		case err != nil || len(data) == 0:
			said = "[An image was returned that could not be read.]"
		case redact(string(data)) != string(data):
			// The bytes cannot have it taken out of them as words can.
			said = "[An image was returned that holds the connector's token, so it is left out.]"
		case shown >= o.MaxImages:
			said = fmt.Sprintf("[Another image was returned. Keystone shows at most %d of one result.]", o.MaxImages)
		default:
			shown++
			show(tools.Picture{Data: data})
			said = fmt.Sprintf("[Image %d, after these words.]", shown)
		}
		r.Content[i] = mcp.Content{Type: "text", Text: said}
	}
	return r, shown
}
