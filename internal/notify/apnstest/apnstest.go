// Package apnstest is a stand-in for Apple's push service, served on this
// machine over HTTP/2 and TLS, for the tests and verify. It is never part
// of the server Keystone ships.
//
// A notifier given its Reach still addresses Apple's hosts; only the
// connection comes here. The stand-in keeps every notice it takes, checks
// each provider token against the key it was given, and answers as Apple
// does: 200, 400 BadDeviceToken, 403 for a token that does not verify, and
// 410 Unregistered for a device made gone.
package apnstest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"keystone/internal/notify"
)

// Notice is one request the stand-in took.
type Notice struct {
	// Host is the host the request named: one of Apple's.
	Host     string
	Proto    string
	Token    string
	Topic    string
	PushType string
	Collapse string
	KeyID    string
	TeamID   string
	Payload  map[string]any
	Raw      string
	// Status is what the stand-in answered.
	Status int
}

// Server is the stand-in.
type Server struct {
	srv *httptest.Server
	pub *ecdsa.PublicKey

	mu       sync.Mutex
	notices  []Notice
	gone     map[string]bool
	tokens   map[string]int // provider token: times used
	expireOn int            // answer ExpiredProviderToken to this many next requests
}

// NewKey makes an invented P-256 key, as a .p8 file's text, for a check.
// Nothing keeps it.
func NewKey() (p8 string, pub *ecdsa.PublicKey, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return "", nil, err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), &priv.PublicKey, nil
}

// Start serves a stand-in that takes tokens signed by the key whose public
// half is pub.
func Start(pub *ecdsa.PublicKey) *Server {
	s := &Server{pub: pub, gone: map[string]bool{}, tokens: map[string]int{}}
	s.srv = httptest.NewUnstartedServer(http.HandlerFunc(s.serve))
	s.srv.EnableHTTP2 = true
	s.srv.StartTLS()
	return s
}

// Close stops the stand-in.
func (s *Server) Close() { s.srv.Close() }

// Reach is what a notifier is given so its connections come here.
func (s *Server) Reach() *notify.Reach {
	pool := x509.NewCertPool()
	pool.AddCert(s.srv.Certificate())
	addr := s.srv.Listener.Addr().String()
	return &notify.Reach{
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
		Roots:      pool,
		ServerName: "example.com", // the name httptest's certificate is for
	}
}

// Gone makes a device token one Apple says is gone: 410 Unregistered.
func (s *Server) Gone(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone[strings.ToLower(token)] = true
}

// ExpireNext answers the next n requests with 403 ExpiredProviderToken.
func (s *Server) ExpireNext(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireOn = n
}

// Notices returns every request taken so far.
func (s *Server) Notices() []Notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Notice(nil), s.notices...)
}

// ProviderTokens is how many different provider tokens were used.
func (s *Server) ProviderTokens() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.tokens)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
	n := Notice{
		Host: r.Host, Proto: r.Proto, Token: strings.TrimPrefix(r.URL.Path, "/3/device/"),
		Topic: r.Header.Get("apns-topic"), PushType: r.Header.Get("apns-push-type"), Collapse: r.Header.Get("apns-collapse-id"), Raw: string(raw),
	}
	json.Unmarshal(raw, &n.Payload)
	answer := func(status int, reason string) {
		n.Status = status
		s.mu.Lock()
		s.notices = append(s.notices, n)
		s.mu.Unlock()
		w.Header().Set("apns-id", "00000000-0000-4000-8000-000000000001")
		if reason == "" {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{"reason": reason, "timestamp": time.Now().UnixMilli()})
	}
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/3/device/") {
		answer(http.StatusNotFound, "BadPath")
		return
	}
	bearer, ok := strings.CutPrefix(r.Header.Get("authorization"), "bearer ")
	if !ok {
		answer(http.StatusForbidden, "MissingProviderToken")
		return
	}
	keyID, teamID, _, err := notify.VerifyToken(bearer, s.pub)
	if err != nil {
		answer(http.StatusForbidden, "InvalidProviderToken")
		return
	}
	n.KeyID, n.TeamID = keyID, teamID
	s.mu.Lock()
	s.tokens[bearer]++
	expire := s.expireOn > 0
	if expire {
		s.expireOn--
	}
	gone := s.gone[strings.ToLower(n.Token)]
	s.mu.Unlock()
	switch {
	case expire:
		answer(http.StatusForbidden, "ExpiredProviderToken")
	case gone:
		answer(http.StatusGone, "Unregistered")
	case strings.Trim(n.Token, "0") == "":
		answer(http.StatusBadRequest, "BadDeviceToken")
	case n.Topic == "":
		answer(http.StatusBadRequest, "MissingTopic")
	default:
		answer(http.StatusOK, "")
	}
}
