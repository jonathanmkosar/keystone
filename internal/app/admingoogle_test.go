package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"keystone/internal/adminapi"
	"keystone/internal/adminview"
	"keystone/internal/api"
	"keystone/internal/connectors"
)

// The Google client the admin sets (decision 1106): only the admin sets it,
// its secret is in no answer, and the person can then connect. Every value
// is invented.
func TestTheAdminSetsGoogleForEveryone(t *testing.T) {
	g := newAdminRig(t)
	const path, back, word = api.AdminPrefix + "google", "https://keystone.example" + connectors.GoogleRedirectPath, "invented-google-word"
	setUp := func() connectors.GoogleStatus {
		t.Helper()
		rec := g.call("GET", api.Prefix+"google", nil, g.personCookie)
		var st connectors.GoogleStatus
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &st) != nil || strings.Contains(rec.Body.String(), word) {
			t.Fatalf("the person's status is %d %s", rec.Code, rec.Body)
		}
		return st
	}
	if setUp().SetUp {
		t.Fatal("Google is set up before the admin did it")
	}
	body := adminapi.GoogleBody{ID: "invented-id", Secret: word, Return: back}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		if rec := g.call(method, path, body, g.personCookie); rec.Code != http.StatusForbidden || errorCodeOf(rec) != "not_admin" {
			t.Errorf("%s as a person: %d %s", method, rec.Code, rec.Body)
		}
		if rec := g.call(method, path, body, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s signed out: %d", method, rec.Code)
		}
	}
	put := func(b adminapi.GoogleBody, code int) adminview.GoogleClient {
		t.Helper()
		rec := g.call("PUT", path, b, g.adminCookie)
		var c adminview.GoogleClient
		if rec.Code != code || strings.Contains(rec.Body.String(), word) {
			t.Fatalf("setting it: %d %s", rec.Code, rec.Body)
		}
		json.Unmarshal(rec.Body.Bytes(), &c)
		return c
	}
	put(adminapi.GoogleBody{ID: word + " x", Secret: word}, http.StatusBadRequest)
	if c := put(body, http.StatusOK); c != (adminview.GoogleClient{ID: "invented-id", SecretSet: true, Return: back, ReturnPath: connectors.GoogleRedirectPath}) {
		t.Errorf("set, it answers %+v", c)
	}
	if st := setUp(); !st.SetUp || st.Redirect != back {
		t.Errorf("the person's status is %+v", st)
	}
	if rec := g.call("DELETE", path, nil, g.adminCookie); rec.Code != http.StatusOK || setUp().SetUp {
		t.Errorf("removed, it answers %d %s", rec.Code, rec.Body)
	}
}
