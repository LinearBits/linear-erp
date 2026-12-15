package safehttp

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"127.0.0.1", true},
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true}, // cloud metadata
		{"fd00:ec2::254", true},   // IPv6 metadata
		{"::1", true},
		{"fe80::1", true},
		{"0.0.0.0", true},
		{"198.18.0.1", true},      // benchmarking range
		{"240.0.0.1", true},       // reserved
		{"255.255.255.255", true}, // broadcast
		{"224.0.0.1", true},       // multicast
		{"ff02::1", true},
		{"2002:7f00:1::", true},         // 6to4 of 127.0.0.1
		{"2001:0:4136:e378::1", true},   // Teredo
		{"64:ff9b::a00:1", true},        // NAT64 of 10.0.0.1
		{"2606:4700:4700::1111", false}, // public IPv6
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"93.184.216.34", false}, // example.com
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if got := IsBlockedIP(ip); got != c.blocked {
			t.Errorf("isBlockedIP(%s) = %v, want %v", c.ip, got, c.blocked)
		}
	}
	if !IsBlockedIP(nil) {
		t.Error("isBlockedIP(nil) should fail closed (true)")
	}
}

// TestBlocksLoopbackAtConnect proves the dialer refuses to connect to a
// loopback IP literal even when ALLOW_PRIVATE_IPS is unset. This is the
// connect-time check that defeats DNS rebinding.
func TestBlocksLoopbackAtConnect(t *testing.T) {
	os.Unsetenv("ALLOW_PRIVATE_IPS")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	client := NewClient(5 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Do(req)
	if err == nil {
		t.Fatal("expected connection to loopback test server to be blocked")
	}
	if !strings.Contains(err.Error(), ErrBlockedAddress.Error()) {
		t.Fatalf("expected ErrBlockedAddress, got: %v", err)
	}
}

// TestAllowPrivateIPsEscapeHatch confirms dev/test parity: with the env var set,
// a loopback test server is reachable (matching the fetch node's existing
// ALLOW_PRIVATE_IPS behavior).
func TestAllowPrivateIPsEscapeHatch(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_IPS", "true")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	client := NewClient(5 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("expected success with ALLOW_PRIVATE_IPS=true, got: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient(0)
	if c.Timeout != DefaultTimeout {
		t.Fatalf("timeout = %v, want %v", c.Timeout, DefaultTimeout)
	}
	if c.CheckRedirect == nil {
		t.Fatal("expected a CheckRedirect policy")
	}
	if Default == nil {
		t.Fatal("Default client should be non-nil")
	}
}
