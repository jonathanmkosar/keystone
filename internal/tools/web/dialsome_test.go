package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// DialSome connects a name that has a home address and a public one to its
// home address, where Dial refuses the name; a name with no allowed
// address is still refused (decision 1025).
func TestDialSomeLeavesOutTheAddressesItMayNotUse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("reached")) }))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	home := func(a netip.Addr) bool { return a.IsLoopback() }
	lookup := func(_ context.Context, host string) ([]netip.Addr, error) {
		switch host {
		case "mini.example":
			return []netip.Addr{netip.MustParseAddr("2001:db8::7"), netip.MustParseAddr("127.0.0.1")}, nil
		case "away.example":
			return []netip.Addr{netip.MustParseAddr("93.184.215.14")}, nil
		}
		return nil, errors.New("no such host")
	}
	some := fetcher{timeout: time.Second, allow: home, lookup: lookup, some: true}
	conn, err := some.dial(context.Background(), "tcp", net.JoinHostPort("mini.example", port))
	if err != nil {
		t.Fatalf("a name with a home address was not reached by it: %v", err)
	}
	conn.Close()
	var np ErrNotPublic
	if _, err := some.dial(context.Background(), "tcp", net.JoinHostPort("away.example", port)); !errors.As(err, &np) {
		t.Errorf("a name with no home address gave %v", err)
	}
	all := fetcher{timeout: time.Second, allow: home, lookup: lookup}
	if _, err := all.dial(context.Background(), "tcp", net.JoinHostPort("mini.example", port)); !errors.As(err, &np) {
		t.Errorf("Dial took a name with an address it may not use: %v", err)
	}
}
