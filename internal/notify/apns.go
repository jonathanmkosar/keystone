package notify

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// Apple's push service (APNs). Keystone sends to these two hosts and to no
// other: the URL of every notice is made here from one of them, and the
// sender refuses a request whose host is anything else. A check's stand-in
// is reached by the connection, never by the address (Reach).
const (
	// HostProduction is Apple's push service for an app built for the App
	// Store or TestFlight.
	HostProduction = "api.push.apple.com"
	// HostDevelopment is Apple's sandbox, for an app built from Xcode.
	HostDevelopment = "api.sandbox.push.apple.com"
)

// The two environments a device may be built for.
const (
	EnvProduction  = "production"
	EnvDevelopment = "development"
)

// tokenRenew is how old an install's signed token may grow before a new
// one is made. Apple refuses a token older than an hour and one renewed
// more often than every twenty minutes; this is Apple's rule, not a choice.
const tokenRenew = 50 * time.Minute

// HostFor returns Apple's host for an environment, and an error for
// anything else.
func HostFor(environment string) (string, error) {
	switch environment {
	case EnvProduction:
		return HostProduction, nil
	case EnvDevelopment:
		return HostDevelopment, nil
	}
	return "", fmt.Errorf("%q is not an environment: production or development", environment)
}

// appleHost reports whether host is one of Apple's two.
func appleHost(host string) bool { return host == HostProduction || host == HostDevelopment }

// Reach is how a connection to Apple's host is made, for a check's
// stand-in on this machine (notify/apnstest). The address of every notice
// stays Apple's; only the connection goes elsewhere. Nil means the
// network, with the system's roots.
type Reach struct {
	// Dial opens the connection the request goes over, whatever host it
	// names.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// Roots are the certificates the stand-in's is checked against, and
	// ServerName the name it is checked for.
	Roots      *x509.CertPool
	ServerName string
}

// newClient is the HTTP/2-only client a notifier sends with.
func newClient(reach *Reach, timeout time.Duration) *http.Client {
	tr := &http.Transport{
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: timeout,
		IdleConnTimeout:     10 * time.Minute,
		Proxy:               nil, // straight to Apple: a proxy from the environment is not asked
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP2(true) // APNs speaks HTTP/2 alone
	tr.Protocols = protocols
	if reach != nil {
		tr.DialContext = reach.Dial
		tr.TLSClientConfig.RootCAs = reach.Roots
		tr.TLSClientConfig.ServerName = reach.ServerName
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		// Apple's service does not redirect; a redirect is refused, so a
		// notice can never be sent on to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("apns: a redirect is refused") },
	}
}

// Key is the install's APNs key: the .p8 key Apple gave, its key id and
// the team id. It is kept in the install vault and never logged.
type Key struct {
	ID     string
	TeamID string
	pem    string
	priv   *ecdsa.PrivateKey
}

// signer keeps the install's signed token, and makes a new one when the
// key changes or the token grows old.
type signer struct {
	mu    sync.Mutex
	sum   [32]byte
	token string
	made  time.Time
}

// tokenFor returns a signed token for the key, made at most tokenRenew ago.
// fresh asks for a new one, after Apple said the last had expired.
func (sg *signer) tokenFor(k Key, now time.Time, fresh bool) (string, error) {
	sum := sha256.Sum256([]byte(k.ID + "\x00" + k.TeamID + "\x00" + k.pem))
	sg.mu.Lock()
	defer sg.mu.Unlock()
	if !fresh && sg.token != "" && sg.sum == sum && now.Sub(sg.made) < tokenRenew && !now.Before(sg.made) {
		return sg.token, nil
	}
	tok, err := signToken(k, now)
	if err != nil {
		return "", err
	}
	sg.sum, sg.token, sg.made = sum, tok, now
	return tok, nil
}

// signToken signs Apple's provider token: an ES256 JWT whose header names
// the key and whose claims are the team and when it was made.
func signToken(k Key, now time.Time) (string, error) {
	if k.priv == nil {
		return "", errors.New("apns: no key")
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": k.ID})
	claims, _ := json.Marshal(map[string]any{"iss": k.TeamID, "iat": now.Unix()})
	enc := base64.RawURLEncoding
	unsigned := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, digest[:])
	if err != nil {
		return "", fmt.Errorf("apns: signing the token: %w", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return unsigned + "." + enc.EncodeToString(sig), nil
}

// VerifyToken checks a token signToken made against a public key, for a
// stand-in and the tests: its header, its claims and its signature.
func VerifyToken(token string, pub *ecdsa.PublicKey) (keyID, teamID string, issued time.Time, err error) {
	parts := bytes.Split([]byte(token), []byte("."))
	if len(parts) != 3 {
		return "", "", time.Time{}, errors.New("not three parts")
	}
	enc := base64.RawURLEncoding
	var header struct{ Alg, Kid string }
	var claims struct {
		Iss string
		Iat int64
	}
	raw, err := enc.DecodeString(string(parts[0]))
	if err != nil || json.Unmarshal(raw, &header) != nil || header.Alg != "ES256" {
		return "", "", time.Time{}, errors.New("the header is not ES256")
	}
	if raw, err = enc.DecodeString(string(parts[1])); err != nil || json.Unmarshal(raw, &claims) != nil {
		return "", "", time.Time{}, errors.New("the claims do not read")
	}
	sig, err := enc.DecodeString(string(parts[2]))
	if err != nil || len(sig) != 64 {
		return "", "", time.Time{}, errors.New("the signature is not 64 bytes")
	}
	digest := sha256.Sum256(append(append(parts[0], '.'), parts[1]...))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(pub, digest[:], r, s) {
		return "", "", time.Time{}, errors.New("the signature does not verify")
	}
	return header.Kid, claims.Iss, time.Unix(claims.Iat, 0), nil
}

// tokenShape is a device token as Apple gives it to an app: hex digits.
var tokenShape = regexp.MustCompile(`^[0-9a-fA-F]{32,200}$`)

// topicShape is an app's bundle id.
var topicShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,154}$`)

// Push is one request to Apple's service.
type Push struct {
	Environment string
	Token       string // the device token
	Topic       string // the app's bundle id
	// Background sends a silent push (the key check's); otherwise an alert.
	Background bool
	// CollapseID makes a later notice of the same chat replace an earlier
	// one on the phone.
	CollapseID string
	Payload    []byte
}

// Answer is what Apple's service answered.
type Answer struct {
	Status int    `json:"status"`
	Reason string `json:"reason,omitempty"`
	// ID is the apns-id Apple gave the notice.
	ID string `json:"apns_id,omitempty"`
}

// Gone reports that Apple says the device will not take notices again:
// the app was removed, or the token was never a token for this topic.
func (a Answer) Gone() bool {
	return a.Status == http.StatusGone || a.Reason == "BadDeviceToken" || a.Reason == "Unregistered" || a.Reason == "DeviceTokenNotForTopic"
}

// expired reports that Apple refused the provider token as too old.
func (a Answer) expired() bool {
	return a.Status == http.StatusForbidden && a.Reason == "ExpiredProviderToken"
}

// push sends one request to Apple's host for its environment. An error is
// a request that got no answer; an answer that refuses is not an error.
func push(ctx context.Context, client *http.Client, providerToken string, p Push) (Answer, error) {
	host, err := HostFor(p.Environment)
	if err != nil {
		return Answer{}, err
	}
	if !tokenShape.MatchString(p.Token) {
		return Answer{}, errors.New("apns: the device token is not a token")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+"/3/device/"+p.Token, bytes.NewReader(p.Payload))
	if err != nil {
		return Answer{}, err
	}
	if req.URL.Scheme != "https" || !appleHost(req.URL.Host) {
		return Answer{}, errors.New("apns: only Apple's push service is sent to")
	}
	req.Header.Set("authorization", "bearer "+providerToken)
	req.Header.Set("content-type", "application/json")
	if p.Topic != "" {
		req.Header.Set("apns-topic", p.Topic)
	}
	if p.Background {
		req.Header.Set("apns-push-type", "background")
		req.Header.Set("apns-priority", "5")
	} else {
		req.Header.Set("apns-push-type", "alert")
		req.Header.Set("apns-priority", "10")
	}
	if p.CollapseID != "" {
		req.Header.Set("apns-collapse-id", p.CollapseID)
	}
	// A notice that cannot reach the phone within a day is not worth
	// reaching it later.
	req.Header.Set("apns-expiration", fmt.Sprint(time.Now().Add(24*time.Hour).Unix()))
	res, err := client.Do(req)
	if err != nil {
		return Answer{}, scrubbed(err, providerToken, p.Token)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	a := Answer{Status: res.StatusCode, ID: res.Header.Get("apns-id")}
	if res.StatusCode != http.StatusOK {
		var why struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(body, &why) == nil && reasonShape.MatchString(why.Reason) {
			a.Reason = why.Reason
		}
	}
	return a, nil
}

// reasonShape is a reason as Apple gives one: one word. Anything else is
// not passed on.
var reasonShape = regexp.MustCompile(`^[A-Za-z]{1,64}$`)

// scrubbed is an error with no part of the provider token or the device
// token in it: a URL error quotes the address, which holds the device
// token.
func scrubbed(err error, secrets ...string) error {
	text := err.Error()
	for _, s := range secrets {
		if s != "" {
			text = string(bytes.ReplaceAll([]byte(text), []byte(s), []byte("[withheld]")))
		}
	}
	return errors.New(text)
}
