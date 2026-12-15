package email

import (
	"context"
	"testing"
)

func TestNewDeliverer_PrefersResend(t *testing.T) {
	d := NewDeliverer(Config{
		ResendAPIKey: "re_test",
		From:         "onboarding@resend.dev",
		Host:         "smtp.example.com",
	})
	if _, ok := d.(*ResendSender); !ok {
		t.Fatalf("expected *ResendSender, got %T", d)
	}
}

func TestNewDeliverer_FallsBackToSMTP(t *testing.T) {
	d := NewDeliverer(Config{
		Host: "smtp.example.com",
		From: "noreply@example.com",
	})
	if _, ok := d.(*Sender); !ok {
		t.Fatalf("expected *Sender, got %T", d)
	}
}

func TestResendSender_Available(t *testing.T) {
	if !NewResendSender("re_x", "onboarding@resend.dev").Available() {
		t.Fatal("expected available")
	}
	if NewResendSender("", "onboarding@resend.dev").Available() {
		t.Fatal("expected unavailable without key")
	}
}

func TestResendSender_HeaderInjection(t *testing.T) {
	s := NewResendSender("re_x", "onboarding@resend.dev")
	if err := s.Send(context.Background(), "a\r\n@b.com", "subj", "<p>x</p>"); err == nil {
		t.Fatal("expected header injection error")
	}
}

func TestService_AvailableWithResend(t *testing.T) {
	svc := NewService(NewDeliverer(Config{
		ResendAPIKey: "re_test",
		From:         "onboarding@resend.dev",
	}))
	if !svc.Available() {
		t.Fatal("expected available")
	}
}
