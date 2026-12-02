// Package access checks the signed token Cloudflare Access puts on a
// request it has let through (P2-06), so that a person who has passed
// Access can be signed in to Keystone without a second card.
//
// Access signs a token for each person it lets in and sends it to the
// origin in the Cf-Access-Jwt-Assertion header, and to the browser as the
// CF_Authorization cookie. A Verifier checks one: its signature against
// the team's public keys, which it fetches from the team domain and keeps,
// then who issued it, which application it is for, and when it ends. Only
// then is the email it carries believed. The plain
// Cf-Access-Authenticated-User-Email header is never read: anyone who can
// reach Keystone without passing Cloudflare can write it.
//
// This package knows nothing of tenants or sessions. It answers one
// question, whose token this is, and internal/api does the rest. It reads
// no setting: its callers pass the values in. Standard library only.
package access

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Header and Cookie are where Access puts its token. The header is
	// read first: Cloudflare sets it on every request it passes on, and
	// says the cookie is not sure to arrive.
	Header = "Cf-Access-Jwt-Assertion"
	Cookie = "CF_Authorization"

	// certsPath is where a team's public keys are, on its team domain.
	certsPath = "/cdn-cgi/access/certs"

	// These bound what is read. They are limits on input, not choices
	// about sign-in, so they are not settings.
	maxTokenBytes = 16 << 10
	maxKeysBytes  = 1 << 20
	minKeyBits    = 2048
)

var (
	// ErrNoToken is a request that carries no Access token.
	ErrNoToken = errors.New("the request carries no Cloudflare Access token")
	// ErrRefused is a token that is not a good proof. It wraps the reason,
	// which is for the server's log and not for the person at the door.
	ErrRefused = errors.New("the Cloudflare Access token was refused")
	// ErrKeys is the team's public keys not being there to check with. It
	// says nothing about the token.
	ErrKeys = errors.New("the Cloudflare Access keys could not be read")
)

// Options are the values someone might change. Each is a setting in
// settings/core.json under "signin.access".
type Options struct {
	// Enabled is the switch, signin.access. It is off as shipped.
	Enabled bool
	// TeamDomain is the Access team's own host, such as
	// example-team.cloudflareaccess.com: where its keys are fetched from,
	// and, with https:// in front, who must have issued a token.
	TeamDomain string
	// Audience is the Access application's audience tag. A token for any
	// other application of the same team is refused.
	Audience string
	// KeysCache is how long fetched keys are used before they are fetched
	// again. Keys older than this are not used at all.
	KeysCache time.Duration
	// KeysRetryAfter is the least time between two fetches: after one
	// that failed, and before another for a key the last one did not hold.
	KeysRetryAfter time.Duration
	// KeysTimeout is how long one fetch may take.
	KeysTimeout time.Duration
	// ClockLeeway is how far this machine's clock and Cloudflare's may
	// differ when a token's times are checked.
	ClockLeeway time.Duration
	// SignOutPath is where the page goes after signing out of Keystone, so
	// Cloudflare's session ends too. Empty sends it nowhere.
	SignOutPath string
}

// ReadOptions builds the options from wherever setting values are kept.
// get returns the value for a setting's key. A team domain is tidied: a
// pasted https:// and a closing slash are dropped.
func ReadOptions(get func(key string) (string, bool)) (Options, error) {
	var o Options
	var err error
	read := func(key string, into any) {
		if err != nil {
			return
		}
		v, ok := get(key)
		if !ok {
			err = fmt.Errorf("the %s setting is missing", key)
			return
		}
		switch p := into.(type) {
		case *bool:
			*p, err = strconv.ParseBool(v)
		case *time.Duration:
			*p, err = time.ParseDuration(v)
		case *string:
			*p = strings.TrimSpace(v)
		}
		if err != nil {
			err = fmt.Errorf("%s: %w", key, err)
		}
	}
	read("signin.access", &o.Enabled)
	read("signin.access_team_domain", &o.TeamDomain)
	read("signin.access_audience", &o.Audience)
	read("signin.access_keys_cache", &o.KeysCache)
	read("signin.access_keys_retry_after", &o.KeysRetryAfter)
	read("signin.access_keys_timeout", &o.KeysTimeout)
	read("signin.access_clock_leeway", &o.ClockLeeway)
	read("signin.access_sign_out_path", &o.SignOutPath)
	if err != nil {
		return Options{}, err
	}
	o.TeamDomain = tidyDomain(o.TeamDomain)
	switch {
	case o.KeysCache <= 0:
		return Options{}, errors.New("signin.access_keys_cache must be longer than nothing")
	case o.KeysRetryAfter <= 0:
		return Options{}, errors.New("signin.access_keys_retry_after must be longer than nothing")
	case o.KeysTimeout <= 0:
		return Options{}, errors.New("signin.access_keys_timeout must be longer than nothing")
	case o.ClockLeeway < 0:
		return Options{}, errors.New("signin.access_clock_leeway cannot be negative")
	case o.SignOutPath != "" && !pathShape.MatchString(o.SignOutPath):
		return Options{}, errors.New("signin.access_sign_out_path is a path on this site, such as /cdn-cgi/access/logout, or empty")
	}
	return o, nil
}

var (
	// domainShape is a host name, with a port for a team served on this
	// machine in a test. It is never an address with a path or a scheme.
	domainShape = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)
	// pathShape is a path on this site and nothing else: one slash, then
	// no second slash or backslash that would make a browser leave the site.
	pathShape = regexp.MustCompile(`^/[A-Za-z0-9._~-][A-Za-z0-9._~/-]*$`)
)

func tidyDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(d, "https://")
	return strings.TrimRight(d, "/")
}

// Ready says why sign-in through Access cannot run with these options, or
// nil when it can. A switch that is on with a value missing is not a
// reason to stop the server: the caller notes it and leaves Access off.
func (o Options) Ready() error {
	switch {
	case !o.Enabled:
		return errors.New("signin.access is off")
	case o.TeamDomain == "":
		return errors.New("signin.access_team_domain is empty")
	case !domainShape.MatchString(o.TeamDomain):
		return errors.New("signin.access_team_domain is not a host name, such as example-team.cloudflareaccess.com")
	case o.Audience == "":
		return errors.New("signin.access_audience is empty")
	case strings.ContainsAny(o.Audience, " \t\r\n"):
		return errors.New("signin.access_audience has a space in it")
	}
	return nil
}

// Identity is what a verified token says.
type Identity struct {
	// Email is the person Access let in, in lower case.
	Email string
	// Subject is Access's own id for that person.
	Subject string
	// Issued and Expires are the token's own times.
	Issued  time.Time
	Expires time.Time
}

// Verifier checks tokens for one Access application. It keeps the team's
// public keys between calls. Make one with New.
type Verifier struct {
	o Options
	// Client fetches the keys. A test gives one that trusts its own
	// server; New's follows no redirect, so keys come from the team
	// domain and nowhere else.
	Client *http.Client
	// Now is the clock. Tests move it.
	Now func() time.Time

	mu      sync.Mutex
	keys    map[string]*rsa.PublicKey
	fetched time.Time // when keys were last fetched well
	tried   time.Time // when a fetch was last tried
}

// New returns a verifier for the options, or the reason there cannot be
// one: Options.Ready's.
func New(o Options) (*Verifier, error) {
	o.TeamDomain = tidyDomain(o.TeamDomain)
	if err := o.Ready(); err != nil {
		return nil, err
	}
	return &Verifier{
		o: o,
		Client: &http.Client{
			Timeout:       o.KeysTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		Now: func() time.Time { return time.Now().UTC() },
	}, nil
}

// Options returns what the verifier runs with.
func (v *Verifier) Options() Options { return v.o }

// Issuer is who must have signed a token: the team domain as a URL.
func (v *Verifier) Issuer() string { return "https://" + v.o.TeamDomain }

// TokenOf returns the Access token a request carries, or "". It reads the
// header and, when that is absent, the cookie, and nothing else: the
// header that names an email in plain text is never looked at.
func TokenOf(r *http.Request) string {
	if t := strings.TrimSpace(r.Header.Get(Header)); t != "" {
		return t
	}
	if c, err := r.Cookie(Cookie); err == nil {
		return strings.TrimSpace(c.Value)
	}
	return ""
}

type tokenHead struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type tokenClaims struct {
	Aud   audience `json:"aud"`
	Iss   string   `json:"iss"`
	Exp   *float64 `json:"exp"`
	Nbf   *float64 `json:"nbf"`
	Iat   *float64 `json:"iat"`
	Email string   `json:"email"`
	Sub   string   `json:"sub"`
	Type  string   `json:"type"`
}

// audience reads the aud claim, which is a list or one string.
type audience []string

func (a *audience) UnmarshalJSON(raw []byte) error {
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil {
		*a = many
		return nil
	}
	var one string
	if err := json.Unmarshal(raw, &one); err != nil {
		return err
	}
	*a = []string{one}
	return nil
}

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}

// Verify checks one token and returns whose it is. An empty token is
// ErrNoToken. A token that is not a good proof is ErrRefused, wrapping the
// reason. Keys that could not be fetched are ErrKeys.
//
// The signature is checked before anything the token says is believed,
// and only RS256 is taken, so a token cannot choose a weaker check for
// itself. Then: the issuer is this team, the audience holds this
// application's tag, the token has not ended and has begun, it is an
// application's token and not the team's own, and it names an email.
func (v *Verifier) Verify(ctx context.Context, token string) (Identity, error) {
	if token == "" {
		return Identity{}, ErrNoToken
	}
	if len(token) > maxTokenBytes {
		return Identity{}, refuse("it is longer than a token is")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, refuse("it is not in three parts")
	}
	var head tokenHead
	if err := decodePart(parts[0], &head); err != nil {
		return Identity{}, refuse("its header cannot be read")
	}
	if head.Alg != "RS256" {
		return Identity{}, refuse("it is signed with %.20q, and Access signs with RS256", head.Alg)
	}
	if head.Kid == "" {
		return Identity{}, refuse("it does not name its key")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Identity{}, refuse("its signature cannot be read")
	}
	key, err := v.key(ctx, head.Kid)
	if err != nil {
		return Identity{}, err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		return Identity{}, refuse("its signature does not match the team's key")
	}

	var c tokenClaims
	if err := decodePart(parts[1], &c); err != nil {
		return Identity{}, refuse("its claims cannot be read")
	}
	now, leeway := v.Now(), v.o.ClockLeeway
	switch {
	case c.Iss != v.Issuer():
		return Identity{}, refuse("it was issued by another team")
	case !contains(c.Aud, v.o.Audience):
		return Identity{}, refuse("it is for another application")
	case c.Exp == nil:
		return Identity{}, refuse("it does not say when it ends")
	case !now.Before(unix(*c.Exp).Add(leeway)):
		return Identity{}, refuse("it has expired")
	case c.Nbf != nil && now.Add(leeway).Before(unix(*c.Nbf)):
		return Identity{}, refuse("it is not yet in force")
	case c.Iat != nil && now.Add(leeway).Before(unix(*c.Iat)):
		return Identity{}, refuse("it says it was issued in the future")
	case c.Type != "" && c.Type != "app":
		return Identity{}, refuse("it is not an application's token")
	}
	email := strings.ToLower(strings.TrimSpace(c.Email))
	if at := strings.IndexByte(email, '@'); at < 1 || at == len(email)-1 {
		// A service token carries no email: it is a program, not a person.
		return Identity{}, refuse("it names no person")
	}
	id := Identity{Email: email, Subject: c.Sub, Expires: unix(*c.Exp)}
	if c.Iat != nil {
		id.Issued = unix(*c.Iat)
	}
	return id, nil
}

func decodePart(part string, into any) error {
	raw, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

func contains(list []string, want string) bool {
	for _, have := range list {
		if have == want {
			return true
		}
	}
	return false
}

func unix(seconds float64) time.Time { return time.Unix(int64(seconds), 0).UTC() }

// key returns the team's public key with this id. Kept keys are used for
// Options.KeysCache and then fetched again; older ones are never used, so
// a key the team has taken away stops working here within that time even
// when the fetch fails. A key id the kept set does not hold sets off one
// fetch, since the team may have rotated its keys. Fetches are at least
// Options.KeysRetryAfter apart, so tokens that name keys nobody has cannot
// make Keystone call out for each one.
func (v *Verifier) key(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.Now()
	fresh := v.keys != nil && now.Sub(v.fetched) < v.o.KeysCache
	if fresh {
		if k, ok := v.keys[kid]; ok {
			return k, nil
		}
	}
	if !v.tried.IsZero() && now.Sub(v.tried) < v.o.KeysRetryAfter {
		if fresh {
			return nil, refuse("it names a key the team does not have")
		}
		return nil, fmt.Errorf("%w: the last try failed, and the next is not due yet", ErrKeys)
	}
	v.tried = now
	keys, err := v.fetch(ctx)
	if err != nil {
		if !fresh {
			v.keys = nil
		}
		return nil, fmt.Errorf("%w: %v", ErrKeys, err)
	}
	v.keys, v.fetched = keys, now
	if k, ok := keys[kid]; ok {
		return k, nil
	}
	return nil, refuse("it names a key the team does not have")
}

// fetch reads the team's public keys from its team domain.
func (v *Verifier) fetch(ctx context.Context) (map[string]*rsa.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, v.o.KeysTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.Issuer()+certsPath, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	res, err := v.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the team domain answered %d", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxKeysBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxKeysBytes {
		return nil, errors.New("the team domain's answer is too large to be its keys")
	}
	return readKeys(raw)
}

// readKeys reads the keys endpoint's answer: {"keys": [...]}, each a JSON
// Web Key. Only RSA signing keys of 2048 bits or more are kept.
func readKeys(raw []byte) (map[string]*rsa.PublicKey, error) {
	var body struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Use string `json:"use"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, errors.New("the team domain's answer is not its keys")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range body.Keys {
		if k.Kid == "" || k.Kty != "RSA" || (k.Use != "" && k.Use != "sig") {
			continue
		}
		n, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		e, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil || len(e) == 0 || len(e) > 4 {
			continue
		}
		exp := 0
		for _, b := range e {
			exp = exp<<8 | int(b)
		}
		key := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: exp}
		if key.N.BitLen() < minKeyBits || exp < 3 || exp%2 == 0 {
			continue
		}
		keys[k.Kid] = key
	}
	if len(keys) == 0 {
		return nil, errors.New("the team domain's answer holds no key that can be used")
	}
	return keys, nil
}
