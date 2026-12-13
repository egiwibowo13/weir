package crypto

import (
	"bytes"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"testing"
)

func newCipher(t *testing.T, fill byte) *Cipher {
	t.Helper()
	c, err := NewCipher(bytes.Repeat([]byte{fill}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEncryptDecrypt(t *testing.T) {
	c := newCipher(t, 1)
	for _, plaintext := range [][]byte{[]byte("sample credential"), {}} {
		first, second := c.Encrypt(plaintext), c.Encrypt(plaintext)
		if bytes.Equal(first, second) {
			t.Error("same ciphertext for the same plaintext")
		}
		got, err := c.Decrypt(first)
		if err != nil || !bytes.Equal(got, plaintext) {
			t.Errorf("round trip: got %q, err %v", got, err)
		}
	}
}

func TestDecryptRejects(t *testing.T) {
	c := newCipher(t, 1)
	sealed := c.Encrypt([]byte("sample credential"))
	flip := func(i int) []byte {
		out := bytes.Clone(sealed)
		out[i] ^= 0xff
		return out
	}
	tests := map[string][]byte{
		"empty":      nil,
		"short":      sealed[:10],
		"version":    flip(0),
		"nonce":      flip(1),
		"ciphertext": flip(len(sealed) - 1),
		"other key":  newCipher(t, 2).Encrypt([]byte("sample credential")),
	}
	for name, input := range tests {
		if _, err := c.Decrypt(input); !errors.Is(err, ErrDecrypt) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestNewCipherKeyLength(t *testing.T) {
	for _, n := range []int{0, 16, 31, 33} {
		if _, err := NewCipher(make([]byte, n)); err == nil {
			t.Errorf("%d byte key accepted", n)
		}
	}
}

func TestHMAC(t *testing.T) {
	// RFC 4231 test case 2.
	got := hex.EncodeToString(HMAC([]byte("Jefe"), []byte("what do ya want for nothing?")))
	want := "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestPassword(t *testing.T) {
	hash := HashPassword("correct horse")
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("unexpected format %q", hash)
	}
	if hash == HashPassword("correct horse") {
		t.Error("salt is not random")
	}
	for password, want := range map[string]bool{"correct horse": true, "wrong": false, "": false} {
		ok, err := VerifyPassword(password, hash)
		if err != nil || ok != want {
			t.Errorf("%q: got %v, %v", password, ok, err)
		}
	}
}

func TestVerifyPasswordInvalidHash(t *testing.T) {
	parts := strings.Split(HashPassword("x"), "$")
	with := func(i int, v string) string {
		p := append([]string(nil), parts...)
		p[i] = v
		return strings.Join(p, "$")
	}
	for _, hash := range []string{
		"", "plain", with(1, "argon2i"), with(2, "v=1"), with(3, "junk"),
		with(3, "m=4000000000,t=2,p=1"), with(3, "m=19456,t=0,p=1"), with(3, "m=19456,t=999,p=1"),
		with(3, "m=19456,t=2,p=0"), with(4, "!!"), with(4, ""), with(5, "!!"), with(5, "c2hvcnQ"),
	} {
		if ok, err := VerifyPassword("x", hash); ok || !errors.Is(err, ErrInvalidHash) {
			t.Errorf("%q: got %v, %v", hash, ok, err)
		}
	}
}

func TestRandomToken(t *testing.T) {
	pattern := regexp.MustCompile(`^wr_live_[0-9A-Za-z]{32}$`)
	seen := map[string]bool{}
	for range 200 {
		token := RandomToken("wr_live_", 32)
		if !pattern.MatchString(token) || seen[token] {
			t.Fatal("bad or repeated token")
		}
		seen[token] = true
	}
}
