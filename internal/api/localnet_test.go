package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTheHomeNetworkAddressServesNoAdminRouteAndNoSetup(t *testing.T) {
	f := newFixture(t)
	local := LocalNetwork(f.h)
	for _, c := range []struct{ method, path string }{
		{"POST", AdminPrefix + "session"},
		{"GET", AdminPrefix + "people"},
		{"GET", strings.TrimSuffix(AdminPrefix, "/")},
		{"POST", Prefix + "setup"},
	} {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, strings.NewReader("{}")))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "not_on_this_address") {
			t.Errorf("%s %s on the home network address: status %d, %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	// A person's own routes are served there: the list of people answers.
	rec := httptest.NewRecorder()
	local.ServeHTTP(rec, httptest.NewRequest("GET", Prefix+"signin/people", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("the people list on the home network address: status %d", rec.Code)
	}
	// And the same admin path on the first address is not refused this way.
	rec = f.do("POST", Prefix+"setup", "", "{}")
	if strings.Contains(rec.Body.String(), "not_on_this_address") {
		t.Errorf("the first address refused setup as the home network's: %s", rec.Body.String())
	}
}

func TestACookieOnTheHomeNetworkAddressIsNotMarkedForHTTPS(t *testing.T) {
	secureOf := func(r *http.Request, secure bool) bool {
		rec := httptest.NewRecorder()
		SetSessionCookie(rec, r, "kss_x", time.Now().Add(time.Hour), secure)
		return rec.Result().Cookies()[0].Secure
	}
	plain := httptest.NewRequest("GET", "/", nil)
	local := plain.WithContext(WithLocalNetwork(plain.Context()))
	if !secureOf(plain, true) {
		t.Error("with the setting on, the first address's cookie is not marked for HTTPS")
	}
	if secureOf(plain, false) {
		t.Error("with the setting off, a plain request's cookie is marked for HTTPS")
	}
	if secureOf(local, true) {
		t.Error("the home network address's cookie is marked for HTTPS, so its browser would not send it back")
	}
	rec := httptest.NewRecorder()
	SetAdminCookie(rec, local, "ksa_x", time.Now().Add(time.Hour), true)
	if rec.Result().Cookies()[0].Secure {
		t.Error("the admin cookie on the home network address is marked for HTTPS")
	}
}
