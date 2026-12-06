package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// What a driver offers Keystone to sign in with a person's saved values
// (P10-10), beside the Browser interface. No tool's input reaches it: the
// model never types through it, and it types only after a check Keystone
// passes, which reads the tab's address from the browser itself.
type filler interface {
	// Address is the tab's address as the browser holds it, read over the
	// devtools pipe, never from the page's own script.
	Address(ctx context.Context) (string, error)
	// Fill types text into a numbered field, as the last Page numbered it,
	// after check passes the field as it holds the focus and the tab's
	// address read just before. What was in the field is replaced.
	Fill(ctx context.Context, ref int, text string, check func(address string, e guard.Element) error) error
	// Submit sends the form of a numbered field: a click on its form's own
	// button, or Enter in the field when it has none.
	Submit(ctx context.Context, ref int) error
}

// errCannotFill says a driver cannot sign in.
var errCannotFill = errors.New("this browser cannot sign in")

// Address reads the tab's address from the browser's own record of its
// target.
func (b *chromium) Address(ctx context.Context) (string, error) {
	var r struct {
		TargetInfo struct {
			URL string `json:"url"`
		} `json:"targetInfo"`
	}
	if err := b.c.call(ctx, "", "Target.getTargetInfo", map[string]any{"targetId": b.tab}, &r); err != nil {
		return "", err
	}
	return r.TargetInfo.URL, nil
}

// Fill focuses the field, reads it and the tab's address again, checks
// both, selects what the field holds, and types the text over it.
func (b *chromium) Fill(ctx context.Context, ref int, text string, check func(string, guard.Element) error) error {
	before, err := b.Address(ctx)
	if err != nil {
		return err
	}
	var d *described
	expr := describeJS + fmt.Sprintf(`(() => {
  const el = document.querySelector('[data-keystone-ref="%d"]');
  if (!el) return JSON.stringify(null);
  el.scrollIntoView({block: 'center'});
  el.focus();
  const a = document.activeElement;
  if (!a || a.getAttribute('data-keystone-ref') !== '%d') return JSON.stringify(null);
  if (typeof a.select === 'function') a.select();
  return JSON.stringify(ksDescribe(a, %d));
})()`, ref, ref, ref)
	if err := b.eval(ctx, expr, &d); err != nil {
		return err
	}
	if d == nil {
		return ErrNoElement
	}
	now, err := b.Address(ctx)
	if err != nil {
		return err
	}
	if now != before {
		return errors.New("the page moved while Keystone was about to type, so nothing was typed")
	}
	if err := check(now, d.element()); err != nil {
		return err
	}
	if strings.EqualFold(d.Tag, "select") {
		// A list, such as a card's expiry month (decision 1022): the
		// option whose value or words are the text is chosen, a number
		// matching with or without its leading zero, a year by its last two
		// digits, and a month by its name.
		return b.choose(ctx, ref, text)
	}
	if err := b.c.call(ctx, b.session, "Input.insertText", map[string]any{"text": text}, nil); err != nil {
		return err
	}
	b.settle(ctx, 100*time.Millisecond)
	return nil
}

// Submit presses the field's form's own button with a real click, or Enter
// in the field when the form has no button the click can reach.
func (b *chromium) Submit(ctx context.Context, ref int) error {
	var at *struct {
		X, Y   float64
		Button bool
	}
	expr := fmt.Sprintf(`(() => {
  const el = document.querySelector('[data-keystone-ref="%d"]');
  if (!el) return JSON.stringify(null);
  const form = el.form || el.closest('form');
  if (form) form.target = '_self';
  let btn = null;
  if (form) {
    for (const c of form.querySelectorAll('button, input[type=submit], input[type=image]')) {
      const t = (c.getAttribute('type') || 'submit').toLowerCase();
      const r = c.getBoundingClientRect();
      if ((t === 'submit' || t === 'image') && !c.disabled && r.width > 0 && r.height > 0) { btn = c; break; }
    }
  }
  if (btn) {
    btn.scrollIntoView({block: 'center', inline: 'center'});
    const r = btn.getBoundingClientRect();
    const x = r.left + r.width / 2, y = r.top + r.height / 2;
    const top = document.elementFromPoint(x, y);
    if (top && (top === btn || btn.contains(top))) return JSON.stringify({X: x, Y: y, Button: true});
  }
  el.focus();
  return JSON.stringify({X: 0, Y: 0, Button: false});
})()`, ref)
	if err := b.eval(ctx, expr, &at); err != nil {
		return err
	}
	if at == nil {
		return ErrNoElement
	}
	if at.Button {
		for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
			p := map[string]any{"type": kind, "x": at.X, "y": at.Y}
			if kind != "mouseMoved" {
				p["button"], p["clickCount"] = "left", 1
			}
			if err := b.c.call(ctx, b.session, "Input.dispatchMouseEvent", p, nil); err != nil {
				return err
			}
		}
	} else {
		for _, kind := range []string{"keyDown", "keyUp"} {
			p := map[string]any{"type": kind, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
			if kind == "keyDown" {
				p["text"] = "\r"
			}
			if err := b.c.call(ctx, b.session, "Input.dispatchKeyEvent", p, nil); err != nil {
				return err
			}
		}
	}
	b.settle(ctx, 400*time.Millisecond)
	return nil
}

// FakeForm is a stand-in sign-in form of a fake page (P10-10), which
// Keystone fills: a page with a user name field, a password field or a code
// field (its Elements), whose Submit checks what was typed into each. Right,
// the browser gets the cookie Cookie (for Domain, or the page's host) and
// opens Next; wrong, it opens Wrong, or the same page again. What was typed
// is kept in memory only, until the form is sent.
type FakeForm struct {
	Username, Password, Code string
	// Card is the card number a stand-in card form takes (decision 1022).
	Card           string
	Cookie, Domain string
	Next, Wrong    string
}

// Filled are the fills the fake browsers made, as "host: kind of field", in
// order: never the value.
func (f *Fake) Filled() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.filled...)
}

// Address is the fake tab's address.
func (b *fakeBrowser) Address(ctx context.Context) (string, error) {
	addr, _, ok := b.current()
	if !ok {
		return "about:blank", nil
	}
	return addr, nil
}

// Fill types into a fake page's field, after the check.
func (b *fakeBrowser) Fill(ctx context.Context, ref int, text string, check func(string, guard.Element) error) error {
	e, err := b.element(ref)
	if err != nil {
		return err
	}
	addr, _ := b.Address(ctx)
	if err := check(addr, e.Element); err != nil {
		return err
	}
	b.mu.Lock()
	if b.fills == nil {
		b.fills = map[int]string{}
	}
	b.fills[ref] = text
	b.mu.Unlock()
	b.f.mu.Lock()
	b.f.filled = append(b.f.filled, hostOf(addr)+": "+guard.Kind(e.Element))
	b.f.mu.Unlock()
	return nil
}

// Submit sends a fake page's stand-in form, through the policy.
func (b *fakeBrowser) Submit(ctx context.Context, ref int) error {
	addr, p, ok := b.current()
	if !ok || ref < 1 || ref > len(p.Elements) {
		return ErrNoElement
	}
	b.mu.Lock()
	fills := b.fills
	b.fills = nil
	b.mu.Unlock()
	defer clear(fills)
	if p.Form == nil {
		return nil
	}
	right := true
	for i, e := range p.Elements {
		got := fills[i+1]
		switch {
		case isCardNumber(e.Element):
			right = right && got == p.Form.Card
		case guard.PasswordInput(e.Element):
			right = right && got == p.Form.Password
		case guard.CodeInput(e.Element):
			right = right && got == p.Form.Code
		case guard.UsernameInput(e.Element):
			right = right && got == p.Form.Username
		}
	}
	if !b.send(ctx, addr) {
		return nil
	}
	if !right {
		next := p.Form.Wrong
		if next == "" {
			next = addr
		}
		return b.Navigate(ctx, next)
	}
	if p.Form.Cookie != "" {
		domain := p.Form.Domain
		if domain == "" {
			if u, err := url.Parse(addr); err == nil {
				domain = u.Hostname()
			}
		}
		b.mu.Lock()
		b.setCookie(Cookie{Name: p.Form.Cookie, Value: "fakesession" + fmt.Sprintf("%x", time.Now().UnixNano()), Domain: domain, Path: "/", HTTPOnly: true})
		b.mu.Unlock()
	}
	if p.Form.Next != "" {
		return b.Navigate(ctx, p.Form.Next)
	}
	return nil
}

// choose picks the option of a list that matches text and tells the page,
// as a person's choice would.
func (b *chromium) choose(ctx context.Context, ref int, text string) error {
	want, _ := json.Marshal(text)
	var ok bool
	expr := fmt.Sprintf(`(() => {
  const el = document.querySelector('[data-keystone-ref="%d"]');
  if (!el || el.tagName.toLowerCase() !== 'select') return JSON.stringify(false);
  const want = %s;
  const months = ['jan','feb','mar','apr','may','jun','jul','aug','sep','oct','nov','dec'];
  const num = /^[0-9]+$/.test(want) ? parseInt(want, 10) : NaN;
  const fits = (s) => {
    s = (s || '').trim();
    if (s === want) return true;
    if (!isNaN(num) && /^[0-9]+$/.test(s)) {
      const v = parseInt(s, 10);
      return v === num || (num >= 2000 && v === num %% 100);
    }
    if (!isNaN(num) && num >= 1 && num <= 12) {
      const t = s.toLowerCase();
      return t.startsWith(months[num - 1]) || t.startsWith(String(num).padStart(2, '0') + ' ') || t.startsWith(num + ' ');
    }
    return false;
  };
  for (const o of el.options) {
    if (!o.disabled && (fits(o.value) || fits(o.text))) {
      el.value = o.value;
      el.dispatchEvent(new Event('input', {bubbles: true}));
      el.dispatchEvent(new Event('change', {bubbles: true}));
      return JSON.stringify(true);
    }
  }
  return JSON.stringify(false);
})()`, ref, want)
	if err := b.eval(ctx, expr, &ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("the list has no option for that value, so nothing was chosen")
	}
	b.settle(ctx, 100*time.Millisecond)
	return nil
}
