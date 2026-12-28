package secretbox

import (
	"bytes"
	"errors"
	"testing"
)

var testKey = bytes.Repeat([]byte{7}, KeySize)

func TestSealOpenRoundTrip(t *testing.T) {
	b := New(testKey, "test")
	sealed, err := b.Seal("s3cret", "company-1")
	if err != nil {
		t.Fatal(err)
	}
	if !IsSealed(sealed) || sealed == "s3cret" {
		t.Fatalf("sealed=%q", sealed)
	}
	got, err := b.Open(sealed, "company-1")
	if err != nil || got != "s3cret" {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestOpenRejectsWrongContext(t *testing.T) {
	sealed, err := New(testKey, "test").Seal("s3cret", "company-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(testKey, "test").Open(sealed, "company-2"); !errors.Is(err, ErrOpen) {
		t.Fatalf("other aad: err=%v", err)
	}
	if _, err := New(testKey, "other").Open(sealed, "company-1"); !errors.Is(err, ErrOpen) {
		t.Fatalf("other purpose: err=%v", err)
	}
	other := bytes.Repeat([]byte{8}, KeySize)
	if _, err := New(other, "test").Open(sealed, "company-1"); !errors.Is(err, ErrOpen) {
		t.Fatalf("other key: err=%v", err)
	}
	for _, bad := range []string{"", "plain", "enc:v1:!!!", "enc:v1:AAAA"} {
		if _, err := New(testKey, "test").Open(bad, "company-1"); !errors.Is(err, ErrOpen) {
			t.Fatalf("Open(%q): err=%v", bad, err)
		}
	}
}

func TestDeriveKeyIsPerPurpose(t *testing.T) {
	a, b := DeriveKey(testKey, "a"), DeriveKey(testKey, "b")
	if bytes.Equal(a, b) || len(a) != KeySize {
		t.Fatal("purposes must get distinct keys")
	}
	if !bytes.Equal(a, DeriveKey(testKey, "a")) {
		t.Fatal("derivation must be deterministic")
	}
}

func TestDeriveKeyPanicsOnBadKey(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	DeriveKey([]byte("short"), "a")
}
