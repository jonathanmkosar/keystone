package signin

import (
	"errors"
	"testing"
	"time"

	"keystone/internal/tenant"
)

// A person sees where they are signed in, ends one or the others, and
// changes their password without losing the device they do it on.
func TestSignedInDevices(t *testing.T) {
	in, a, b, _ := twoTenants(t)
	o := testOptions()
	o.SeenEvery = 5 * time.Minute
	advance := fixClock(t)
	const first, second = "a first long password", "a second long password"
	for _, s := range []*tenant.Store{a, b} {
		if err := SetPassword(s, first, o); err != nil {
			t.Fatal(err)
		}
	}
	open := func(s *tenant.Store, device string) (string, Session) {
		t.Helper()
		token, _, err := SignIn(s, first, o)
		if err != nil {
			t.Fatal(err)
		}
		sess, err := Check(s, token)
		if err != nil {
			t.Fatal(err)
		}
		if err := Seen(s, sess, device, o); err != nil {
			t.Fatal(err)
		}
		return token, sess
	}
	phone, phoneSess := open(a, "Safari on iPhone")
	advance(time.Minute)
	laptop, laptopSess := open(a, "Chrome on Mac")
	other, otherSess := open(b, "Firefox on Windows")

	got, err := Sessions(a)
	if err != nil || len(got) != 2 || got[0].ID != laptopSess.ID || got[0].Device != "Chrome on Mac" || got[1].Device != "Safari on iPhone" {
		t.Fatalf("A's devices: %+v, %v", got, err)
	}

	// Seen writes again only after SeenEvery, and the device stays.
	advance(2 * time.Minute)
	sess, _ := Check(a, phone)
	Seen(a, sess, "Something else", o)
	if sess, _ = Check(a, phone); !sess.Seen.Equal(phoneSess.Created) {
		t.Errorf("noted again after two minutes: %v", sess.Seen)
	}
	advance(10 * time.Minute)
	Seen(a, sess, "Something else", o)
	if sess, _ = Check(a, phone); !sess.Seen.Equal(now()) || sess.Device != "Safari on iPhone" {
		t.Errorf("after ten more: %+v", sess)
	}

	// One person's id ends nothing of another's.
	if err := EndSession(b, phoneSess.ID); !errors.Is(err, ErrNoSession) {
		t.Errorf("B ending A's session: %v", err)
	}
	if err := EndSession(a, phoneSess.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(a, phone); !errors.Is(err, ErrNoSession) {
		t.Errorf("an ended session: %v", err)
	}

	// A new password needs the one they have, and ends the other devices.
	phone, _ = open(a, "Safari on iPhone")
	if err := ChangePassword(a, laptopSess.ID, "a guessed password", second, o); !errors.Is(err, ErrRefused) {
		t.Errorf("with a wrong password: %v", err)
	}
	if err := ChangePassword(a, laptopSess.ID, first, "short", o); !errors.Is(err, ErrBadPassword) {
		t.Errorf("to a short one: %v", err)
	}
	if _, err := Check(a, phone); err != nil {
		t.Errorf("a refused change ended a session: %v", err)
	}
	if err := ChangePassword(a, laptopSess.ID, first, second, o); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(a, laptop); err != nil {
		t.Errorf("the device it was changed on: %v", err)
	}
	if _, err := Check(a, phone); !errors.Is(err, ErrNoSession) {
		t.Errorf("another device after the change: %v", err)
	}
	if _, _, err := SignIn(a, first, o); !errors.Is(err, ErrRefused) {
		t.Errorf("the old password: %v", err)
	}
	if _, _, err := SignIn(a, second, o); err != nil {
		t.Errorf("the new password: %v", err)
	}
	if n, err := EndOthers(a, laptopSess.ID); err != nil || n != 1 {
		t.Errorf("the others: %d, %v", n, err)
	}
	if _, err := Check(b, other); err != nil {
		t.Errorf("B's session %s after all of that: %v", otherSess.ID, err)
	}

	// Wrong passwords are counted as at the door.
	for i := 0; i < o.FailuresBeforeWait; i++ {
		ChangePassword(b, otherSess.ID, "a guessed password", second, o)
	}
	if err := ChangePassword(b, otherSess.ID, first, second, o); !errors.Is(err, ErrWait) {
		t.Errorf("after too many wrong ones: %v", err)
	}

	// Someone with no password sets their first.
	made, err := in.Create("Test Person Three")
	if err != nil {
		t.Fatal(err)
	}
	c, err := in.Store(made.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := ChangePassword(c, "", "", first, o); err != nil {
		t.Errorf("a first password: %v", err)
	}
}
