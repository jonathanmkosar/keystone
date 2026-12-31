package pdftext

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rc4"
	"crypto/sha256"
	"crypto/sha512"
)

// crypt opens a file that is encrypted with no password needed to read it,
// as many a bank's statement is: the lock then only asks a reader not to
// print or change it. A file that needs a password is ErrLocked. The old
// ciphers here are the PDF format's, and guard nothing of Keystone's.
type crypt struct {
	key []byte
	how name // V2 (RC4), AESV2, AESV3 or None
	own int  // the object that holds the lock itself, which is not locked
}

var pad = []byte("\x28\xBF\x4E\x5E\x4E\x75\x8A\x41\x64\x00\x4E\x56\xFF\xFA\x01\x08\x2E\x2E\x00\xB6\xD0\x68\x3E\x80\x2F\x0C\xA9\xFE\x64\x53\x69\x7A")

func newCrypt(d *doc, e dict) (*crypt, error) {
	if d.name(e["Filter"]) != "Standard" {
		return nil, ErrLocked
	}
	v, _ := d.num(e["V"])
	r, _ := d.num(e["R"])
	bits, ok := d.num(e["Length"])
	if !ok {
		bits = 40
	}
	n := int(bits) / 8
	c := &crypt{how: "V2"}
	if v >= 4 {
		c.how = "None"
		f := d.name(e["StmF"])
		if cf := d.dict(d.dict(e["CF"])[f]); cf != nil && f != "Identity" {
			c.how = d.name(cf["CFM"])
		}
		n = 16
	}
	if r == 2 {
		n = 5
	}
	n = min(max(n, 5), 16)
	o, _ := d.get(e["O"]).(str)
	u, _ := d.get(e["U"]).(str)
	if v >= 5 {
		ue, _ := d.get(e["UE"]).(str)
		if len(u) < 48 || len(ue) < 32 {
			return nil, ErrLocked
		}
		hash := func(salt []byte) []byte {
			if r >= 6 {
				return hash6(salt)
			}
			h := sha256.Sum256(salt)
			return h[:]
		}
		if !bytes.Equal(hash(u[32:40]), u[:32]) {
			return nil, ErrLocked
		}
		b, err := aes.NewCipher(hash(u[40:48]))
		if err != nil {
			return nil, ErrLocked
		}
		c.key = make([]byte, 32)
		cipher.NewCBCDecrypter(b, make([]byte, 16)).CryptBlocks(c.key, ue[:32])
		return c, nil
	}
	if len(o) < 32 || len(u) < 16 {
		return nil, ErrLocked
	}
	perms, _ := d.num(e["P"])
	p := uint32(int64(perms))
	var id str
	if ids := d.array(d.trailer["ID"]); len(ids) > 0 {
		id, _ = d.get(ids[0]).(str)
	}
	h := md5.New()
	h.Write(pad)
	h.Write(o[:32])
	h.Write([]byte{byte(p), byte(p >> 8), byte(p >> 16), byte(p >> 24)})
	h.Write(id)
	if meta, ok := d.get(e["EncryptMetadata"]).(bool); ok && !meta && r >= 4 {
		h.Write([]byte{255, 255, 255, 255})
	}
	key := h.Sum(nil)
	if r >= 3 {
		for i := 0; i < 50; i++ {
			s := md5.Sum(key[:n])
			key = s[:]
		}
	}
	c.key = key[:n]
	// The file's own proof that no password is the right one.
	want := bytes.Clone(pad)
	if r == 2 {
		rc(c.key, want)
		if !bytes.Equal(want, u[:min(32, len(u))]) {
			return nil, ErrLocked
		}
		return c, nil
	}
	h = md5.New()
	h.Write(pad)
	h.Write(id)
	want = h.Sum(nil)
	for i := 0; i < 20; i++ {
		k := bytes.Clone(c.key)
		for j := range k {
			k[j] ^= byte(i)
		}
		rc(k, want)
	}
	if !bytes.Equal(want, u[:16]) {
		return nil, ErrLocked
	}
	return c, nil
}

func rc(key, data []byte) {
	if c, err := rc4.NewCipher(key); err == nil {
		c.XORKeyStream(data, data)
	}
}

// hash6 is the hash of a PDF 2.0 lock, for no password.
func hash6(salt []byte) []byte {
	h := sha256.Sum256(salt)
	k := h[:]
	var last byte
	for i := 0; i < 64 || int(last) > i-32; i++ {
		block := bytes.Repeat(k, 64)
		c, err := aes.NewCipher(k[:16])
		if err != nil {
			return nil
		}
		cipher.NewCBCEncrypter(c, k[16:32]).CryptBlocks(block, block)
		sum := 0
		for _, b := range block[:16] {
			sum += int(b)
		}
		switch sum % 3 {
		case 0:
			s := sha256.Sum256(block)
			k = s[:]
		case 1:
			s := sha512.Sum384(block)
			k = s[:]
		default:
			s := sha512.Sum512(block)
			k = s[:]
		}
		last = block[len(block)-1]
	}
	return k[:32]
}

// open unlocks one stream.
func (c *crypt) open(data []byte, num, gen int) ([]byte, bool) {
	if c.how == "None" || c.how == "" {
		return data, true
	}
	key := c.key
	if c.how != "AESV3" {
		h := md5.New()
		h.Write(c.key)
		h.Write([]byte{byte(num), byte(num >> 8), byte(num >> 16), byte(gen), byte(gen >> 8)})
		if c.how == "AESV2" {
			h.Write([]byte("sAlT"))
		}
		key = h.Sum(nil)[:min(len(c.key)+5, 16)]
	}
	if c.how == "V2" {
		out := bytes.Clone(data)
		rc(key, out)
		return out, true
	}
	if len(data) < 32 {
		return nil, len(data) == 0 || len(data) == 16
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, false
	}
	body := data[16 : len(data)-len(data)%16]
	out := make([]byte, len(body))
	cipher.NewCBCDecrypter(b, data[:16]).CryptBlocks(out, body)
	if n := int(out[len(out)-1]); n >= 1 && n <= 16 {
		out = out[:len(out)-n]
	}
	return out, true
}
