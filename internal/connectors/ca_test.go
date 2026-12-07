package connectors

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A connector with a certificate authority of its own reaches a server
// whose certificate that authority signed, and one without it does not;
// what is not a certificate authority's certificate is refused when the
// connector is saved (decision 1025).
func TestAConnectorTrustsItsOwnCertificateAuthority(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("reached")) }))
	defer srv.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	url := srv.URL + "/mcp"
	o := options(t)

	with, err := o.clientFor(Connector{Local: true, URL: url, CA: ca})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := with.Get(url)
	if err != nil {
		t.Fatalf("the connector's own authority was not trusted: %v", err)
	}
	resp.Body.Close()
	without, _ := o.clientFor(Connector{Local: true, URL: url})
	if resp, err := without.Get(url); err == nil {
		resp.Body.Close()
		t.Error("a server the computer does not trust was reached with no authority of the connector's own")
	}

	if err := Check(Connector{Name: "pippin", Transport: TransportHTTP, URL: url, Local: true, CA: ca}); err != nil {
		t.Errorf("a good authority was refused: %v", err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(key)
	for what, c := range map[string]Connector{
		"a private key":          {CA: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))},
		"text that is not PEM":   {CA: "not a certificate"},
		"an http address":        {CA: ca, URL: "http://localhost:8790/mcp"},
		"a certificate and junk": {CA: ca + "\njunk"},
	} {
		c.Name, c.Transport, c.Local = "pippin", TransportHTTP, true
		if c.URL == "" {
			c.URL = url
		}
		if err := Check(c); err == nil {
			t.Errorf("an authority with %s was taken", what)
		}
	}
	if err := Check(Connector{Name: "pippin", Transport: TransportStdio, Command: "pippin", CA: ca}); err == nil {
		t.Error("a stdio connector was given an authority")
	}
}

// The authority is kept with the connector, and changing it lets go of
// what the connector listed, as changing its address does.
func TestTheAuthorityIsKept(t *testing.T) {
	s, _ := stores(t)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))
	c := Connector{Name: "pippin", Transport: TransportHTTP, URL: "https://mini.local:8790/mcp", Local: true, CA: ca, Enabled: true, Outside: true}
	if _, err := Add(bg(), s, c, ByPerson, 20); err != nil {
		t.Fatal(err)
	}
	k, err := Get(bg(), s, "pippin")
	if err != nil || k.CA != strings.TrimSpace(ca) {
		t.Fatalf("the authority was not kept: %v", err)
	}
	if err := SaveTools(bg(), s, "pippin", nil, "", 10); err != nil {
		t.Fatal(err)
	}
	c.CA = ""
	if _, err := Replace(bg(), s, c); err != nil {
		t.Fatal(err)
	}
	if k, _ := Get(bg(), s, "pippin"); k.CA != "" || !k.Listed.IsZero() {
		t.Errorf("after the authority was taken away the connector is %+v", k)
	}
}
