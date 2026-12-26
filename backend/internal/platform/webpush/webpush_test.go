package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	t.Parallel()
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	uaPubBytes := uaPriv.PublicKey().Bytes()
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	want := []byte(`{"title":"New online order","body":"Order WEB-000042","url":"/erp/pos/sell"}`)

	packet, err := Encrypt(want, base64.RawURLEncoding.EncodeToString(uaPubBytes), base64.RawURLEncoding.EncodeToString(auth))
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}

	// Decrypt using the receiver's private key to prove RFC 8291 conformance.
	salt := packet[:16]
	rs := binary.BigEndian.Uint32(packet[16:20])
	if rs != recordSize {
		t.Fatalf("record size = %d, want %d", rs, recordSize)
	}
	idLen := int(packet[20])
	asPubBytes := packet[21 : 21+idLen]
	ciphertext := packet[21+idLen:]

	asPub, err := ecdh.P256().NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), uaPubBytes...), asPubBytes...)
	ikm, err := hkdf.Key(sha256.New, secret, auth, string(info), 32)
	if err != nil {
		t.Fatal(err)
	}
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	padded, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if padded[len(padded)-1] != 0x02 {
		t.Fatalf("missing 0x02 final delimiter")
	}
	if !bytes.Equal(padded[:len(padded)-1], want) {
		t.Fatalf("got %q, want %q", padded[:len(padded)-1], want)
	}
}

func TestVAPIDDeriveAndVerify(t *testing.T) {
	t.Parallel()
	keys, err := deriveVAPIDKeys(bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatalf("deriveVAPIDKeys failed: %v", err)
	}
	authz, err := keys.SignAuthorization("https://push.example.test/sub/1", "mailto:ops@example.test", time.Unix(1800000000, 0))
	if err != nil {
		t.Fatalf("SignAuthorization failed: %v", err)
	}
	if !strings.HasPrefix(authz, "vapid t=") || !strings.Contains(authz, ", k="+keys.PublicKey()) {
		t.Fatalf("unexpected Authorization header: %s", authz)
	}
	jwt := strings.TrimPrefix(strings.Split(authz, ",")[0], "vapid t=")
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT parts, got %d", len(parts))
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatalf("bad signature encoding: len=%d err=%v", len(sig), err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(&keys.private.PublicKey, digest[:], r, s) {
		t.Fatal("VAPID ES256 signature failed verification")
	}
}

func TestValidateEndpointAndSendGone(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"", "http://push.example.test/1", "https://user:pass@push.example.test/1", "ftp://push.example.test/1"} {
		if err := ValidateEndpoint(bad); err == nil {
			t.Errorf("expected ValidateEndpoint(%q) to fail", bad)
		}
	}

	keys, _ := deriveVAPIDKeys(bytes.Repeat([]byte{0x11}, 32))
	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)

	var gotEnc, gotAuth string
	var gotBody []byte
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotEnc = r.Header.Get("Content-Encoding")
		gotAuth = r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusGone)
	}))
	defer srv.Close()

	err := Send(context.Background(), srv.Client(), keys, "mailto:test@example.test", Subscription{
		Endpoint: srv.URL + "/push/123",
		P256DH:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(auth),
	}, Message{Title: "New order", Body: "WEB-1", URL: "/erp/pos/sell"})
	if !errors.Is(err, ErrSubscriptionGone) {
		t.Fatalf("expected ErrSubscriptionGone, got %v", err)
	}
	if gotEnc != "aes128gcm" || !strings.HasPrefix(gotAuth, "vapid t=") || len(gotBody) < 86 {
		t.Fatalf("unexpected push request: enc=%q auth=%q bodyLen=%d", gotEnc, gotAuth, len(gotBody))
	}
}
