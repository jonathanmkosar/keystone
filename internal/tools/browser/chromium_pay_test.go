package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// Paying with a saved card against the real browser (decision 1022): a
// stand-in checkout served on this machine as aquarium.localhost, with a
// card number field, lists for the expiry month and year, a security code
// field and a name on card, and the total in its words. Where no browser
// is installed the test skips, saying so, and pay_test.go proves the same
// with the fake. The card is the published test number.

type checkout struct {
	mu   sync.Mutex
	sent []url.Values
}

func (h *checkout) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if strings.Split(r.Host, ":")[0] != "aquarium.localhost" {
		http.NotFound(w, r)
		return
	}
	switch {
	case r.URL.Path == "/checkout":
		var months, years strings.Builder
		for m := 1; m <= 12; m++ {
			fmt.Fprintf(&months, `<option value="%d">%02d - %s</option>`, m, m, time.Month(m).String()[:3])
		}
		for y := 2026; y <= 2045; y++ {
			fmt.Fprintf(&years, `<option value="%d">%d</option>`, y, y)
		}
		fmt.Fprintf(w, `<!doctype html><title>Checkout</title><p>3 adult tickets. Order fee $5.00. Total $135.86</p>
<form method="post" action="/pay" style="margin:40px">
<p><label>Card number <input name="cardnumber" autocomplete="cc-number" inputmode="numeric" style="width:300px;height:40px"></label></p>
<p><label>Expiry month <select name="exp_month"><option value="">Month</option>%s</select></label>
<label>Expiry year <select name="exp_year"><option value="">Year</option>%s</select></label></p>
<p><label>Security code <input type="tel" name="cvc" style="width:100px;height:40px"></label></p>
<p><label>Name on card <input name="ccname" autocomplete="cc-name" style="width:300px;height:40px"></label></p>
<p><button style="width:200px;height:40px">Pay $135.86</button></p></form>`, months.String(), years.String())
	case r.URL.Path == "/pay" && r.Method == http.MethodPost:
		r.ParseForm()
		h.mu.Lock()
		h.sent = append(h.sent, r.PostForm)
		h.mu.Unlock()
		fmt.Fprint(w, `<!doctype html><title>Thank you</title><p>Your order is confirmed.</p>`)
	default:
		http.NotFound(w, r)
	}
}

func TestARealBrowserPaysWithASavedCardOnTheSitesOwnForm(t *testing.T) {
	program, err := FindProgram("")
	if errors.Is(err, ErrNoBrowser) {
		t.Skip("no Chromium-family browser is installed on this machine, so the real browser is not driven here; pay_test.go proves the rules with the fake driver")
	}
	if err != nil {
		t.Fatal(err)
	}
	h := &checkout{}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	g := newRig(t, func(o *Options) {
		o.Driver = nil // the real browser
		o.HostAllowed = func(_ context.Context, host string) error {
			if host == "aquarium.localhost" {
				return nil
			}
			return errors.New(host + " is not the stand-in site")
		}
		o.PageTimeout = 15 * time.Second
	})
	t.Logf("driving %s", program)
	saveTestCard(t, g, "")
	if _, err := g.direct(OpenName, `{"url":"http://aquarium.localhost:`+u.Port()+`/checkout"}`); err != nil {
		t.Fatalf("the checkout did not open: %v", err)
	}
	out, err := g.pay(`{"site":"aquarium.localhost","total":"$135.86","what":"3 adult tickets"}`)
	if err != nil {
		t.Fatalf("the payment gave %v", err)
	}
	if !strings.Contains(out, "“Thank you”") {
		t.Errorf("the result says %q", out)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.sent) != 1 {
		t.Fatalf("the checkout was sent %d forms", len(h.sent))
	}
	got := h.sent[0]
	if got.Get("cardnumber") != testCardNumber || got.Get("exp_month") != "3" || got.Get("exp_year") != "2039" || got.Get("cvc") != testCVC || got.Get("ccname") != "Ada Harbour" {
		t.Errorf("the form was sent month %q, year %q, name %q, the number right %v, the code right %v",
			got.Get("exp_month"), got.Get("exp_year"), got.Get("ccname"), got.Get("cardnumber") == testCardNumber, got.Get("cvc") == testCVC)
	}
	heldNowhere(t, g, testCardNumber, out)
}
