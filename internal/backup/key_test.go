package backup

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestAFileSealedToAPublicKey(t *testing.T) {
	public, private, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	w, err := CreateTo(&file, " "+public+"\n") // as pasted
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("invented words ", 20000) // several chunks
	if err := errors.Join(w.File("a.txt", int64(len(body)), time.Unix(0, 0), strings.NewReader(body)), w.Close()); err != nil {
		t.Fatal(err)
	}
	read := func(r *Reader, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Next(); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.Next(); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		return string(got)
	}
	if read(Open(bytes.NewReader(file.Bytes()), private)) != body || read(w.Reread(bytes.NewReader(file.Bytes()))) != body {
		t.Fatal("what came back is not what went in")
	}
	_, other, _ := NewKey()
	for _, with := range []string{other, public, "", "ksb-private-", "ksb-private-%%%"} {
		if _, err := Open(bytes.NewReader(file.Bytes()), with); !errors.Is(err, ErrPassphrase) {
			t.Errorf("opened with another key: %v", err)
		}
	}
	// Every byte of the header counts.
	for i := range headerSize {
		bad := bytes.Clone(file.Bytes())
		bad[i] ^= 1
		if _, err := Open(bytes.NewReader(bad), private); err == nil {
			t.Errorf("byte %d of the header was changed and it opened", i)
		}
	}
	for _, bad := range []string{"", private, "ksb-public-", "ksb-public-AAAA", public[:len(public)-2]} {
		if CheckPublicKey(bad) == nil {
			t.Error("a key that is not one was taken")
		}
	}
}
