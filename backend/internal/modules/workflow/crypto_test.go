package workflow

import (
	"bytes"
	"testing"
)

var testAppKey = bytes.Repeat([]byte{0x11}, 32)

func TestSecretCryptoBindsToCompany(t *testing.T) {
	c := NewSecretCrypto(testAppKey)
	enc, err := c.Encrypt(`{"apiKey":"secret"}`, "co-1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.Decrypt(enc, "co-1"); err != nil || got != `{"apiKey":"secret"}` {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
	if _, err := c.Decrypt(enc, "co-2"); err == nil {
		t.Fatal("a secret must not decrypt for another company")
	}
}
