package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// InputEvent is one of the person's own clicks, scrolls or keys on the
// sign-in view's screenshot (P10-09), sent to the page over the devtools
// pipe. The model never makes one: no tool takes an InputEvent, and only
// the sign-in view's route hands them to the browser. What a person types
// is never written anywhere: not to a log, an audit entry, a model call or
// a file, and not its length.
type InputEvent struct {
	// Type is "click", "wheel" or "key".
	Type string `json:"type"`
	// X and Y are where on the screenshot, in its pixels: a click's, or
	// where a wheel turns.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// DX and DY are how far a wheel turns, in pixels.
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
	// Key is a key's name as a page reads it: "Enter", "Backspace", or the
	// character typed. Code is the key's place on the keyboard, "KeyA".
	Key  string `json:"key"`
	Code string `json:"code"`
	// The keys held down with it.
	Shift bool `json:"shift"`
	Ctrl  bool `json:"ctrl"`
	Alt   bool `json:"alt"`
	Meta  bool `json:"meta"`
}

// maxEvents is the most events one poll of the sign-in view carries, and
// maxKey the most characters of a key's name: bounds of the event's shape.
const (
	maxEvents = 256
	maxKey    = 32
)

// namedKeys are the keys with a name a page reads, with the code Windows
// gives them, which the browser needs to act on them, and the text the key
// types, if any.
var namedKeys = map[string]struct {
	vk   int
	text string
}{
	"Enter": {13, "\r"}, "Backspace": {8, ""}, "Tab": {9, ""}, "Escape": {27, ""}, "Delete": {46, ""},
	"ArrowLeft": {37, ""}, "ArrowUp": {38, ""}, "ArrowRight": {39, ""}, "ArrowDown": {40, ""},
	"Home": {36, ""}, "End": {35, ""}, "PageUp": {33, ""}, "PageDown": {34, ""},
}

// checkEvent says whether an event is one the view sends: a known type,
// inside the window, and a key of a known name or one character. Its error
// never quotes the key.
func checkEvent(ev InputEvent, width, height int) error {
	switch ev.Type {
	case "click", "wheel":
		if ev.X < 0 || ev.Y < 0 || ev.X > float64(width) || ev.Y > float64(height) {
			return errors.New("a click or a scroll is outside the browser's window")
		}
		if ev.DX < -10000 || ev.DX > 10000 || ev.DY < -10000 || ev.DY > 10000 {
			return errors.New("a scroll is further than the view sends")
		}
		return nil
	case "key":
		if len(ev.Key) > maxKey || len(ev.Code) > maxKey || !utf8.ValidString(ev.Key) {
			return errors.New("a key is not one the view sends")
		}
		if _, named := namedKeys[ev.Key]; !named && utf8.RuneCountInString(ev.Key) != 1 {
			return errors.New("a key is not one the view sends")
		}
		return nil
	}
	return fmt.Errorf("an event of the kind %q is not one the view sends", clip(ev.Type, 20))
}

func modifiers(ev InputEvent) int {
	m := 0
	if ev.Alt {
		m |= 1
	}
	if ev.Ctrl {
		m |= 2
	}
	if ev.Meta {
		m |= 4
	}
	if ev.Shift {
		m |= 8
	}
	return m
}

// Input sends one of the person's events to the tab, as the devtools
// pipe's input events.
func (b *chromium) Input(ctx context.Context, ev InputEvent) error {
	switch ev.Type {
	case "click":
		for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
			p := map[string]any{"type": kind, "x": ev.X, "y": ev.Y, "modifiers": modifiers(ev)}
			if kind != "mouseMoved" {
				p["button"], p["clickCount"] = "left", 1
			}
			if err := b.c.call(ctx, b.session, "Input.dispatchMouseEvent", p, nil); err != nil {
				return err
			}
		}
		return nil
	case "wheel":
		return b.c.call(ctx, b.session, "Input.dispatchMouseEvent", map[string]any{"type": "mouseWheel", "x": ev.X, "y": ev.Y, "deltaX": ev.DX, "deltaY": ev.DY}, nil)
	case "key":
		mod := modifiers(ev)
		down := map[string]any{"key": ev.Key, "code": ev.Code, "modifiers": mod}
		if k, named := namedKeys[ev.Key]; named {
			down["windowsVirtualKeyCode"] = k.vk
			if k.text != "" {
				down["type"], down["text"] = "keyDown", k.text
			} else {
				down["type"] = "rawKeyDown"
			}
		} else if ev.Ctrl || ev.Meta || ev.Alt {
			// A shortcut types nothing.
			down["type"] = "rawKeyDown"
			if r, _ := utf8.DecodeRuneInString(strings.ToUpper(ev.Key)); r < 128 {
				down["windowsVirtualKeyCode"] = int(r)
			}
		} else {
			down["type"], down["text"], down["unmodifiedText"] = "keyDown", ev.Key, ev.Key
		}
		if err := b.c.call(ctx, b.session, "Input.dispatchKeyEvent", down, nil); err != nil {
			return err
		}
		up := map[string]any{"type": "keyUp", "key": ev.Key, "code": ev.Code, "modifiers": mod}
		if vk, ok := down["windowsVirtualKeyCode"]; ok {
			up["windowsVirtualKeyCode"] = vk
		}
		return b.c.call(ctx, b.session, "Input.dispatchKeyEvent", up, nil)
	}
	return errors.New("the event is not one the view sends")
}

// AllCookies are every cookie the profile holds, with their values.
func (b *chromium) AllCookies(ctx context.Context) ([]Cookie, error) {
	var r struct {
		Cookies []struct {
			Name     string  `json:"name"`
			Value    string  `json:"value"`
			Domain   string  `json:"domain"`
			Path     string  `json:"path"`
			Expires  float64 `json:"expires"`
			HTTPOnly bool    `json:"httpOnly"`
			Secure   bool    `json:"secure"`
			Session  bool    `json:"session"`
			SameSite string  `json:"sameSite"`
		} `json:"cookies"`
	}
	if err := b.c.call(ctx, "", "Storage.getCookies", nil, &r); err != nil {
		return nil, err
	}
	out := make([]Cookie, 0, len(r.Cookies))
	for _, c := range r.Cookies {
		exp := c.Expires
		if c.Session {
			exp = 0
		}
		out = append(out, Cookie{Name: c.Name, Value: c.Value, Domain: c.Domain, Path: c.Path, Expires: exp, Secure: c.Secure, HTTPOnly: c.HTTPOnly, SameSite: c.SameSite})
	}
	return out, nil
}

// SetCookies sets cookies in the profile. A cookie whose domain has no
// leading dot is set for its host alone, as the site set it.
func (b *chromium) SetCookies(ctx context.Context, cookies []Cookie) error {
	if len(cookies) == 0 {
		return nil
	}
	params := make([]map[string]any, 0, len(cookies))
	for _, c := range cookies {
		path := c.Path
		if path == "" {
			path = "/"
		}
		p := map[string]any{"name": c.Name, "value": c.Value, "path": path, "secure": c.Secure, "httpOnly": c.HTTPOnly}
		if strings.HasPrefix(c.Domain, ".") {
			p["domain"] = c.Domain
		} else {
			scheme := "http"
			if c.Secure {
				scheme = "https"
			}
			p["url"] = scheme + "://" + c.Domain + path
		}
		if c.Expires > 0 {
			p["expires"] = c.Expires
		}
		if c.SameSite != "" {
			p["sameSite"] = c.SameSite
		}
		params = append(params, p)
	}
	return b.c.call(ctx, "", "Storage.setCookies", map[string]any{"cookies": params}, nil)
}
