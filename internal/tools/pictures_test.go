package tools

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"keystone/internal/seam"
)

const keptRef = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// shows is a tool that gives a model two pictures beside its words.
func shows(pictures ...string) Tool {
	t := echo("look", true, nil)
	t.Run = func(_ context.Context, in Input) (string, error) {
		for _, p := range pictures {
			in.Show(Picture{Data: []byte(p)})
		}
		return MarkOutside("two pictures"), nil
	}
	return t
}

// A picture a tool gives is kept by the caller, and the result names it: no
// byte of it is in the block, and none is in the audit log.
func TestAPictureIsNamedInTheResultAndNeverHeldInIt(t *testing.T) {
	s := newStore(t)
	reg := New()
	if err := reg.Add(shows("invented bytes one", "invented bytes two")); err != nil {
		t.Fatal(err)
	}
	var kept []string
	res := reg.Run(context.Background(), Call{Store: s, RequestID: "r1", Actor: "test", ID: "c1", Name: "look",
		Keep: func(_ context.Context, p Picture) (seam.Block, error) {
			kept = append(kept, string(p.Data))
			return seam.Block{Type: seam.BlockImage, MediaType: "image/png", Ref: keptRef}, nil
		}})
	if res.Status != StatusOK || strings.Join(kept, ", ") != "invented bytes one, invented bytes two" {
		t.Fatalf("%+v; kept %q", res, kept)
	}
	c := res.Block.Content
	if len(c) != 3 || c[0].Type != seam.BlockText || c[1].Type != seam.BlockImage || c[1].Ref != keptRef || c[2].Type != seam.BlockImage {
		t.Fatalf("the result is %+v, want the words and then the two pictures", c)
	}
	if err := seam.ValidateBlock(res.Block); err != nil {
		t.Errorf("not a block a provider takes: %v", err)
	}
	if !IsOutside(res.Block) {
		t.Error("the result lost its outside mark")
	}
	for _, e := range entries(t, s, "r1") {
		for _, b := range []string{"invented bytes", base64.StdEncoding.EncodeToString([]byte("invented bytes one"))} {
			if strings.Contains(e.Sent+e.Received, b) {
				t.Error("a picture's bytes are in the audit log")
			}
		}
	}
}

// A picture that cannot be kept is said to be missing, and the tool's words
// stand. So is one the caller hands back with its bytes, which would put
// them in the audit log.
func TestAPictureThatIsNotKeptIsSaid(t *testing.T) {
	for name, c := range map[string]struct {
		keep func(context.Context, Picture) (seam.Block, error)
		want string
	}{
		"nobody keeps it": {nil, "cannot be shown here"},
		"it is refused": {func(context.Context, Picture) (seam.Block, error) {
			return seam.Block{}, errors.New("it is not a picture Keystone can read")
		}, "it is not a picture Keystone can read"},
		"it is given back with its bytes": {func(_ context.Context, p Picture) (seam.Block, error) {
			return seam.Block{Type: seam.BlockImage, MediaType: "image/png", Data: p.Data}, nil
		}, "cannot be shown here"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			reg := New()
			if err := reg.Add(shows("invented bytes")); err != nil {
				t.Fatal(err)
			}
			res := reg.Run(context.Background(), Call{Store: s, RequestID: "r1", Actor: "test", ID: "c1", Name: "look", Keep: c.keep})
			if res.Status != StatusOK || !strings.Contains(text(res.Block), "two pictures") || !strings.Contains(text(res.Block), c.want) {
				t.Errorf("%+v", res)
			}
			for _, b := range res.Block.Content {
				if b.Type != seam.BlockText {
					t.Errorf("the result holds a %s block", b.Type)
				}
			}
		})
	}
}

// A tool that fails, or runs past its time, gives no picture.
func TestAToolThatFailsShowsNothing(t *testing.T) {
	s := newStore(t)
	late := make(chan struct{})
	ended := make(chan struct{})
	reg := New()
	bad := echo("bad", true, nil)
	bad.Run = func(_ context.Context, in Input) (string, error) {
		in.Show(Picture{Data: []byte("x")})
		return "", errors.New("it broke")
	}
	slow := echo("slow", true, nil)
	slow.Run = func(_ context.Context, in Input) (string, error) {
		defer close(ended)
		<-late
		in.Show(Picture{Data: []byte("x")})
		return "late", nil
	}
	for _, tool := range []Tool{bad, slow} {
		if err := reg.Add(tool); err != nil {
			t.Fatal(err)
		}
	}
	keep := func(context.Context, Picture) (seam.Block, error) {
		t.Error("a picture was kept")
		return seam.Block{}, nil
	}
	if res := reg.Run(context.Background(), Call{Store: s, RequestID: "r1", Actor: "test", ID: "c1", Name: "bad", Keep: keep}); !res.Ran || res.Status != StatusError || len(res.Block.Content) != 1 {
		t.Errorf("%+v", res)
	}
	if res := reg.Run(context.Background(), Call{Store: s, RequestID: "r2", Actor: "test", ID: "c2", Name: "slow", Keep: keep, Timeout: 10 * time.Millisecond}); !res.Ran || res.Status != StatusError {
		t.Fatalf("%+v", res) // it did not run, so there is nothing to wait for
	}
	close(late)
	<-ended
}
