package credentials

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestAuthTokenHash_DeterministicSHA256(t *testing.T) {
	token := "abc123"
	want := sha256.Sum256([]byte(token))
	if got := authTokenHash(token); got != hex.EncodeToString(want[:]) {
		t.Fatalf("hash mismatch: %q", got)
	}
}
