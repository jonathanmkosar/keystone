package guard

import (
	"strings"
	"testing"
)

// The rules of signed-in sites (P10-09) on plain values. Every name is
// invented.

func TestASiteIsAMainDomain(t *testing.T) {
	for raw, want := range map[string]string{
		"harbour.example":                     "harbour.example",
		"  Harbour.Example ":                  "harbour.example",
		"www.harbour.example":                 "harbour.example",
		"https://www.harbour.example/notices": "harbour.example",
		"harbour.example/ferries":             "harbour.example",
		"fantasy.harbour.example":             "fantasy.harbour.example",
		"harbour.localhost":                   "harbour.localhost",
	} {
		got, err := CheckSite(raw)
		if err != nil || got != want {
			t.Errorf("CheckSite(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", "harbour", "127.0.0.1", "[::1]", "harbour.example:8080", "co.uk", "com.au", "harbour..example", "-harbour.example", "harbour_lamp.example", "https://keeper:lamp@harbour.example/", "harbour.123"} {
		if got, err := CheckSite(raw); err == nil {
			t.Errorf("CheckSite(%q) took it as %q", raw, got)
		}
	}
}

func TestASiteCoversEveryNameUnderIt(t *testing.T) {
	sites := []string{"harbour.example", "fees.harbour.example"}
	for host, want := range map[string]string{
		"harbour.example":          "harbour.example",
		"login.harbour.example":    "harbour.example",
		".harbour.example":         "harbour.example",
		"pay.fees.harbour.example": "fees.harbour.example",
		"notharbour.example":       "",
		"harbour.example.evil":     "",
		"":                         "",
	} {
		if got := SiteOf(host, sites); got != want {
			t.Errorf("SiteOf(%q) = %q, want %q", host, got, want)
		}
	}
	if SiteOf("harbour.example", nil) != "" {
		t.Error("with no sites a host is under one")
	}
}

func TestAListedSiteIsOffTheBlockListForItsPersonOnly(t *testing.T) {
	blocked := ParseList("login.harbour.example, accounts.example, bank.example")
	mine := Unblock(blocked, []string{"harbour.example"})
	if Blocked("login.harbour.example", mine) || !Blocked("accounts.example", mine) || !Blocked("www.bank.example", mine) {
		t.Errorf("the person's block list is %v", mine)
	}
	if !Blocked("login.harbour.example", blocked) {
		t.Error("the install's block list was changed")
	}
	// An entry above a listed site stays: only the site's own names are the person's.
	if got := Unblock(ParseList("bank.example"), []string{"www.bank.example"}); !Blocked("bank.example", got) {
		t.Errorf("a block above a listed site was taken off: %v", got)
	}
	if got := Unblock(blocked, nil); len(got) != len(blocked) {
		t.Errorf("with no sites the block list is %v", got)
	}
}

func TestAListedSitesCookiesPassAsAskedForAndNoOthers(t *testing.T) {
	sites := []string{"harbour.example"}
	kept := []Cookie{{Name: "sid", Domain: ".harbour.example"}, {Name: "T", Domain: "login.harbour.example"}}
	if err := CheckCookiesFor(kept, nil, sites); err != nil {
		t.Errorf("a listed site's kept cookies at start gave %v", err)
	}
	foreign := append(kept, Cookie{Name: "SID", Domain: ".mail.example"})
	if err := CheckCookiesFor(foreign, []string{"harbour.example"}, sites); err == nil || !strings.Contains(err.Error(), "mail.example") {
		t.Errorf("a cookie for an unlisted site gave %v", err)
	}
	// With no sites it is CheckCookies: the old rule holds for a person who listed none.
	if CheckCookiesFor(kept, nil, nil) == nil {
		t.Error("with no sites a cookie the browser never asked for passed")
	}
	if err := CheckCookiesFor([]Cookie{{Name: "seen", Domain: "ferry.example"}}, []string{"ferry.example"}, nil); err != nil {
		t.Errorf("a page's own cookie with no sites gave %v", err)
	}
}

func TestMainDomainIsTheSiteAHostBelongsTo(t *testing.T) {
	for host, want := range map[string]string{
		"accounts.harbour.example": "harbour.example",
		"harbour.example":          "harbour.example",
		"a.b.c.harbour.example":    "harbour.example",
		"WWW.Harbour.Example":      "harbour.example",
		"www.harbour.co.uk":        "harbour.co.uk",
		"harbour.co.uk":            "harbour.co.uk",
		"co.uk":                    "",
		"localhost":                "",
		"192.0.2.7":                "",
		"":                         "",
	} {
		if got := MainDomain(host); got != want {
			t.Errorf("%q: %q, want %q", host, got, want)
		}
	}
}
