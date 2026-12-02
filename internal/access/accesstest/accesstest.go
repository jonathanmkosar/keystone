// Package accesstest is a stand-in for a Cloudflare Access team, for
// tests and for verify: a signing key made on the spot, a keys endpoint
// served over HTTPS on this machine, and tokens signed the way Access
// signs them. Nothing here is a real team, a real audience tag or a real
// person, and it is never part of the server Keystone ships.
package accesstest

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jonathanmkosar/keystone/internal/access"
)

// Audience is an invented audience tag, in the form of a real one.
const Audience = "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"

// Team is one stand-in team: its key and the server that hands out the
// public half.
type Team struct {
	// Domain is the team domain to give access.Options: this machine's
	// address and the server's port.
	Domain string
	// Fetches counts the calls the keys endpoint has answered.
	Fetches atomic.Int64
	// Down makes the keys endpoint fail, as when Cloudflare cannot be
	// reached.
	Down atomic.Bool

	key    *rsa.PrivateKey
	kid    string
	server *httptest.Server
}

// Start makes a team and serves its keys. Close it when done.
func Start() (*Team, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	t := &Team{key: key, kid: "stand-in-key-1"}
	t.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/access/certs" {
			http.NotFound(w, r)
			return
		}
		t.Fetches.Add(1)
		if t.Down.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{jwk(t.kid, &t.key.PublicKey)}})
	}))
	t.Domain = strings.TrimPrefix(t.server.URL, "https://")
	return t, nil
}

// Close stops the keys endpoint.
func (t *Team) Close() { t.server.Close() }

// Options are options that point at this team, switched on, with the
// shipped times.
func (t *Team) Options() access.Options {
	return access.Options{
		Enabled: true, TeamDomain: t.Domain, Audience: Audience,
		KeysCache: time.Hour, KeysRetryAfter: time.Minute, KeysTimeout: 5 * time.Second,
		ClockLeeway: 30 * time.Second, SignOutPath: "/cdn-cgi/access/logout",
	}
}

// Verifier returns a verifier for o whose client trusts this team's
// server.
func (t *Team) Verifier(o access.Options) (*access.Verifier, error) {
	v, err := access.New(o)
	if err != nil {
		return nil, err
	}
	client := t.server.Client()
	client.Timeout = o.KeysTimeout
	v.Client = client
	return v, nil
}

// Issuer is what this team writes in a token's iss claim.
func (t *Team) Issuer() string { return "https://" + t.Domain }

// Claims are the claims of a good application token for email, issued
// now and ending in a day, as Access makes them.
func (t *Team) Claims(email string) map[string]any {
	now := time.Now()
	return map[string]any{
		"aud":            []string{Audience},
		"email":          email,
		"exp":            now.Add(24 * time.Hour).Unix(),
		"iat":            now.Unix(),
		"nbf":            now.Unix(),
		"iss":            t.Issuer(),
		"type":           "app",
		"identity_nonce": "standin0nonce",
		"sub":            "7f6e5d4c-0000-4000-8000-00000000abcd",
		"country":        "ZZ",
	}
}

// Token signs claims with the team's key.
func (t *Team) Token(claims map[string]any) string { return sign(t.key, t.kid, "RS256", claims) }

// TokenFor is a good token for email.
func (t *Team) TokenFor(email string) string { return t.Token(t.Claims(email)) }

// TokenUnderKid signs claims with the team's key under a key id its keys
// endpoint does not list.
func (t *Team) TokenUnderKid(kid string, claims map[string]any) string {
	return sign(t.key, kid, "RS256", claims)
}

// Forged signs claims with a key the team does not have, under the
// team's own key id: what someone who knows everything but the private
// key can make.
func (t *Team) Forged(claims map[string]any) (string, error) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	return sign(other, t.kid, "RS256", claims), nil
}

// Unsigned is claims under the "none" algorithm, with no signature.
func (t *Team) Unsigned(claims map[string]any) string {
	return part(map[string]string{"alg": "none", "kid": t.kid, "typ": "JWT"}) + "." + part(claims) + "."
}

func sign(key *rsa.PrivateKey, kid, alg string, claims map[string]any) string {
	input := part(map[string]string{"alg": alg, "kid": kid, "typ": "JWT"}) + "." + part(claims)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err) // a key just made signs
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func part(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

func jwk(kid string, key *rsa.PublicKey) map[string]string {
	return map[string]string{
		"kid": kid, "kty": "RSA", "alg": "RS256", "use": "sig",
		"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
	}
}
