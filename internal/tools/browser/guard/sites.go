package guard

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

// Signed-in sites (P10-09). A person may list sites for the agent's browser
// to keep a sign-in for, each a main domain that covers every name under
// it. The sign-in is the person's own, made by them in the sign-in view;
// the browser still never types a password, a one-time code or a payment
// detail, never presses a sign-in button and never solves a bot check. What
// changes for a listed site: its hosts are off the block list for that
// person, its cookies are kept and set when the browser starts, a cookie of
// its names passes as one the browser asked for, and every click and every
// typing on it asks (approval.Call.SignedIn). A person with no listed site
// gets the browser of P10-03 exactly: every function here with no sites is
// the one it stands beside.

// maxSite is the most characters of a site's name, a bound of the rule's
// shape.
const maxSite = 253

// countryEndings are the second-level names a country's ending is often made
// with, so that "co.uk" is refused as a whole country's ending and not one
// site. A shape check, not a list of every public suffix.
var countryEndings = map[string]bool{"co": true, "com": true, "org": true, "net": true, "gov": true, "ac": true, "edu": true, "ne": true, "or": true, "go": true}

// CheckSite reads a site a person lists: a main domain such as yahoo.com,
// which covers every name under it. An address is read for its host, and a
// leading www. is taken off. It must be a name, not an address of numbers,
// with at least two parts of letters, digits and hyphens, and not a whole
// country's ending.
func CheckSite(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("that does not read as a site: give its main domain, such as example.com")
		}
		if u.User != nil {
			return "", errors.New("a site is listed by its domain alone, with no user name or password")
		}
		s = u.Hostname()
	} else if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "."), ".")
	s = strings.TrimPrefix(s, "www.")
	switch {
	case s == "":
		return "", errors.New("give the site's main domain, such as example.com")
	case len(s) > maxSite:
		return "", fmt.Errorf("a site's name is at most %d characters", maxSite)
	case strings.Contains(s, ":") || strings.HasPrefix(s, "["):
		return "", errors.New("a site is listed by its domain alone, with no port")
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return "", errors.New("a site is listed by its name, not by an address of numbers")
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return "", errors.New("give the site's main domain with its ending, such as example.com")
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") {
			return "", errors.New("that is not a domain: each part is letters, digits and hyphens")
		}
		for _, r := range l {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", errors.New("that is not a domain: each part is letters, digits and hyphens")
			}
		}
	}
	last := labels[len(labels)-1]
	if strings.Trim(last, "0123456789") == "" {
		return "", errors.New("a site is listed by its name, not by an address of numbers")
	}
	if len(labels) == 2 && len(last) == 2 && countryEndings[labels[0]] {
		return "", fmt.Errorf("%s is a country's ending, not one site: give the site's own domain under it", s)
	}
	return s, nil
}

// MainDomain guesses the main domain a host belongs to, for a sentence that
// names a site to sign in to: the last two parts of its name, or three under
// a country's ending ("accounts.harbour.example" is "harbour.example",
// "www.harbour.co.uk" is "harbour.co.uk"). It is "" for a host CheckSite
// would not list. A shape guess, as countryEndings is, and nothing is
// decided by it.
func MainDomain(host string) string {
	h := cleanHost(strings.Trim(host, "[]"))
	labels := strings.Split(h, ".")
	n := 2
	if len(labels) >= 3 && len(labels[len(labels)-1]) == 2 && countryEndings[labels[len(labels)-2]] {
		n = 3
	}
	if len(labels) > n {
		h = strings.Join(labels[len(labels)-n:], ".")
	}
	d, err := CheckSite(h)
	if err != nil {
		return ""
	}
	return d
}

// UnderSite reports whether a host is a listed site or a name under it:
// "yahoo.com" covers "yahoo.com" and "login.yahoo.com", never
// "notyahoo.com".
func UnderSite(host, site string) bool {
	h, s := cleanHost(strings.Trim(host, "[]")), cleanHost(site)
	return h != "" && s != "" && (h == s || strings.HasSuffix(h, "."+s))
}

// SiteOf returns the listed site a host is under, the longest when two
// cover it, or "" when none does.
func SiteOf(host string, sites []string) string {
	best := ""
	for _, s := range sites {
		if UnderSite(host, s) && len(cleanHost(s)) > len(best) {
			best = cleanHost(s)
		}
	}
	return best
}

// Unblock returns the block list with every entry that is a listed site or
// a name under one taken off, for the person who listed them: their own
// sign-in to a site is theirs to make. An entry above a listed site stays.
func Unblock(blocked, sites []string) []string {
	if len(sites) == 0 {
		return blocked
	}
	out := make([]string, 0, len(blocked))
	for _, b := range blocked {
		if SiteOf(b, sites) == "" {
			out = append(out, b)
		}
	}
	return out
}

// CheckCookiesFor is CheckCookies for a browser that holds the kept
// sign-ins of the sites listed: a cookie of a listed site's names passes as
// one the browser asked for, and every other cookie must still be for a
// host the browser asked for. With no sites it is CheckCookies.
func CheckCookiesFor(cookies []Cookie, asked, sites []string) error {
	rest := make([]Cookie, 0, len(cookies))
	for _, c := range cookies {
		if SiteOf(c.Domain, sites) == "" {
			rest = append(rest, c)
		}
	}
	return CheckCookies(rest, asked)
}
