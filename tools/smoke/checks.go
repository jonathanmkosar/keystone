package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// step is one question and what a wrong answer is.
type step struct {
	name string
	run  func() error
}

// client reaches one server. It carries the session cookie itself, because
// the cookie may be marked for HTTPS only and a candidate is asked over
// plain HTTP on this machine.
type client struct {
	base   string
	http   *http.Client
	cookie *http.Cookie
}

const (
	apiPrefix  = "/api/v1/"
	cookieName = "keystone_session"
)

func newClient(base string) *client {
	return &client{base: strings.TrimRight(base, "/"), http: &http.Client{
		Timeout: 15 * time.Second,
		// A redirect is an answer to read, not to follow somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// call sends one request and returns the status and at most a megabyte of
// the body.
func (c *client) call(method, path string, body any) (int, []byte, *http.Response, error) {
	var send io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		send = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, send)
	if err != nil {
		return 0, nil, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != nil {
		req.AddCookie(&http.Cookie{Name: c.cookie.Name, Value: c.cookie.Value})
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw, resp, err
}

var scriptName = regexp.MustCompile(`src="(/assets/[A-Za-z0-9._-]+\.js)"`)

// pageScript is the script under /assets a page loads.
func pageScript(page string) (string, bool) {
	m := scriptName.FindStringSubmatch(page)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// noSignInSteps are the questions that need no sign-in, so they can be put
// to the live server. want is the script this checkout's page loads, or
// empty to accept whichever the server's page names.
func noSignInSteps(c *client, want string, wait time.Duration) []step {
	served := ""
	return []step{
		{"it serves the page", func() error {
			var status int
			var body []byte
			var err error
			for deadline := time.Now().Add(wait); ; time.Sleep(250 * time.Millisecond) {
				status, body, _, err = c.call("GET", "/", nil)
				if err == nil || time.Now().After(deadline) {
					break
				}
			}
			if err != nil {
				return fmt.Errorf("no answer within %s: %w", wait, err)
			}
			if status != http.StatusOK || !strings.Contains(string(body), "<title>Keystone</title>") {
				return fmt.Errorf("/ answered %d and not the Keystone page", status)
			}
			name, ok := pageScript(string(body))
			if !ok {
				return fmt.Errorf("the page names no script under /assets")
			}
			served = name
			return nil
		}},
		{"the page is this checkout's", func() error {
			switch {
			case served == "":
				return fmt.Errorf("no page was read")
			case want != "" && served != want:
				return fmt.Errorf("the server's page loads %s and this checkout's web/dist loads %s: the server is another build", served, want)
			}
			return nil
		}},
		{"the page's script is served", func() error {
			if served == "" {
				return fmt.Errorf("no page was read")
			}
			status, body, _, err := c.call("GET", served, nil)
			if err != nil {
				return err
			}
			if status != http.StatusOK || len(body) == 0 {
				return fmt.Errorf("%s answered %d with %d bytes", served, status, len(body))
			}
			return nil
		}},
		{"the sign-in screen's list answers", func() error {
			status, body, _, err := c.call("GET", apiPrefix+"signin/people", nil)
			if err != nil {
				return err
			}
			var reply struct {
				People []json.RawMessage `json:"people"`
			}
			if status != http.StatusOK || json.Unmarshal(body, &reply) != nil {
				return fmt.Errorf("signin/people answered %d and not a list", status)
			}
			return nil
		}},
		{"a call with no sign-in is refused", func() error {
			status, _, _, err := c.call("GET", apiPrefix+"session", nil)
			if err != nil {
				return err
			}
			if status != http.StatusUnauthorized {
				return fmt.Errorf("session answered %d with no sign-in, want 401", status)
			}
			return nil
		}},
	}
}

// signedInSteps sign in as the test tenant and read what a signed-in page
// reads first. They are for a candidate on test data only.
func signedInSteps(c *client, who person) []step {
	return []step{
		{"a wrong password is refused", func() error {
			status, _, resp, err := c.call("POST", apiPrefix+"session", map[string]string{"tenant": who.ID, "password": who.Password + "-not"})
			if err != nil {
				return err
			}
			if status == http.StatusOK || sessionCookie(resp) != nil {
				return fmt.Errorf("a wrong password answered %d", status)
			}
			return nil
		}},
		{"the test person signs in", func() error {
			status, body, resp, err := c.call("POST", apiPrefix+"session", map[string]string{"tenant": who.ID, "password": who.Password})
			if err != nil {
				return err
			}
			if status != http.StatusOK {
				return fmt.Errorf("signing in answered %d: %s", status, short(body))
			}
			if c.cookie = sessionCookie(resp); c.cookie == nil {
				return fmt.Errorf("signing in set no %s cookie", cookieName)
			}
			return nil
		}},
		{"the session is theirs", func() error {
			status, body, _, err := c.call("GET", apiPrefix+"session", nil)
			if err != nil {
				return err
			}
			var reply struct {
				Person struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"person"`
			}
			if status != http.StatusOK || json.Unmarshal(body, &reply) != nil || reply.Person.ID != who.ID {
				return fmt.Errorf("session answered %d for %q, want %q: %s", status, reply.Person.ID, who.ID, short(body))
			}
			return nil
		}},
		{"their database answers", func() error {
			for _, path := range []string{"suggestions", "audit"} {
				status, body, _, err := c.call("GET", apiPrefix+path, nil)
				if err != nil {
					return err
				}
				if status != http.StatusOK || !json.Valid(body) {
					return fmt.Errorf("%s answered %d: %s", path, status, short(body))
				}
			}
			return nil
		}},
		{"signing out ends the session", func() error {
			status, _, _, err := c.call("DELETE", apiPrefix+"session", nil)
			if err != nil {
				return err
			}
			if status != http.StatusOK {
				return fmt.Errorf("signing out answered %d", status)
			}
			status, _, _, err = c.call("GET", apiPrefix+"session", nil)
			if err != nil {
				return err
			}
			if status != http.StatusUnauthorized {
				return fmt.Errorf("the ended session still answers %d", status)
			}
			c.cookie = nil
			return nil
		}},
	}
}

func sessionCookie(resp *http.Response) *http.Cookie {
	if resp == nil {
		return nil
	}
	for _, k := range resp.Cookies() {
		if k.Name == cookieName && k.Value != "" {
			return k
		}
	}
	return nil
}

func short(body []byte) string {
	s := strings.TrimSpace(string(body))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}
