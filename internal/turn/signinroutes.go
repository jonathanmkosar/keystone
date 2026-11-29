package turn

import (
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jonathanmkosar/keystone/internal/api"
	"github.com/jonathanmkosar/keystone/internal/tools/browser"
)

// The routes of signing in from the chat (P10-10): the person's page answers
// browser_sign_in's card, and reads the user name a refused card is filled
// with. internal/app adds them to the one list beside Routes. The answer is
// the one place a password the person types reaches Keystone: it is saved in
// their vault when they keep Remember for the agent on, handed to the
// waiting call in memory, and written nowhere else. The API's log line and
// audit entry hold the method, the path and the status, never a body; an
// error here never quotes a value.

// SignInAnswer is the page's answer to one card. Which fields count is the
// card's: a user name, a password and Remember for sign_in; a code for code;
// Done for check. NotNow, on any card, ends the sign-in.
type SignInAnswer struct {
	// Request is the card's id, from its signin_request event.
	Request  string `json:"request"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	// Remember saves the user name and the password in the person's vault
	// for the site, and lists the site in Signed-in sites. The card has it
	// on.
	Remember bool   `json:"remember,omitempty"`
	Code     string `json:"code,omitempty"`
	Done     bool   `json:"done,omitempty"`
	NotNow   bool   `json:"not_now,omitempty"`
}

// SignInFill is what a refused sign-in card is filled with: the user name the
// site refused the password for. Never the password.
type SignInFill struct {
	Username string `json:"username"`
}

// codeShape is a one-time code: letters, digits, spaces and dashes.
var codeShape = regexp.MustCompile(`^[\p{L}\p{N} -]{1,32}$`)

// SignInRoutes returns the routes a page answers browser_sign_in's cards
// with, served by r.
func SignInRoutes(r *Runner) []api.Route {
	return []api.Route{
		{
			Method: "POST", Path: api.Prefix + "chats/{id}/turns/{turn}/signin", Handle: r.answerSignIn,
			Summary: "The page's answer to a signin_request card of the turn (P10-10): the user name and the password (sign_in), saved in the person's vault for the site with Remember on; a one-time code (code), kept nowhere; Done (check); or Not now. Nothing of it is written to a log, an audit entry or an event. A card that no longer waits is refused with 409 not_waiting.",
			Body:    SignInAnswer{}, Reply: SignInRequest{},
		},
		{
			Method: "GET", Path: api.Prefix + "chats/{id}/turns/{turn}/signin/{request}", Handle: r.signInFill,
			Summary: "The user name a refused sign-in card is filled with, to the person's own page, while the card waits (P10-10). Never a password. A card that does not wait answers 404.",
			Reply:   SignInFill{},
		},
	}
}

// signInRefused answers 400 with words that never quote a value.
func signInRefused(w http.ResponseWriter, req *http.Request, why string) {
	api.Error(w, req, http.StatusBadRequest, "invalid", why)
}

func (r *Runner) answerSignIn(w http.ResponseWriter, req *http.Request, c api.Call) {
	t, err := getTurn(req.Context(), c.Store, req.PathValue("id"), req.PathValue("turn"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	var body SignInAnswer
	if !api.ReadJSON(w, req, &body) {
		return
	}
	k := signInKey(c.Store.TenantID(), t.ID, strings.TrimSpace(body.Request))
	waiting, ok := waitingSignIn(k)
	if strings.TrimSpace(body.Request) == "" || !ok {
		api.Error(w, req, http.StatusConflict, "not_waiting", "no sign-in card of this turn waits for that answer: it was answered, or its wait ended")
		return
	}
	ans := browser.Answer{NotNow: body.NotNow}
	if !body.NotNow {
		switch waiting.req.Card {
		case browser.CardSignIn:
			user := strings.TrimSpace(body.Username)
			if why := signInShape(user, body.Password); why != "" {
				signInRefused(w, req, why)
				return
			}
			if body.Remember {
				if _, err := browser.SavePassword(req.Context(), c.Store, waiting.req.Site, user, body.Password); err != nil {
					r.logf("%s saving a password for %s: the vault refused it", c.RequestID, waiting.req.Site)
					api.Error(w, req, http.StatusInternalServerError, "failed", "the password could not be saved: try again, or turn Remember off to sign in this once")
					return
				}
			}
			ans.Username, ans.Password, ans.Remember = user, body.Password, body.Remember
		case browser.CardCode:
			code := strings.TrimSpace(body.Code)
			if !codeShape.MatchString(code) {
				signInRefused(w, req, "a code is the letters and digits the site sent, at most 32")
				return
			}
			ans.Code = code
		case browser.CardCheck:
			if !body.Done {
				signInRefused(w, req, "the check card's answer is Done or Not now")
				return
			}
			ans.Done = true
		}
	}
	got, ok := deliverSignIn(k, ans)
	if !ok {
		api.Error(w, req, http.StatusConflict, "not_waiting", "no sign-in card of this turn waits for that answer: it was answered, or its wait ended")
		return
	}
	got.Status = SignInAnswered
	if body.NotNow {
		got.Status = SignInNotNow
	}
	api.WriteJSON(w, http.StatusOK, got)
}

// signInShape says why a user name and a password are not ones a card
// gives, or "" when they are. It never quotes either.
func signInShape(user, password string) string {
	switch {
	case user == "":
		return "give the user name or email the site signs you in with"
	case password == "":
		return "give the site's password"
	case utf8.RuneCountInString(user) > 320 || len(password) > 1024:
		return "the user name or the password is longer than a site takes"
	case !utf8.ValidString(user) || !utf8.ValidString(password):
		return "the user name or the password is not text"
	}
	for _, ch := range user + password {
		if unicode.IsControl(ch) {
			return "the user name or the password holds a character that cannot be typed"
		}
	}
	return ""
}

func (r *Runner) signInFill(w http.ResponseWriter, req *http.Request, c api.Call) {
	t, err := getTurn(req.Context(), c.Store, req.PathValue("id"), req.PathValue("turn"))
	if err != nil {
		r.answer(w, req, c, err)
		return
	}
	waiting, ok := waitingSignIn(signInKey(c.Store.TenantID(), t.ID, req.PathValue("request")))
	if !ok || waiting.req.Card != browser.CardSignIn {
		api.Error(w, req, http.StatusNotFound, "not_found", "no sign-in card of that id waits")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	api.WriteJSON(w, http.StatusOK, SignInFill{Username: waiting.username})
}
