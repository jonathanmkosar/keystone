package api

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"keystone/internal/signin"
)

// A person's own account (P2-07): the devices they are signed in on, with
// a way to sign one out, and their password. docs/architecture/signin.md.

// DeviceSession is one place the person is signed in. It never holds the
// session's token.
type DeviceSession struct {
	ID string `json:"id"`
	// Device says what it is, such as Safari on iPhone. Empty when it is
	// not known.
	Device string `json:"device,omitempty"`
	// Method is how it signed in: password, passkey or cloudflare-access.
	Method  string    `json:"method"`
	Created time.Time `json:"created"`
	// Seen is when it was last used, to a few minutes. Absent when it has
	// not been since the list was built.
	Seen    *time.Time `json:"seen,omitempty"`
	Expires time.Time  `json:"expires"`
	// Current marks the session this call came with.
	Current bool `json:"current"`
}

// SessionsReply answers GET /api/v1/me/sessions.
type SessionsReply struct {
	Sessions []DeviceSession `json:"sessions"`
	// HasPassword is false for a person who has only ever signed in
	// another way. They set their first password with no current one.
	HasPassword bool `json:"has_password"`
	// PasswordMinLength is the fewest characters a new password may have.
	PasswordMinLength int `json:"password_min_length"`
}

// EndedReply says how many other sessions a call ended.
type EndedReply struct {
	Ended int `json:"ended"`
}

// PasswordBody is what PUT /api/v1/me/password takes.
type PasswordBody struct {
	Current string `json:"current"`
	New     string `json:"new"`
}

func accountRoutes(s Shell) []Route {
	logf := s.Log.Printf
	failed := func(w http.ResponseWriter, r *http.Request, c Call, what string, err error) {
		logf("%s %s for tenant %s: %v", c.RequestID, what, c.Store.TenantID(), err)
		Error(w, r, http.StatusInternalServerError, "failed", what+" failed")
	}
	list := func(w http.ResponseWriter, r *http.Request, c Call) {
		open, err := signin.Sessions(c.Store)
		if err != nil {
			failed(w, r, c, "reading the signed-in devices", err)
			return
		}
		has, err := signin.HasPassword(c.Store)
		if err != nil {
			failed(w, r, c, "reading the signed-in devices", err)
			return
		}
		reply := SessionsReply{Sessions: []DeviceSession{}, HasPassword: has, PasswordMinLength: s.SignIn.PasswordMinLength}
		for _, one := range open {
			d := DeviceSession{ID: one.ID, Device: one.Device, Method: one.Method, Created: one.Created, Expires: one.Expires, Current: one.ID == c.Session.ID}
			if !one.Seen.IsZero() {
				d.Seen = &one.Seen
			}
			reply.Sessions = append(reply.Sessions, d)
		}
		WriteJSON(w, http.StatusOK, reply)
	}
	end := func(w http.ResponseWriter, r *http.Request, c Call) {
		id := r.PathValue("session")
		err := signin.EndSession(c.Store, id)
		switch {
		case errors.Is(err, signin.ErrNoSession):
			Error(w, r, http.StatusNotFound, "not_found", "that device is not signed in")
			return
		case err != nil:
			failed(w, r, c, "signing the device out", err)
			return
		}
		if id == c.Session.ID {
			ClearSessionCookie(w, r, s.SecureCookie)
		}
		w.WriteHeader(http.StatusNoContent)
	}
	others := func(w http.ResponseWriter, r *http.Request, c Call) {
		n, err := signin.EndOthers(c.Store, c.Session.ID)
		if err != nil {
			failed(w, r, c, "signing the other devices out", err)
			return
		}
		WriteJSON(w, http.StatusOK, EndedReply{Ended: n})
	}
	password := func(w http.ResponseWriter, r *http.Request, c Call) {
		var body PasswordBody
		if !ReadJSON(w, r, &body) {
			return
		}
		before, err := signin.Sessions(c.Store)
		if err != nil {
			failed(w, r, c, "changing the password", err)
			return
		}
		err = signin.ChangePassword(c.Store, c.Session.ID, body.Current, body.New, s.SignIn)
		switch {
		case errors.Is(err, signin.ErrBadPassword):
			Error(w, r, http.StatusBadRequest, "bad_password", err.Error())
		case errors.Is(err, signin.ErrWait):
			w.Header().Set("Retry-After", strconv.Itoa(int(s.SignIn.FailureWait.Seconds())+1))
			Error(w, r, http.StatusTooManyRequests, "wait", "too many wrong passwords in a row: wait, then try again")
		case errors.Is(err, signin.ErrRefused):
			// Not 401, which a page takes for a session that has ended.
			Error(w, r, http.StatusForbidden, "wrong_password", "that is not your password now")
		case err != nil:
			failed(w, r, c, "changing the password", err)
		default:
			ended := 0
			for _, one := range before {
				if one.ID != c.Session.ID {
					ended++
				}
			}
			WriteJSON(w, http.StatusOK, EndedReply{Ended: ended})
		}
	}
	const sessions = Prefix + "me/sessions"
	return []Route{
		{
			Method: "GET", Path: sessions, Handle: list,
			Summary: "Where the person is signed in, the last used first: what each device is, how and when it signed in and when it was last used, with this one marked; and whether the person has a password.",
			Reply:   SessionsReply{},
		},
		{
			Method: "DELETE", Path: sessions, Handle: others,
			Summary: "Sign out every device of the person's but this one, and say how many. A phone signed out takes no more notices.",
			Reply:   EndedReply{},
		},
		{
			Method: "DELETE", Path: sessions + "/{session}", Handle: end,
			Summary: "Sign one of the person's devices out. A phone signed out takes no more notices. Answers 204.",
		},
		{
			Method: "PUT", Path: Prefix + "me/password", Handle: password,
			Summary: "Change the person's own password, with the one they have now: 403 wrong_password when it is not, and 429 after too many wrong ones, counted as at the door. Every other device is signed out. A person with no password sets their first with current empty.",
			Body:    PasswordBody{}, Reply: EndedReply{},
		},
	}
}

var appAgent = regexp.MustCompile(`^Keystone[/ ]`)

// deviceWords says what a request came from, in words, from the name the
// browser gives itself. Only these words are kept.
func deviceWords(agent string) string {
	if appAgent.MatchString(agent) {
		return "The iPhone app"
	}
	has := func(s string) bool { return strings.Contains(agent, s) }
	on := ""
	switch {
	case has("iPhone"):
		on = "iPhone"
	case has("iPad"):
		on = "iPad"
	case has("Android"):
		on = "Android"
	case has("Windows"):
		on = "Windows"
	case has("Macintosh"):
		on = "Mac"
	case has("CrOS"):
		on = "Chromebook"
	case has("Linux"):
		on = "Linux"
	}
	name := ""
	switch { // the order matters: each names itself after the ones below it
	case has("Edg"):
		name = "Edge"
	case has("OPR/"):
		name = "Opera"
	case has("Firefox/"), has("FxiOS/"):
		name = "Firefox"
	case has("Chrome/"), has("CriOS/"):
		name = "Chrome"
	case has("Safari/"):
		name = "Safari"
	}
	switch {
	case name != "" && on != "":
		return name + " on " + on
	case on != "":
		return on
	}
	return name
}
