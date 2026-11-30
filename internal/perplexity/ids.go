package perplexity

import (
	"crypto/sha1"
	"fmt"
)

// uuidFrom derives a stable RFC 4122 (version 5 style) UUID from a seed, so that
// importing the same export twice produces the same ids and can be skipped.
func uuidFrom(seed string) string {
	h := sha1.Sum([]byte("entangle/perplexity/" + seed))
	h[6] = (h[6] & 0x0f) | 0x50
	h[8] = (h[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

const base62 = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// hashChars returns n base62 characters derived from seed.
func hashChars(seed string, n int) string {
	h := sha1.Sum([]byte("entangle/perplexity/" + seed))
	out := make([]byte, n)
	for i := range out {
		out[i] = base62[int(h[i%len(h)])%len(base62)]
	}
	return string(out)
}
