package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"keystone/internal/signin"
)

const (
	iphoneSafari = "Mozilla/5.0 (iPhone; CPU iPhone OS 27_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Mobile/15E148 Safari/604.1"
	macChrome    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36"
	windowsEdge  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0"
)

func TestDeviceWords(t *testing.T) {
	for agent, want := range map[string]string{
		iphoneSafari: "Safari on iPhone",
		macChrome:    "Chrome on Mac",
		windowsEdge:  "Edge on Windows",
		"Keystone/42 CFNetwork/3860.100.1 Darwin/25.0.0": "The iPhone app",
		"curl/8.7.1": "",
		"":           "",
	} {
		if got := deviceWords(agent); got != want {
			t.Errorf("%q is %q, not %q", agent, got, want)
		}
	}
}

// The routes of a person's own account: where they are signed in, signing
// a device out, and the password.
func TestAPersonsAccount(t *testing.T) {
	f := newFixture(t)
	mine, _ := f.signIn(f.one, passwordOne)
	phone, _ := f.signIn(f.one, passwordOne)
	theirs, _ := f.signIn(f.two, passwordTwo)
	list := func(token, agent string) SessionsReply {
		t.Helper()
		rec := f.do("GET", Prefix+"me/sessions", token, "", "User-Agent", agent)
		var got SessionsReply
		if err := json.Unmarshal(rec.Body.Bytes(), &got); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("the list answered %d %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "kss_") {
			t.Error("the list holds a token")
		}
		return got
	}
	list(phone, iphoneSafari)
	got := list(mine, macChrome)
	if len(got.Sessions) != 2 || !got.HasPassword || got.PasswordMinLength != 12 {
		t.Fatalf("the list: %+v", got)
	}
	var phoneID string
	for _, one := range got.Sessions {
		if want := map[bool]string{true: "Chrome on Mac", false: "Safari on iPhone"}[one.Current]; one.Device != want || one.Seen == nil {
			t.Errorf("a device: %+v", one)
		}
		if !one.Current {
			phoneID = one.ID
		}
	}
	if rec := f.do("DELETE", Prefix+"me/sessions/"+phoneID, theirs, ""); rec.Code != http.StatusNotFound {
		t.Errorf("another person signing the phone out answered %d", rec.Code)
	}
	if rec := f.do("DELETE", Prefix+"me/sessions/"+phoneID, mine, ""); rec.Code != http.StatusNoContent {
		t.Errorf("signing the phone out answered %d %s", rec.Code, rec.Body)
	}
	if rec := f.do("GET", Prefix+"session", phone, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the phone after that answered %d", rec.Code)
	}

	phone, _ = f.signIn(f.one, passwordOne)
	const next = "a new invented phrase"
	change := func(current, to string) (int, string) {
		body, _ := json.Marshal(PasswordBody{Current: current, New: to})
		rec := f.do("PUT", Prefix+"me/password", mine, string(body))
		return rec.Code, rec.Body.String()
	}
	if code, body := change("a guess at the phrase", next); code != http.StatusForbidden || !strings.Contains(body, "wrong_password") {
		t.Errorf("a wrong password answered %d %s", code, body)
	}
	if code, body := change(passwordOne, "short"); code != http.StatusBadRequest || !strings.Contains(body, "bad_password") {
		t.Errorf("a short one answered %d %s", code, body)
	}
	if code, body := change(passwordOne, next); code != http.StatusOK || !strings.Contains(body, `"ended":1`) {
		t.Errorf("the change answered %d %s", code, body)
	}
	if rec := f.do("GET", Prefix+"session", mine, ""); rec.Code != http.StatusOK {
		t.Errorf("this device after the change answered %d", rec.Code)
	}
	if rec := f.do("GET", Prefix+"session", phone, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the phone after the change answered %d", rec.Code)
	}
	if token, _ := f.signIn(f.one, next); token == "" {
		t.Error("the new password does not sign in")
	}
	rec := f.do("DELETE", Prefix+"me/sessions", mine, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ended":1`) {
		t.Errorf("signing the others out answered %d %s", rec.Code, rec.Body)
	}
	for _, e := range f.entries(f.one) {
		if strings.Contains(e.Action+e.Sent+e.Received, next) || strings.Contains(e.Action+e.Sent+e.Received, passwordOne) {
			t.Errorf("a password is in the audit log: %+v", e)
		}
	}
	if s := f.log.String(); strings.Contains(s, next) || strings.Contains(s, passwordOne) {
		t.Error("a password is in the server's log")
	}
}

// A phone takes notices for as long as the session it was added with.
func TestAnEndedSessionEndsItsNotices(t *testing.T) {
	f := newFixture(t)
	f.signIn(f.one, passwordOne)
	s, err := f.in.Store(f.one)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	open, err := signin.Sessions(s)
	if err != nil || len(open) != 1 {
		t.Fatalf("%+v %v", open, err)
	}
	for id, session := range map[string]string{"phone": open[0].ID, "older": ""} {
		if _, err := s.DB().Exec(`INSERT INTO notify_devices(id, token, platform, environment, topic, created_at, seen_at, session_id)
			VALUES(?, ?, 'ios', 'development', 'invalid.keystone.test', '', '', ?)`, id, id, session); err != nil {
			t.Fatal(err)
		}
	}
	if err := signin.EndSession(s, open[0].ID); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := s.DB().QueryRow("SELECT group_concat(id) FROM notify_devices").Scan(&left); err != nil || left != "older" {
		t.Errorf("phones left: %q, %v", left, err)
	}
}
