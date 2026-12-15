package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestTokenHashIsSHA256Hex(t *testing.T) {
	const token = "invite-token"
	sum := sha256.Sum256([]byte(token))
	if got := TokenHash(token); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("TokenHash = %s", got)
	}
	if TokenHash(token) == TokenHash(token+"x") {
		t.Fatal("different tokens must not share a hash")
	}
}
