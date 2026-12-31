package backup

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"keystone/internal/secrets"
)

// A backup can be sealed to a public key in place of a passphrase (P13-06,
// decision 1130), so one can be made with nobody there to type. The machine
// keeps the public half, which only seals. The private half opens, and is
// kept somewhere else.
//
// Such a file's kdf byte is 2: X25519 and HKDF-SHA-256. Its rounds are 0 and
// its salt is a public key made for that file alone, whose private half is
// forgotten once the file's keys are made. All else is as with a passphrase.

const (
	kdfX25519 = 2

	publicPrefix  = "ksb-public-"
	privatePrefix = "ksb-private-"
)

// ErrPublicKey is a public key that does not read.
var ErrPublicKey = errors.New("this is not a backup key: it begins with " + publicPrefix)

// NewKey makes a key pair. The private half opens every backup sealed to the
// public one, and is for the person to keep: Keystone stores it nowhere.
func NewKey() (public, private string, err error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return publicPrefix + base64.RawURLEncoding.EncodeToString(k.PublicKey().Bytes()),
		privatePrefix + base64.RawURLEncoding.EncodeToString(k.Bytes()), nil
}

func readPublic(s string) (*ecdh.PublicKey, error) {
	enc, ok := strings.CutPrefix(strings.TrimSpace(s), publicPrefix)
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if !ok || err != nil {
		return nil, ErrPublicKey
	}
	k, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, ErrPublicKey
	}
	return k, nil
}

// CheckPublicKey says why a backup could not be sealed to a public key.
func CheckPublicKey(s string) error {
	_, err := readPublic(s)
	return err
}

// CreateTo is Create with a public key in place of a passphrase.
func CreateTo(w io.Writer, public string) (*Writer, error) {
	to, err := readPublic(public)
	if err != nil {
		return nil, err
	}
	once, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := once.ECDH(to)
	if err != nil {
		return nil, err
	}
	k, err := agreed(shared, once.PublicKey(), to)
	if err != nil {
		return nil, err
	}
	return create(w, header(kdfX25519, 0, once.PublicKey().Bytes(), k.check), k)
}

// agreed makes a file's keys from what the two halves agree on. Both public
// keys go in, so the keys are of this file and this pair alone.
func agreed(shared []byte, once, to *ecdh.PublicKey) (keys, error) {
	master, err := hkdf.Extract(sha256.New, shared, slices.Concat(once.Bytes(), to.Bytes()))
	if err != nil {
		return keys{}, err
	}
	return split(master)
}

// open makes a file's keys from its header and what the person gave.
func openKeys(head []byte, given string) (keys, error) {
	salt := head[9 : 9+saltSize]
	if head[4] == kdfPBKDF2SHA256 {
		return derive(given, salt, int(binary.BigEndian.Uint32(head[5:9])))
	}
	enc, ok := strings.CutPrefix(strings.TrimSpace(given), privatePrefix)
	if !ok {
		return keys{}, fmt.Errorf("%w: it is opened by its private key, which begins with %s", ErrPassphrase, privatePrefix)
	}
	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return keys{}, ErrPassphrase
	}
	mine, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return keys{}, ErrPassphrase
	}
	once, err := ecdh.X25519().NewPublicKey(salt)
	if err != nil {
		return keys{}, ErrDamaged
	}
	shared, err := mine.ECDH(once)
	if err != nil {
		return keys{}, ErrDamaged
	}
	return agreed(shared, once, mine.PublicKey())
}

func header(kdf byte, rounds int, salt, check []byte) []byte {
	h := append(make([]byte, 0, headerSize), magic...)
	h = append(h, kdf)
	h = binary.BigEndian.AppendUint32(h, uint32(rounds))
	return append(append(h, salt...), check...)
}

// Reread opens the file this Writer wrote, given in src, with the keys it
// still has, to check it whole. Nothing else can open one sealed to a public
// key on the machine that made it.
func (w *Writer) Reread(src io.Reader) (*Reader, error) {
	return (&Reader{header: w.header, keys: w.keys, keeper: w.keeper}).Reopen(src)
}

func keeperOf(k keys) (secrets.Keeper, error) { return secrets.KeyKeeper("backup", k.secrets) }
