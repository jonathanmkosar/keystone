package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keystone/internal/notify"
	"keystone/internal/notify/apnstest"
)

// The key here is made for the test and kept nowhere; the ids are of
// Apple's shape and nobody's.
func TestNotifyKeyIsStoredAndChecked(t *testing.T) {
	in, _ := testInstall(t)
	p8, pub, err := apnstest.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "AuthKey_TESTKEY001.p8")
	if err := os.WriteFile(file, []byte(p8), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runNotify(in, []string{"status"}, &out); err != nil || !strings.Contains(out.String(), "no APNs key") {
		t.Fatalf("status before: %q, %v", out.String(), err)
	}
	if err := runNotify(in, []string{"key", file, "short", "TESTTEAM01"}, &out); err == nil {
		t.Error("a key id of the wrong shape was taken")
	}
	out.Reset()
	if err := runNotify(in, []string{"key", file, "TESTKEY001", "TESTTEAM01"}, &out); err != nil {
		t.Fatal(err)
	}
	body := strings.Split(p8, "\n")[1]
	if strings.Contains(out.String(), body) {
		t.Error("storing the key printed it")
	}
	if !notify.HasKey(in) {
		t.Fatal("the key was not kept")
	}

	srv := apnstest.Start(pub)
	defer srv.Close()
	notifyReach = srv.Reach()
	defer func() { notifyReach = nil }()
	out.Reset()
	if err := runNotify(in, []string{"key", "--check", "invalid.keystone.test"}, &out); err != nil {
		t.Fatalf("the check: %q, %v", out.String(), err)
	}
	if !strings.Contains(out.String(), "Apple took the key") || strings.Contains(out.String(), body) {
		t.Errorf("the check said %q", out.String())
	}
	if got := srv.Notices(); len(got) != 1 || got[0].Host != notify.HostDevelopment {
		t.Errorf("the check sent %+v, want one request to the sandbox", got)
	}
	// A service that does not know the key: refused, and said so.
	_, otherPub, _ := apnstest.NewKey()
	other := apnstest.Start(otherPub)
	defer other.Close()
	notifyReach = other.Reach()
	out.Reset()
	if err := runNotify(in, []string{"key", "--check"}, &out); err == nil || !strings.Contains(out.String(), "Apple refused the key") {
		t.Errorf("a refused key: %q, %v", out.String(), err)
	}
	if err := runNotify(in, []string{"key"}, &out); err != errNotifyUsage {
		t.Errorf("a short command answered %v", err)
	}
}
