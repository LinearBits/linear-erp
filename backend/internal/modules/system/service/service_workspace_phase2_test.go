package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestNormalizeMfaEnforcement(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want string
		err  bool
	}{
		{"off", "off", false},
		{"admins", "admins", false},
		{"ALL", "all", false},
		{"", "off", false},
		{"invalid", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeMfaEnforcement(tc.in)
		if tc.err {
			if err == nil {
				t.Fatalf("expected error for %q", tc.in)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("normalizeMfaEnforcement(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func testWorkspaceService() *DefaultService {
	return &DefaultService{workspaceSecrets: secretbox.New(testutil.EncryptionKey, "workspace-secrets")}
}

func TestWorkspaceSecretEncryptDecrypt(t *testing.T) {
	svc := testWorkspaceService()
	enc, err := svc.encryptWorkspaceSecret("tenant-1", "super-secret")
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	if !secretbox.IsSealed(enc) {
		t.Fatalf("expected a sealed value, got %q", enc)
	}
	plain, err := svc.decryptWorkspaceSecret("tenant-1", enc)
	if err != nil || plain != "super-secret" {
		t.Fatalf("decrypt: got=%q err=%v", plain, err)
	}
	if _, err := svc.decryptWorkspaceSecret("tenant-2", enc); err == nil {
		t.Fatal("a tenant secret must not decrypt for another tenant")
	}
}

func TestDecryptUnsealedSecretFails(t *testing.T) {
	if _, err := testWorkspaceService().decryptWorkspaceSecret("tenant-1", "not-a-sealed-value"); err == nil {
		t.Fatal("expected a non-sealed value to be rejected")
	}
}

func TestValidateOIDCIssuerRejectsEmpty(t *testing.T) {
	err := validateOIDCIssuer(context.Background(), "  ")
	if err == nil || !strings.Contains(err.Error(), "issuer is required") {
		t.Fatalf("expected issuer required error, got %v", err)
	}
}

func TestWorkspaceSecretEncryptEmpty(t *testing.T) {
	out, err := testWorkspaceService().encryptWorkspaceSecret("tenant-1", "")
	if err != nil || out != "" {
		t.Fatalf("empty plaintext: out=%q err=%v", out, err)
	}
}
