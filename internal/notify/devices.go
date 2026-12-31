package notify

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"keystone/internal/tenant"
)

// The rows of notify_devices, in the person's own database.

// PlatformIOS is the one platform a device may be today: the iPhone app.
const PlatformIOS = "ios"

const timeLayout = "2006-01-02T15:04:05.000Z"

func stamp(t time.Time) string { return t.UTC().Format(timeLayout) }

func parseStamp(s string) time.Time {
	t, _ := time.Parse(timeLayout, s)
	return t
}

// ErrNoDevice says the person has no device with that id.
var ErrNoDevice = errors.New("no such device")

// Device is one phone, as the routes show it. Its token is never shown:
// TokenEnd is its last six digits, so a person can tell two apart.
type Device struct {
	ID          string `json:"id"`
	Platform    string `json:"platform"`
	Environment string `json:"environment"`
	Topic       string `json:"topic"`
	Name        string `json:"name"`
	// Address is the Keystone address the phone added itself from.
	Address  string `json:"address"`
	TokenEnd string `json:"token_end"`
	// Open says the app said it is at the front, on OpenChat, within
	// notify.open_for.
	Open     bool      `json:"open"`
	OpenChat string    `json:"open_chat,omitempty"`
	Created  time.Time `json:"created"`
	Seen     time.Time `json:"seen"`
	// LastSent is when a notice last went to it, and LastOutcome how that
	// went: sent, refused or failed.
	LastSent    *time.Time `json:"last_sent,omitempty"`
	LastOutcome string     `json:"last_outcome,omitempty"`

	token   string
	appOpen bool
}

const deviceColumns = "id, token, platform, environment, topic, name, address, app_open, open_chat, created_at, seen_at, last_sent_at, last_outcome"

func scanDevice(sc interface{ Scan(...any) error }, now time.Time, openFor time.Duration) (Device, error) {
	var d Device
	var created, seen, sent string
	if err := sc.Scan(&d.ID, &d.token, &d.Platform, &d.Environment, &d.Topic, &d.Name, &d.Address, &d.appOpen, &d.OpenChat, &created, &seen, &sent, &d.LastOutcome); err != nil {
		return Device{}, err
	}
	d.Created, d.Seen = parseStamp(created), parseStamp(seen)
	if sent != "" {
		t := parseStamp(sent)
		d.LastSent = &t
	}
	if n := len(d.token); n > 6 {
		d.TokenEnd = d.token[n-6:]
	}
	d.Open = d.appOpen && now.Sub(d.Seen) < openFor
	if !d.Open {
		d.OpenChat = ""
	}
	return d, nil
}

// Devices lists the person's devices, the newest first.
func Devices(ctx context.Context, s *tenant.Store, now time.Time, openFor time.Duration) ([]Device, error) {
	rows, err := s.DB().QueryContext(ctx, "SELECT "+deviceColumns+" FROM notify_devices ORDER BY created_at DESC, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		d, err := scanDevice(rows, now, openFor)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetDevice returns one of the person's devices.
func GetDevice(ctx context.Context, s *tenant.Store, id string, now time.Time, openFor time.Duration) (Device, error) {
	d, err := scanDevice(s.DB().QueryRowContext(ctx, "SELECT "+deviceColumns+" FROM notify_devices WHERE id = ?", id), now, openFor)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNoDevice
	}
	return d, err
}

// Registration is what the app sends to add itself, or to refresh its
// token.
type Registration struct {
	// Token is the device token Apple gave the app, in hex.
	Token string `json:"token"`
	// Platform is ios.
	Platform string `json:"platform"`
	// Environment is the push service the app was built for: production
	// for the App Store and TestFlight, development for a build from Xcode.
	Environment string `json:"environment"`
	// Topic is the app's bundle id.
	Topic string `json:"topic"`
	// Name is what the phone is called, such as the name in its settings.
	// Optional.
	Name string `json:"name,omitempty"`
	// Replaces is the id of the device row this one takes the place of,
	// when the app's token changed. Optional.
	Replaces string `json:"replaces,omitempty"`

	// session is the session the app added itself with. The row goes when
	// that session ends: a phone that was signed out takes no notices.
	session string
}

// Check says what is wrong with a registration.
func (g Registration) Check() error {
	switch {
	case !tokenShape.MatchString(g.Token):
		return errors.New("token is the device token Apple gave the app, in hex digits")
	case g.Platform != PlatformIOS:
		return errors.New("platform is ios")
	case g.Environment != EnvProduction && g.Environment != EnvDevelopment:
		return errors.New("environment is production or development: the push service the app was built for")
	case !topicShape.MatchString(g.Topic):
		return errors.New("topic is the app's bundle id")
	case len([]rune(g.Name)) > 100:
		return errors.New("name is 100 characters at most")
	}
	return nil
}

func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Register adds a device, or refreshes the one that has the same token (or
// the one it replaces), and returns it and whether it is new. address is
// the Keystone address the call came to.
func Register(ctx context.Context, s *tenant.Store, g Registration, address string, now time.Time, openFor time.Duration) (Device, bool, error) {
	if err := g.Check(); err != nil {
		return Device{}, false, err
	}
	token := strings.ToLower(g.Token)
	tx, err := s.DB().BeginTx(ctx, nil)
	if err != nil {
		return Device{}, false, err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, "SELECT id FROM notify_devices WHERE token = ?", token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) && g.Replaces != "" {
		err = tx.QueryRowContext(ctx, "SELECT id FROM notify_devices WHERE id = ?", g.Replaces).Scan(&id)
	}
	created := false
	switch {
	case err == nil:
		_, err = tx.ExecContext(ctx, `UPDATE notify_devices SET token = ?, platform = ?, environment = ?, topic = ?, name = ?, address = ?, seen_at = ?, session_id = ? WHERE id = ?`,
			token, g.Platform, g.Environment, g.Topic, strings.TrimSpace(g.Name), address, stamp(now), g.session, id)
	case errors.Is(err, sql.ErrNoRows):
		if id, err = newID(); err != nil {
			return Device{}, false, err
		}
		created = true
		_, err = tx.ExecContext(ctx, `INSERT INTO notify_devices(id, token, platform, environment, topic, name, address, created_at, seen_at, session_id) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, token, g.Platform, g.Environment, g.Topic, strings.TrimSpace(g.Name), address, stamp(now), stamp(now), g.session)
	}
	if err != nil {
		return Device{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Device{}, false, err
	}
	d, err := GetDevice(ctx, s, id, now, openFor)
	return d, created, err
}

// RemoveDevice takes a device away. ErrNoDevice says there was none.
func RemoveDevice(ctx context.Context, s *tenant.Store, id string) error {
	res, err := s.DB().ExecContext(ctx, "DELETE FROM notify_devices WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoDevice
	}
	return nil
}

// State is what the app says as it comes to the front, while it stays
// there, and as it goes to the background.
type State struct {
	// Open is true at the front and false in the background.
	Open bool `json:"open"`
	// ChatID is the chat on screen, or empty for none.
	ChatID string `json:"chat_id,omitempty"`
}

// SetState keeps what the app said, with when it said it.
func SetState(ctx context.Context, s *tenant.Store, id string, st State, now time.Time) error {
	if len(st.ChatID) > 100 {
		return fmt.Errorf("chat_id is a chat's id")
	}
	chatID := st.ChatID
	if !st.Open {
		chatID = ""
	}
	res, err := s.DB().ExecContext(ctx, "UPDATE notify_devices SET app_open = ?, open_chat = ?, seen_at = ? WHERE id = ?", st.Open, chatID, stamp(now), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoDevice
	}
	return nil
}

// noteSent keeps how the last notice to a device went.
func noteSent(ctx context.Context, s *tenant.Store, id, outcome string, now time.Time) error {
	_, err := s.DB().ExecContext(ctx, "UPDATE notify_devices SET last_sent_at = ?, last_outcome = ? WHERE id = ?", stamp(now), outcome, id)
	return err
}
