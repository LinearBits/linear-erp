package authcore

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"
)

func TestJWTManagerRS256Ring_signAndValidate(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pubPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER})

	mgr, err := NewJWTManagerRS256Ring([]RS256Key{{ID: "test", PrivatePEM: string(privPEM), PublicPEM: string(pubPEM)}}, 0, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := mgr.GenerateTokenFromClaims(AccessClaims("user-1", "tenant-1", "u@test.com", "admin"))
	if err != nil {
		t.Fatal(err)
	}
	claims, err := mgr.ValidateToken(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "user-1" || claims.TenantID != "tenant-1" {
		t.Fatalf("claims mismatch: %+v", claims)
	}
}
