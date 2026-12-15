package http_test

import (
	"testing"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestLooksLikeJWT(t *testing.T) {
	jwt := "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2VyMSJ9.c2lnbmF0dXJlc2lnbmF0dXJl"
	if !platformhttp.LooksLikeJWT(jwt) {
		t.Fatal("expected a three-part token to match")
	}
	if platformhttp.LooksLikeJWT("header.payload") {
		t.Fatal("expected two parts to fail")
	}
	if platformhttp.LooksLikeJWT("abc.def.ghi") {
		t.Fatal("expected short parts to fail")
	}
	if platformhttp.LooksLikeJWT("linearbits.realtime.v1") {
		t.Fatal("expected a dotted protocol name to fail")
	}
	if platformhttp.LooksLikeJWT("") {
		t.Fatal("expected empty to fail")
	}
}

func TestJWTFromProtocols(t *testing.T) {
	jwt := "eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJ1c2VyMSJ9.c2lnbmF0dXJlc2lnbmF0dXJl"
	if got := platformhttp.JWTFromProtocols("chat, " + jwt); got != jwt {
		t.Fatalf("got %q", got)
	}
	if got := platformhttp.JWTFromProtocols("chat, v1"); got != "" {
		t.Fatalf("got %q", got)
	}
	quoted := `"` + jwt + `"`
	if got := platformhttp.JWTFromProtocols(quoted); got != quoted {
		t.Fatalf("quoted token = %q", got)
	}
}

func TestCredentialFromProtocolsAcceptsTicket(t *testing.T) {
	ticket := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	header := `linearbits.realtime.v1, "` + ticket + `"`
	if got := platformhttp.CredentialFromProtocols(header); got != ticket {
		t.Fatalf("ticket = %q", got)
	}
	if got := platformhttp.JWTFromProtocols(header); got != "" {
		t.Fatalf("ticket must not be treated as a jwt, got %q", got)
	}
	if platformhttp.LooksLikeWSTicket("abc") || platformhttp.LooksLikeWSTicket(ticket+"zz") {
		t.Fatal("expected short or odd-length values to fail")
	}
}
