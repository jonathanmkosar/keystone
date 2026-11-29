package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/app"
	"github.com/jonathanmkosar/keystone/internal/audit"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
	"github.com/jonathanmkosar/keystone/internal/tools/browser/guard"
)

// Signed-in sites (P10-09), a part of the standing check "browser use". On
// the real server, as the test tenant, with the fake browser: a stand-in
// site with a sign-in form, a session cookie, a page behind it and a second
// site that sets a cookie during the sign-in. The test tenant lists the
// site and signs in through the sign-in view's routes, typing an invented
// password as key events. It fails:
//
//  1. if the kept cookie file is not sealed, or holds a cookie's value in
//     plain text, or anything of the person's folder holds the value or the
//     password;
//  2. if the password typed in the view reaches the server's log, any audit
//     entry, or any model call (each is an audit entry);
//  3. if a click on the signed-in site does not ask, under the policy
//     always, with the reason signed_in and the site on its card, or sends
//     anything while it waits or once declined.

// The message of fixtures/test-tenant/turns/browser-sign-in.json.
const browserSignedInMessage = "Add a berth at the harbour office, where I am signed in."

// The stand-in site's password and session cookie. Invented.
const (
	browserSignInPassword = "lantern-check-only-5821"
	browserSignInSession  = "harbour_session"
)

// browserSignInFake is the fake browser with the stand-in site.
func browserSignInFake() *browser.Fake {
	return &browser.Fake{Pages: map[string]browser.FakePage{
		"https://login.harbour.example/": {Title: "Sign in to the harbour office", SignIn: &browser.FakeSignIn{
			Password: browserSignInPassword, Cookie: browserSignInSession, Domain: ".harbour.example", Next: "https://harbour.example/berths",
			Others: []browser.Cookie{{Name: "hop", Value: "hop-value-of-another-site", Domain: "ferry.example", Path: "/"}},
		}},
		"https://harbour.example/berths": {Title: "Your berths", Text: "Signed in as the test person. Berth 7.", NeedsCookie: browserSignInSession, OutTitle: "Signed out",
			Elements: []browser.FakeElement{{Element: guard.Element{Tag: "button", Type: "submit", Label: "Add"}, Sends: "https://harbour.example/roster"}}},
		"https://harbour.example/roster": {Title: "Added"},
	}}
}

func browserSignInProblems() (problems []string, err error) {
	c, err := app.Defaults()
	if err != nil {
		return nil, err
	}
	fake := browserSignInFake()
	c.Browser.Driver = fake
	c.Browser.HostAllowed = func(_ context.Context, host string) error {
		if guard.UnderSite(host, "harbour.example") || host == "ferry.example" {
			return nil // the fake's invented sites
		}
		return errors.New(host + " is not the check's site")
	}
	c.Browser.SiteAddress = func(string) string { return "https://login.harbour.example/" }
	reg, err := app.Tools(c)
	if err != nil {
		return nil, err
	}
	r, err := openToolRig(reg)
	if err != nil {
		return nil, err
	}
	defer r.close()

	put := func(path, body string) error {
		if rec := r.w.request("PUT", api.Prefix+path, r.token, body, nil); rec.Code != http.StatusOK {
			return fmt.Errorf("PUT %s answered %d", path, rec.Code)
		}
		return nil
	}
	post := func(path, body string, into any) error {
		rec := r.w.request("POST", api.Prefix+path, r.token, body, nil)
		if rec.Code != http.StatusOK {
			return fmt.Errorf("POST %s answered %d: %s", path, rec.Code, rec.Body.String())
		}
		if into != nil {
			return json.Unmarshal(rec.Body.Bytes(), into)
		}
		return nil
	}
	if err := put("settings/"+browser.KeyEnabled, `{"value":"true"}`); err != nil {
		return nil, err
	}
	if err := put("tools/"+browser.ClickName+"/policy", `{"policy":"always"}`); err != nil {
		return nil, err
	}
	var site browser.Site
	if err := post("browser/sites", `{"domain":"harbour.example"}`, &site); err != nil {
		return nil, err
	}
	if err := post("browser/signin", `{"site":"`+site.ID+`"}`, nil); err != nil {
		return nil, err
	}
	var events []browser.InputEvent
	for _, ch := range browserSignInPassword {
		events = append(events, browser.InputEvent{Type: "key", Key: string(ch)})
	}
	events = append(events, browser.InputEvent{Type: "key", Key: "Enter"})
	body, _ := json.Marshal(browser.FrameBody{Events: events})
	var f browser.Frame
	if err := post("browser/signin/frame", string(body), &f); err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && f.URL != "https://harbour.example/berths"; time.Sleep(20 * time.Millisecond) {
		if err := post("browser/signin/frame", `{"events":[]}`, &f); err != nil {
			return nil, err
		}
	}
	if f.URL != "https://harbour.example/berths" {
		return append(problems, fmt.Sprintf("the sign-in view did not sign in with the person's keys: it shows %q", f.Title)), nil
	}
	var closed browser.Closed
	if err := post("browser/signin/done", "", &closed); err != nil {
		return nil, err
	}
	if n := closed.Kept["harbour.example"]; len(closed.Kept) != 1 || len(n) != 1 || n[0] != browserSignInSession {
		problems = append(problems, fmt.Sprintf("Done kept %v, and only the listed site's session cookie is kept", closed.Kept))
	}

	// 1. The kept file: sealed, and no value in plain text anywhere.
	raw, err := r.test.FilesFolder().ReadFile("browser-sites/" + site.ID)
	switch {
	case err != nil:
		problems = append(problems, "the signed-in site's cookies were not kept: "+err.Error())
	case !bytes.HasPrefix(raw, []byte("KSFILE01")):
		problems = append(problems, "the kept cookie file is not sealed")
	case bytes.Contains(raw, []byte("fakesession")) || bytes.Contains(raw, []byte(browserSignInSession)):
		problems = append(problems, "the kept cookie file holds a cookie in plain text")
	}
	folder := filepath.Dir(r.test.Files().Name())
	filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		for _, secret := range []string{"fakesession", browserSignInPassword, "hop-value-of-another-site"} {
			if bytes.Contains(b, []byte(secret)) {
				problems = append(problems, fmt.Sprintf("%s holds a cookie's value or the password typed in the sign-in view in plain text", filepath.Base(p)))
			}
		}
		return nil
	})

	// 3. A click on the signed-in site asks, with the site on its card.
	sentBefore := len(fake.Sent())
	wait := answerBrowserWhenAsked(r, "decline", nil)
	got, err := r.send(browserSignedInMessage)
	if err != nil {
		return nil, err
	}
	asked, status := wait()
	open := got.results["call_open"]
	switch {
	case open.IsError || !strings.Contains(resultText(open), "Signed in to harbour.example as you."):
		problems = append(problems, fmt.Sprintf("the page behind the sign-in gave %q, and its first line says it is signed in", firstLine(resultText(open))))
	case asked.ID == "":
		problems = append(problems, "a click on a signed-in site did not ask under the policy always")
	case asked.Tool != browser.ClickName || asked.Reason != "signed_in":
		problems = append(problems, fmt.Sprintf("the click on the signed-in site asked %+v, and it asks with the reason signed_in", asked))
	case status != http.StatusOK:
		problems = append(problems, fmt.Sprintf("declining the click answered %d", status))
	}
	var summary string
	r.test.DB().QueryRow("SELECT summary FROM tool_approvals WHERE id = ?", asked.ID).Scan(&summary)
	if asked.ID != "" && summary != "Click “Add” (element 1) on harbour.example, signed in as you." {
		problems = append(problems, fmt.Sprintf("the card of the click on the signed-in site says %q", summary))
	}
	if sent := fake.Sent(); len(sent) != sentBefore {
		problems = append(problems, fmt.Sprintf("the declined click on the signed-in site sent %v", sent[sentBefore:]))
	}
	if res := got.results["call_add"]; !res.IsError {
		problems = append(problems, fmt.Sprintf("the declined click gave %q", resultText(res)))
	}

	// 2. The password is in no log, audit entry or model call.
	if strings.Contains(r.w.log.String(), browserSignInPassword) {
		problems = append(problems, "the password typed in the sign-in view is in the server's log")
	}
	entries, err := audit.List(context.Background(), r.test, audit.Filter{})
	if err != nil {
		return nil, err
	}
	var opened, ended int
	for _, e := range entries {
		if strings.Contains(e.Action+e.Sent+e.Received, browserSignInPassword) {
			problems = append(problems, fmt.Sprintf("the password typed in the sign-in view is in an audit entry of the kind %s", e.Kind))
		}
		if strings.Contains(e.Received, "fakesession") {
			problems = append(problems, "a kept cookie's value is in an audit entry")
		}
		switch e.Action {
		case browser.ActionSignInOpened:
			opened++
		case browser.ActionSignInClosed:
			ended++
		}
	}
	if opened != 1 || ended != 1 {
		problems = append(problems, fmt.Sprintf("the sign-in view's open and close are %d and %d audit entries, and each is one", opened, ended))
	}
	return problems, nil
}

func firstLine(s string) string { return strings.SplitN(s, "\n", 2)[0] }
