package turn

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"keystone/internal/adapters"
	"keystone/internal/audit"
	"keystone/internal/connectors"
	"keystone/internal/mcp"
	"keystone/internal/mcp/mcptest"
	"keystone/internal/models"
	"keystone/internal/seam"
	"keystone/internal/tenant"
	"keystone/internal/tenantsettings"
	"keystone/internal/tools"
	"keystone/internal/uploads"
	"keystone/settings"
)

// The pictures of connectors (P7-13): the item's proof, on the real routes
// with the test MCP server over HTTP and invented pictures.

// photographer asks for the connector's photo when the person does, and otherwise
// answers. It keeps every request it is sent.
type photographer struct{ sightEar }

func (l photographer) Stream(ctx context.Context, req seam.Request, emit func(seam.Event) error) error {
	newest := req.Messages[len(req.Messages)-1]
	if !strings.Contains(seam.Text(newest), "Show me the photo") {
		return l.sightEar.Stream(ctx, req, emit)
	}
	l.e.mu.Lock()
	l.e.sent[l.name] = append(l.e.sent[l.name], req)
	l.e.mu.Unlock()
	events, err := seam.Events(seam.Response{Model: req.Model, StopReason: seam.StopToolCall,
		Message: seam.Message{Role: seam.RoleAssistant, Blocks: []seam.Block{{Type: seam.BlockToolCall, ID: "call_photo", Name: "notes_photo", Input: json.RawMessage(`{}`)}}}})
	if err != nil {
		return err
	}
	for _, e := range events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

// photoRig serves the ordinary person, with a connector whose photo tool
// returns data, and the two models: one that sees and one that does not.
func photoRig(t *testing.T, data []byte) (*rig, *served, *sightEars) {
	t.Helper()
	g := newRig(t)
	ears := &sightEars{sent: map[string][]seam.Request{}}
	g.extra = adapters.Set{models.AdapterChatCompletions: func(m models.Model, _ string) (seam.Provider, error) {
		return photographer{sightEar{ears, m.Name}}, nil
	}}
	g.addModels(blindModel, sightModel)
	g.set(tenantsettings.Person, KeyTitleAuto, "false")
	g.set(tenantsettings.Person, KeyFallbackModels, "")

	notes, yes := mcptest.Notes(), true
	notes.Tools = append(notes.Tools, mcptest.Tool{
		Def: mcp.Tool{Name: "photo", Description: "Gives the invented photo.", InputSchema: json.RawMessage(`{"type":"object","properties":{}}`), Annotations: &mcp.Annotations{ReadOnlyHint: &yes}},
		Run: func(mcptest.Call) (mcp.CallResult, *mcp.RPCError) {
			return mcp.CallResult{Content: []mcp.Content{{Type: "text", Text: "The harbour photo."}, {Type: "image", MimeType: "image/png", Data: base64.StdEncoding.EncodeToString(data)}}}, nil
		},
	})
	srv := httptest.NewServer(notes)
	t.Cleanup(srv.Close)
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		if _, err := connectors.Add(context.Background(), s, connectors.Connector{Name: "notes", Label: "Notes", Transport: connectors.TransportHTTP, URL: srv.URL + "/mcp", Local: true, Enabled: true, Outside: true}, connectors.ByPerson, 20); err != nil {
			t.Fatal(err)
		}
	})
	reg, err := settings.Registry()
	if err != nil {
		t.Fatal(err)
	}
	o, err := connectors.ReadOptions(func(key string) (string, bool) {
		s, ok := settings.Lookup(reg, key)
		return s.Default, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	pool := connectors.NewPool(o, t.Logf)
	t.Cleanup(pool.Close)
	g.connectors = pool
	return g, g.serveTools(nil, tools.New(), nil), ears
}

// shownIn is the images in the tool results of a request.
func shownIn(req seam.Request) []seam.Block {
	var out []seam.Block
	for _, m := range req.Messages {
		for _, b := range m.Blocks {
			for _, c := range b.Content {
				if c.Type == seam.BlockImage {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// A picture a connector returns reaches the model that sees, in the turn
// that asked for it and in the next, though a model that cannot see stands
// behind it. The chat, the stream and the record of the call name the
// picture and do not hold it.
func TestAConnectorsPictureReachesTheModel(t *testing.T) {
	photo := testPicture(t, color.RGBA{12, 90, 160, 255})
	g, sv, ears := photoRig(t, photo)
	g.set(tenantsettings.Person, KeyFallbackModels, blindModel.Name)
	chatID := sv.newChat(g.ordinary.ID)
	events, _, requestID := sendBlocks(t, sv, chatID, sightModel.Name, asked("Show me the photo."))
	if end := last(t, events); end.Status != StatusDone || end.Model != sightModel.Name {
		t.Fatalf("the turn ended as %+v", end)
	}
	heard := ears.of(sightModel.Name)
	if len(heard) != 2 || len(shownIn(heard[0])) != 0 {
		t.Fatalf("the model was called %d times", len(heard))
	}
	got := shownIn(heard[1])
	if len(got) != 1 || !bytes.Equal(got[0].Data, photo) || got[0].MediaType != "image/png" {
		t.Fatalf("after the tool ran, the model was given %d pictures", len(got))
	}

	r := results(t, events)["call_photo"]
	if r.IsError || len(r.Content) != 2 || r.Content[1].Type != seam.BlockImage || r.Content[1].Ref == "" || len(r.Content[1].Data) != 0 {
		t.Fatalf("the stream gave %+v", r)
	}
	if !tools.IsOutside(seam.Block{Type: seam.BlockToolResult, Content: r.Content}) {
		t.Error("the result is not marked as outside content")
	}
	var reply ChatReply
	sv.call(g.ordinary.ID, "GET", "chats/"+chatID, "", http.StatusOK, &reply)
	raw, _ := json.Marshal(reply)
	bare := base64.StdEncoding.EncodeToString(photo)
	if !strings.Contains(string(raw), r.Content[1].Ref) || strings.Contains(string(raw), bare) {
		t.Error("the chat does not name the picture, or holds its bytes")
	}
	g.with(g.ordinary.ID, func(s *tenant.Store) {
		up, err := uploads.Get(context.Background(), s, chatID, r.Content[1].Ref)
		if err != nil || up.Kind != uploads.KindImage || !up.InUse {
			t.Errorf("the picture is kept as %+v, %v", up, err)
		}
		entries, err := audit.List(context.Background(), s, audit.Filter{Kind: audit.KindTool, RequestID: requestID})
		if err != nil || len(entries) == 0 {
			t.Fatalf("%d records of the call, %v", len(entries), err)
		}
		for _, e := range entries {
			if strings.Contains(e.Sent+e.Received, bare) {
				t.Error("the record of the call holds the picture's bytes")
			}
		}
	})

	sendBlocks(t, sv, chatID, "", asked("What colour was it?"))
	heard = ears.of(sightModel.Name)
	if len(heard) != 3 || len(shownIn(heard[2])) != 1 {
		t.Errorf("the next message was sent without the picture: %d calls", len(heard))
	}
	if n := len(ears.of(blindModel.Name)); n != 0 {
		t.Errorf("the model that cannot see was called %d times", n)
	}
}

// A model that cannot see is told that there was a picture, and never
// given it.
func TestAConnectorsPictureIsWithheldFromAModelThatCannotSee(t *testing.T) {
	g, sv, ears := photoRig(t, testPicture(t, color.RGBA{12, 90, 160, 255}))
	chatID := sv.newChat(g.ordinary.ID)
	events, _, _ := sendBlocks(t, sv, chatID, blindModel.Name, asked("Show me the photo."))
	if end := last(t, events); end.Status != StatusDone {
		t.Fatalf("the turn ended as %+v", end)
	}
	heard := ears.of(blindModel.Name)
	if len(heard) != 2 || seam.Images(heard[1]) != 0 {
		t.Fatalf("%d calls, the last with %d pictures", len(heard), imagesOf(heard))
	}
	sent, _ := json.Marshal(heard[1])
	if !strings.Contains(string(sent), "The harbour photo.") || !strings.Contains(string(sent), "A tool returned an image here") || strings.Contains(string(sent), "The person attached") {
		t.Errorf("the model was told: %s", sent)
	}
}

// What is not a picture Keystone can read is not kept: sent on, it would be
// refused by the model's provider now and in every later message of the
// chat.
func TestABrokenPictureIsNotKept(t *testing.T) {
	whole := testPicture(t, color.RGBA{12, 90, 160, 255})
	for name, data := range map[string][]byte{
		"cut short":     whole[:len(whole)-20],
		"not a picture": []byte("%PDF-1.4 an invented document"),
		"words":         []byte("only invented words"),
	} {
		t.Run(name, func(t *testing.T) {
			g, sv, ears := photoRig(t, data)
			chatID := sv.newChat(g.ordinary.ID)
			events, _, _ := sendBlocks(t, sv, chatID, sightModel.Name, asked("Show me the photo."))
			if end := last(t, events); end.Status != StatusDone {
				t.Fatalf("the turn ended as %+v", end)
			}
			r := results(t, events)["call_photo"]
			if r.IsError || !strings.Contains(said(r), "The harbour photo.") || !strings.Contains(said(r), "An image was returned, and it cannot be shown") {
				t.Errorf("the result is %+v", r)
			}
			if heard := ears.of(sightModel.Name); len(heard) != 2 || imagesOf(heard) != 0 {
				t.Errorf("%d calls, the last with %d pictures", len(heard), imagesOf(heard))
			}
			g.with(g.ordinary.ID, func(s *tenant.Store) {
				if list, err := uploads.List(context.Background(), s, chatID); err != nil || len(list) != 0 {
					t.Errorf("%d files kept, %v", len(list), err)
				}
			})
		})
	}
}
