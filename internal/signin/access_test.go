package signin

import (
	"errors"
	"testing"
	"time"
)

func TestSignInVerifiedOpensASessionThatEndsWithItsProof(t *testing.T) {
	_, a, b, _ := twoTenants(t)
	o := testOptions() // a sign-in lasts a day
	advance := fixClock(t)

	// A proof that ends sooner than a sign-in lasts: the session ends with it.
	until := now().Add(2 * time.Hour)
	token, sess, err := SignInVerified(a, MethodAccess, until, o)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Method != MethodAccess || !sess.Expires.Equal(until) {
		t.Errorf("the session is %+v, want method %s ending at %s", sess, MethodAccess, until)
	}
	// It is an ordinary session of its own tenant, and of no other.
	if got, err := Check(a, token); err != nil || got.Method != MethodAccess {
		t.Errorf("the session does not check on its own store: %+v %v", got, err)
	}
	if _, err := Check(b, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("the session checked on another tenant's store: %v", err)
	}
	if at, _ := LastSignIn(a); !at.Equal(now()) {
		t.Errorf("the last sign-in is %s, want now", at)
	}
	advance(2 * time.Hour)
	if _, err := Check(a, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("the session outlived its proof: %v", err)
	}

	// A proof that lasts longer than a sign-in: the setting is the limit.
	_, sess, err = SignInVerified(a, MethodAccess, now().Add(30*24*time.Hour), o)
	if err != nil {
		t.Fatal(err)
	}
	if want := now().Add(o.SessionLifetime); !sess.Expires.Equal(want) {
		t.Errorf("the session ends at %s, want signin.session_lifetime from now, %s", sess.Expires, want)
	}

	// A proof that has ended opens nothing, and neither does a method this
	// package checks itself.
	if _, _, err := SignInVerified(a, MethodAccess, now(), o); !errors.Is(err, ErrRefused) {
		t.Errorf("a proof that has ended: %v, want ErrRefused", err)
	}
	for _, method := range []string{MethodPassword, MethodPasskey, "", "something-else"} {
		if token, _, err := SignInVerified(a, method, until.Add(24*time.Hour), o); err == nil || token != "" {
			t.Errorf("method %q opened a session with no proof", method)
		}
	}
}

func TestSignInVerifiedLeavesThePasswordAsItIsAndRespectsDisabled(t *testing.T) {
	_, a, _, _ := twoTenants(t)
	o := testOptions()
	if err := SetPassword(a, passwordOne, o); err != nil {
		t.Fatal(err)
	}
	// Two wrong passwords, then a sign-in through Access: the count stands,
	// so the third wrong password still starts the wait.
	for range 2 {
		SignIn(a, "not the phrase at all", o)
	}
	if _, _, err := SignInVerified(a, MethodAccess, now().Add(time.Hour), o); err != nil {
		t.Fatal(err)
	}
	SignIn(a, "not the phrase at all", o)
	if _, _, err := SignIn(a, passwordOne, o); !errors.Is(err, ErrWait) {
		t.Errorf("after three wrong passwords around an Access sign-in: %v, want ErrWait", err)
	}

	if err := Disable(a, now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SignInVerified(a, MethodAccess, now().Add(time.Hour), o); !errors.Is(err, ErrDisabled) {
		t.Errorf("a disabled person: %v, want ErrDisabled", err)
	}
}
