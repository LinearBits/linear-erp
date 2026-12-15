package sms

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

func TestService_Available(t *testing.T) {
	if NewService(Config{}).Available() {
		t.Fatal("expected unavailable with empty config")
	}
	s := NewService(Config{
		AccountSID: "AC123",
		AuthToken:  "token",
		FromNumber: "+15551234567",
	})
	if !s.Available() {
		t.Fatal("expected available with full config")
	}
}

func TestService_Send_RejectsEmptyRecipient(t *testing.T) {
	s := NewService(Config{AccountSID: "AC", AuthToken: "t", FromNumber: "+1"})
	if err := s.Send(context.Background(), "", "hi"); err == nil {
		t.Fatal("expected error for empty recipient")
	}
}

func TestService_Send_FailsWhenNotConfigured(t *testing.T) {
	s := NewService(Config{})
	if err := s.Send(context.Background(), "+15551234567", "hello"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
}

func TestRedactPhone(t *testing.T) {
	if redactPhone("+15551234567") != "****4567" {
		t.Fatal(redactPhone("+15551234567"))
	}
	if redactPhone("12") != "****" {
		t.Fatal(redactPhone("12"))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestService_Send_OpensCircuitBreakerOnHTTP5xx(t *testing.T) {
	s := NewService(Config{AccountSID: "AC123", AuthToken: "tok", FromNumber: "+15550001111"})
	calls := 0
	s.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(strings.NewReader(`{"message":"upstream down"}`)),
			}, nil
		}),
	}

	for i := 0; i < 5; i++ {
		if err := s.Send(context.Background(), "+15551234567", "hello"); err == nil {
			t.Fatalf("attempt %d: expected error on 503", i+1)
		}
	}
	err := s.Send(context.Background(), "+15551234567", "hello")
	if !errors.Is(err, resilience.ErrCircuitOpen) {
		t.Fatalf("expected circuit breaker open on 6th call, got %v (calls=%d)", err, calls)
	}
	if calls != 5 {
		t.Fatalf("expected short-circuit after 5 failures without hitting transport, got %d calls", calls)
	}
}
