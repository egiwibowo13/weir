package crypto

import "crypto/rand"

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// RandomToken returns prefix followed by nBytes random base62 characters, one
// byte each (about 5.95 bits of entropy per character). API keys use 32.
func RandomToken(prefix string, nBytes int) string {
	// Bytes at or above limit are dropped so every character is equally likely.
	const limit = 256 - 256%len(base62)
	out := make([]byte, 0, len(prefix)+nBytes)
	out = append(out, prefix...)
	buf := make([]byte, nBytes)
	for len(out) < len(prefix)+nBytes {
		_, _ = rand.Read(buf) // never fails, it crashes the program instead
		for _, b := range buf {
			if int(b) < limit && len(out) < len(prefix)+nBytes {
				out = append(out, base62[int(b)%len(base62)])
			}
		}
	}
	return string(out)
}
