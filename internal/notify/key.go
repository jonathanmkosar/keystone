package notify

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"keystone/internal/secrets"
	"keystone/internal/tenant"
)

// The install's APNs key is three secrets in the install vault
// (data/admin/secrets.bin), stored by `tools/tenant notify key`. The key
// itself never leaves the vault but to sign a token, and nothing prints or
// logs it.
const (
	SecretKey    = "notify.apns_key"
	SecretKeyID  = "notify.apns_key_id"
	SecretTeamID = "notify.apns_team_id"
)

// idShape is a key id or a team id as Apple gives them: ten capitals and
// digits.
var idShape = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// ErrNoKey says the install has no APNs key yet.
var ErrNoKey = errors.New("the install has no APNs key: run tools/tenant notify key")

// ParseKey reads a .p8 file's text, a key id and a team id, and checks
// them: the key is an ECDSA P-256 private key in PKCS#8, and the ids are
// Apple's shape. An error never quotes the key.
func ParseKey(p8, keyID, teamID string) (Key, error) {
	keyID, teamID = strings.TrimSpace(keyID), strings.TrimSpace(teamID)
	if !idShape.MatchString(keyID) {
		return Key{}, errors.New("the key id is ten capital letters and digits, as the Apple Developer site shows it")
	}
	if !idShape.MatchString(teamID) {
		return Key{}, errors.New("the team id is ten capital letters and digits, as the Apple Developer site shows it")
	}
	block, _ := pem.Decode([]byte(p8))
	if block == nil || block.Type != "PRIVATE KEY" {
		return Key{}, errors.New("the file is not a .p8 key: it holds no PRIVATE KEY block")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return Key{}, errors.New("the .p8 key does not read as a PKCS#8 private key")
	}
	priv, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || priv.Curve != elliptic.P256() {
		return Key{}, errors.New("the .p8 key is not an ECDSA P-256 key, as Apple's push keys are")
	}
	clean := string(pem.EncodeToMemory(block))
	return Key{ID: keyID, TeamID: teamID, pem: clean, priv: priv}, nil
}

// StoreKey keeps a checked key in the install vault, in place of any
// before it.
func StoreKey(in *tenant.Install, k Key) error {
	if k.priv == nil {
		return errors.New("the key was not read")
	}
	if err := os.MkdirAll(in.AdminFolder(), 0o700); err != nil {
		return err
	}
	v := in.InstallVault()
	if err := v.Set(SecretKey, k.pem); err != nil {
		return err
	}
	if err := v.Set(SecretKeyID, k.ID); err != nil {
		return err
	}
	return v.Set(SecretTeamID, k.TeamID)
}

// LoadKey reads the install's key from its vault. ErrNoKey says there is
// none.
func LoadKey(in *tenant.Install) (Key, error) {
	v := in.InstallVault()
	get := func(name string) (string, bool, error) { return v.Get(name) }
	p8, ok, err := get(SecretKey)
	if err != nil {
		return Key{}, err
	}
	if !ok {
		return Key{}, ErrNoKey
	}
	keyID, ok1, err := get(SecretKeyID)
	if err != nil {
		return Key{}, err
	}
	teamID, ok2, err := get(SecretTeamID)
	if err != nil {
		return Key{}, err
	}
	if !ok1 || !ok2 {
		return Key{}, ErrNoKey
	}
	return ParseKey(p8, keyID, teamID)
}

// HasKey reports whether the install has a key that reads.
func HasKey(in *tenant.Install) bool {
	_, err := LoadKey(in)
	return err == nil
}

// RemoveKey takes the install's key out of its vault.
func RemoveKey(v *secrets.Vault) error {
	for _, name := range []string{SecretKey, SecretKeyID, SecretTeamID} {
		if err := v.Delete(name); err != nil {
			return err
		}
	}
	return nil
}

// checkToken is the device token the key check sends to: no device has
// it, so nothing reaches a phone.
const checkToken = "0000000000000000000000000000000000000000000000000000000000000000"

// Check is what Apple's sandbox said of the key.
type Check struct {
	// Accepted says Apple took the signed token: it answered about the
	// device, which no phone has, and not about the token.
	Accepted bool
	Answer   Answer
	// Words say it in a sentence for the owner.
	Words string
}

// CheckKey signs a token with the key and asks Apple's sandbox host
// whether it is accepted, sending to a device token no phone has, so no
// notice is sent. topic is the app's bundle id, or empty. reach is nil
// but for a check's stand-in.
func CheckKey(ctx context.Context, k Key, topic string, reach *Reach, timeout time.Duration) (Check, error) {
	token, err := signToken(k, time.Now())
	if err != nil {
		return Check{}, err
	}
	client := newClient(reach, timeout)
	defer client.CloseIdleConnections()
	a, err := push(ctx, client, token, Push{
		Environment: EnvDevelopment, Token: checkToken, Topic: topic, Background: true,
		Payload: []byte(`{"aps":{"content-available":1}}`),
	})
	if err != nil {
		return Check{}, err
	}
	c := Check{Answer: a}
	switch {
	case a.Status == http.StatusForbidden:
		c.Words = fmt.Sprintf("Apple refused the key (%s): check the key id, the team id and that the key has Apple Push Notifications service enabled.", orStatus(a))
	case a.Reason == "TopicDisallowed":
		c.Words = "Apple took the key, and says the app's bundle id is not one this key's team may send to."
	case a.Status == http.StatusBadRequest || a.Status == http.StatusGone || a.Status == http.StatusOK:
		c.Accepted = true
		c.Words = fmt.Sprintf("Apple took the key: it answered about the device (%s), which no phone has, and sent nothing.", orStatus(a))
	default:
		c.Words = fmt.Sprintf("Apple's sandbox answered %s, which says nothing of the key: try again later.", orStatus(a))
	}
	return c, nil
}

func orStatus(a Answer) string {
	if a.Reason != "" {
		return a.Reason
	}
	return fmt.Sprintf("status %d", a.Status)
}
