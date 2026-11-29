package guard

import (
	"strings"
	"testing"
)

// Signing in from the chat (P10-10): where Keystone may type a saved value.
// Every host and name is invented.

func TestASavedValueIsTypedOnlyOnItsSiteOverHTTPS(t *testing.T) {
	user := Element{Tag: "input", Type: "text", Name: "username", Autocomplete: "username", Editable: true}
	pw := Element{Tag: "input", Type: "password", Name: "password", Editable: true, InPasswordForm: true}
	for _, c := range []struct {
		address, site string
		ok            bool
	}{
		{"https://login.harbour.example/", "harbour.example", true},
		{"https://harbour.example/sign-in?next=/berths", "harbour.example", true},
		{"http://harbour.localhost:8080/", "harbour.localhost", true}, // never leaves this machine
		{"http://localhost/", "localhost", false},                     // not a site
		{"http://login.harbour.example/", "harbour.example", false},   // not https
		{"https://harbour-login.example/", "harbour.example", false},  // a look-alike of another host
		{"https://harbour.example.evil.example/", "harbour.example", false},
		{"https://notharbour.example/", "harbour.example", false},
		{"https://ada:pw@harbour.example/", "harbour.example", false},
		{"javascript:alert(1)", "harbour.example", false},
		{"", "harbour.example", false},
		{"https://harbour.example/", "", false},
	} {
		errU := CheckFill(c.address, c.site, user, FillUsername)
		errP := CheckFill(c.address, c.site, pw, FillPassword)
		if (errU == nil) != c.ok || (errP == nil) != c.ok {
			t.Errorf("%s for %s: user %v, password %v", c.address, c.site, errU, errP)
		}
	}
	err := CheckFill("https://harbour-login.example/", "harbour.example", pw, FillPassword)
	if err == nil || !strings.Contains(err.Error(), "harbour-login.example, not on harbour.example") {
		t.Errorf("the look-alike's refusal says %v", err)
	}
}

func TestEachValueGoesOnlyIntoItsOwnKindOfField(t *testing.T) {
	const at, site = "https://login.harbour.example/", "harbour.example"
	fields := map[string]Element{
		"password":     {Tag: "input", Type: "password", Name: "password", Editable: true, InPasswordForm: true},
		"new password": {Tag: "input", Type: "password", Name: "new", Autocomplete: "new-password", Editable: true, InPasswordForm: true},
		"user":         {Tag: "input", Type: "text", Name: "username", Editable: true, InPasswordForm: true},
		"email":        {Tag: "input", Type: "email", Name: "mail", Editable: true},
		"login":        {Tag: "input", Type: "text", ID: "login-username", Autocomplete: "username webauthn", Editable: true},
		"captcha":      {Tag: "input", Type: "text", Name: "letters", Label: "Type the letters you see", Editable: true, InPasswordForm: true},
		"search":       {Tag: "input", Type: "search", Name: "q", Editable: true},
		"card":         {Tag: "input", Type: "text", Autocomplete: "cc-number", Editable: true},
		"code":         {Tag: "input", Type: "text", Autocomplete: "one-time-code", InputMode: "numeric", Editable: true},
		"verification": {Tag: "input", Type: "text", Name: "verification_code", Label: "Verification code", Editable: true},
		"read-only":    {Tag: "input", Type: "password", Name: "password"},
		"button":       {Tag: "button", Type: "submit", Label: "Sign in", InPasswordForm: true},
	}
	want := map[Fill][]string{
		FillPassword: {"password"},
		FillUsername: {"user", "email", "login"},
		FillCode:     {"code", "verification"},
	}
	for what, ok := range want {
		for name, e := range fields {
			allowed := false
			for _, n := range ok {
				allowed = allowed || n == name
			}
			if err := CheckFill(at, site, e, what); (err == nil) != allowed {
				t.Errorf("a %s into the %s field: %v", what, name, err)
			}
		}
	}
	// The agent's own typing still refuses every one of them.
	for _, name := range []string{"password", "user", "login", "code", "verification", "card"} {
		if CheckType(fields[name], "harbour") == nil {
			t.Errorf("browser_type may type into the %s field", name)
		}
	}
}
