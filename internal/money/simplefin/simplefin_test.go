package simplefin

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func bridge(t *testing.T, h http.HandlerFunc) (*httptest.Server, *http.Client) {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s, Client(s.Client().Transport, 5*time.Second)
}

func TestClaimAndRead(t *testing.T) {
	var s *httptest.Server
	s, c := bridge(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/claim/abc":
			if r.Method != "POST" {
				t.Errorf("claimed with %s", r.Method)
			}
			w.Write([]byte(strings.Replace(s.URL, "://", "://demo:hidden-word@", 1) + "/simplefin\n"))
		case "/simplefin/accounts":
			if u, p, _ := r.BasicAuth(); u != "demo" || p != "hidden-word" {
				t.Errorf("read as %q", u)
			}
			if r.URL.Query().Get("start-date") != "1767225600" {
				t.Errorf("asked for %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"errors":["Reconnect Quay Bank"],"accounts":[{"id":"A1","name":"Checking","currency":"USD","balance":"100.23","available-balance":"75.10","balance-date":1772452800,
				"org":{"domain":"bank.example","name":"Quay Bank"},"transactions":[
				{"id":"T1","posted":1772452800,"amount":"-33.29","description":"HARBOUR MARKET 12","payee":"Harbour Market","memo":""},
				{"id":"T2","posted":1772452800,"amount":-0.29,"description":"Fee"},
				{"id":"T3","posted":0,"amount":"-5.00","description":"Pending","pending":true},
				{"id":"T4","posted":1772452800,"amount":"lots","description":"Odd"}]}]}`))
		}
	})
	access, err := Claim(context.Background(), c, " "+base64.StdEncoding.EncodeToString([]byte(s.URL+"/claim/abc"))+"\n")
	if err != nil {
		t.Fatal(err)
	}
	accounts, says, err := Read(context.Background(), c, access, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(accounts) != 1 || len(says) != 2 {
		t.Fatalf("%+v %v %v", accounts, says, err)
	}
	a := accounts[0]
	if a.Org != "Quay Bank" || *a.Balance != 10023 || *a.Available != 7510 || len(a.Rows) != 2 {
		t.Fatalf("%+v", a)
	}
	if r := a.Rows[0]; r.Cents != -3329 || r.Day != "2026-03-02" || r.Payee != "Harbour Market" || r.Memo != "HARBOUR MARKET 12" {
		t.Errorf("%+v", r)
	}
	if r := a.Rows[1]; r.Cents != -29 || r.Payee != "Fee" {
		t.Errorf("%+v", r)
	}
}

// Whatever goes wrong, the person reads why and the address is not in it.
func TestAnErrorNeverHoldsTheAddress(t *testing.T) {
	status, to := 403, ""
	s, c := bridge(t, func(w http.ResponseWriter, r *http.Request) {
		if to != "" {
			w.Header().Set("Location", to)
		}
		w.WriteHeader(status)
	})
	access := strings.Replace(s.URL, "://", "://demo:hidden-word@", 1) + "/simplefin"
	other, _ := bridge(t, func(w http.ResponseWriter, r *http.Request) { t.Error("a redirect was followed") })
	for _, st := range []int{403, 402, 429, 500, 200, 302} {
		status = st
		if st == 302 {
			to = other.URL
		}
		_, _, err := Read(context.Background(), c, access, time.Now())
		if !errors.Is(err, ErrRead) || strings.Contains(err.Error(), "hidden-word") || strings.Contains(err.Error(), "127.0.0.1") {
			t.Errorf("%d: %v", st, err)
		}
	}
	s.Close()
	if _, _, err := Read(context.Background(), c, access, time.Now()); !errors.Is(err, ErrRead) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("no answer: %v", err)
	}
	for _, token := range []string{"", "not base64 at all!", base64.StdEncoding.EncodeToString([]byte("http://bank.example/claim")), base64.StdEncoding.EncodeToString([]byte("file:///etc/hosts"))} {
		if _, err := Claim(context.Background(), c, token); !errors.Is(err, ErrToken) {
			t.Errorf("token %q: %v", token, err)
		}
	}
}
