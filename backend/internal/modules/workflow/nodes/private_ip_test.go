package nodes

import (
	"context"
	"strings"
	"testing"
)

func TestValidateOutboundURL(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "")
	tests := []struct {
		name    string
		url     string
		schemes []string
		wantErr string
	}{
		{name: "public IP literal", url: "https://93.184.216.34/path"},
		{name: "public IPv6 literal", url: "https://[2606:2800:220:1:248:1893:25c8:1946]/"},
		{name: "websocket scheme when allowed", url: "wss://93.184.216.34/ws", schemes: []string{"ws", "wss"}},
		{name: "scheme is case-insensitive", url: "HTTPS://93.184.216.34/"},
		{name: "file scheme", url: "file:///etc/passwd", wantErr: `invalid URL scheme "file"`},
		{name: "http when only https is allowed", url: "http://93.184.216.34/", schemes: []string{"https"}, wantErr: "only https is allowed"},
		{name: "no scheme", url: "example.com/path", wantErr: "invalid URL scheme"},
		{name: "missing host", url: "http:///path", wantErr: "missing host"},
		{name: "unparseable", url: "http://exa mple.com/?token=SECRET", wantErr: "invalid URL"},
		{name: "loopback", url: "http://127.0.0.1:8080/", wantErr: "private, loopback or internal"},
		{name: "loopback IPv6", url: "http://[::1]/", wantErr: "private, loopback or internal"},
		{name: "RFC 1918", url: "http://10.1.2.3/", wantErr: "private, loopback or internal"},
		{name: "link-local metadata", url: "http://169.254.169.254/latest/meta-data", wantErr: "private, loopback or internal"},
		{name: "carrier-grade NAT", url: "http://100.64.0.1/", wantErr: "private, loopback or internal"},
		{name: "this-network", url: "http://0.0.0.0/", wantErr: "private, loopback or internal"},
		{name: "unique local IPv6", url: "http://[fc00::1]/", wantErr: "private, loopback or internal"},
		{name: "name resolving to loopback", url: "http://localhost:9/", wantErr: "private, loopback or internal"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOutboundURL(context.Background(), tc.url, tc.schemes...)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("error repeats the URL: %v", err)
			}
		})
	}
}

func TestValidateOutboundURLAllowsPrivateAddressesInTests(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "true")
	if err := ValidateOutboundURL(context.Background(), "http://127.0.0.1:8080/"); err != nil {
		t.Fatalf("ALLOW_PRIVATE_IPS must let test servers through: %v", err)
	}
	if err := ValidateOutboundURL(context.Background(), "ftp://127.0.0.1/"); err == nil {
		t.Fatal("the scheme check still applies")
	}
}

func TestValidateOutboundURLHonoursCancellation(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// A cancelled lookup must not be reported as "host is fine".
	if err := ValidateOutboundURL(ctx, "https://workflow-validate-outbound.invalid/"); err == nil {
		t.Fatal("expected the cancelled context to surface")
	}
}
