//go:build darwin

package secrets

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The real keeper on macOS: the login keychain, through /usr/bin/security.
//
// Unlike DPAPI, the keychain keeper keeps something: the install master
// key, one for the signed-in account, as the generic password "keystone",
// account "install-master-key". A first Wrap on a Mac that has none makes
// it, and it stays. So these tests run only when asked for:
//
//	KEYSTONE_TEST_KEYCHAIN=1 go test ./internal/secrets -run Keychain -v
//
// They never print the key, replace it or remove it. On a Mac that already
// runs Keystone they use the key that is there.
func realKeychain(t *testing.T) Keeper {
	t.Helper()
	if os.Getenv("KEYSTONE_TEST_KEYCHAIN") != "1" {
		t.Skip("the keychain keeper keeps the install master key in the login keychain; set KEYSTONE_TEST_KEYCHAIN=1 to run it")
	}
	k, err := System()
	if err != nil {
		t.Fatal(err)
	}
	if k.Name() != "keychain" {
		t.Fatalf("the system keeper on macOS is %q, want keychain", k.Name())
	}
	return k
}

func TestKeychainKeeper(t *testing.T) {
	k := realKeychain(t)
	checkKeeper(t, k)

	// A second keeper, as another process or the next start: it finds the
	// same master key in the keychain and makes none.
	again, err := System()
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{7}, keySize)
	wrapped, err := k.Wrap(key, "tenant:"+tenantOne)
	if err != nil {
		t.Fatal(err)
	}
	got, err := again.Unwrap(wrapped, "tenant:"+tenantOne)
	if err != nil || !bytes.Equal(got, key) {
		t.Fatalf("a second keychain keeper did not unwrap what the first wrapped: %v", err)
	}
	if _, err := again.Unwrap(wrapped, "tenant:"+tenantTwo); err == nil {
		t.Error("a key wrapped for one tenant unwrapped for another")
	}
}

func TestAVaultUnderTheKeychain(t *testing.T) {
	k := realKeychain(t)
	path, v := oneSecret(t, k)
	raw := mustRead(t, path)
	if holds(raw, testSecret) {
		t.Error("secrets.bin holds the value")
	}

	// A second vault under a second keeper, as after a restart: the
	// keychain gives the same master key back.
	again, err := System()
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := Open(path, tenantOne, again).Get(testName)
	if err != nil || !ok || got != testSecret {
		t.Fatalf("the value did not come back under the keychain: %v, %v", ok, err)
	}
	if err := v.Set("provider.other", "another invented value"); err != nil {
		t.Fatal(err)
	}
	// The data key is made once. Later writes keep the same wrapped key.
	before, _ := splitFile(t, raw)
	after, _ := splitFile(t, mustRead(t, path))
	if !bytes.Equal(before, after) {
		t.Error("a second write wrapped a new data key")
	}

	// Tenant one's file is refused for tenant two, and by a keeper that
	// does not have the master key.
	if _, ok, err := Open(path, tenantTwo, again).Get(testName); err == nil {
		t.Errorf("tenant two read tenant one's file under the keychain: found %v", ok)
	}
	if _, ok, err := Open(path, tenantOne, NewMemoryKeeper()).Get(testName); err == nil {
		t.Errorf("a keeper without the master key read the file: found %v", ok)
	}
	if _, ok, err := Open(filepath.Join(t.TempDir(), "secrets.bin"), tenantOne, again).Get(testName); err != nil || ok {
		t.Errorf("an empty vault under the keychain gave %v, %v", ok, err)
	}
}
