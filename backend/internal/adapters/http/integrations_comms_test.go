package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"strings"
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
)

type stubIntegrationEmailService struct {
	available bool
	err       error
	to        string
	subject   string
	body      string
}

func (s *stubIntegrationEmailService) Available() bool { return s.available }

func (s *stubIntegrationEmailService) SendRaw(_ context.Context, to, subject, htmlBody string) error {
	s.to = to
	s.subject = subject
	s.body = htmlBody
	return s.err
}

func TestIntegrationsHandler_SendEmail(t *testing.T) {
	h := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz)
	routes := h.Routes()

	t.Run("invalid JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader([]byte(`{`)))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code == http.StatusOK {
			t.Fatal("expected error status")
		}
	})

	t.Run("missing to", func(t *testing.T) {
		body := []byte(`{"subject":"s","body":"b"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("code %d", rr.Code)
		}
	})

	t.Run("missing subject and body", func(t *testing.T) {
		body := []byte(`{"to":"a@b.com"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("code %d", rr.Code)
		}
	})

	t.Run("stub when SMTP not configured", func(t *testing.T) {
		body := []byte(`{"to":"a@b.com","subject":"hi","body":"msg"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code == http.StatusOK {
			t.Fatalf("expected error status, got %d", rr.Code)
		}
		var env struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatal(err)
		}
		if env.Error.Message == "" {
			t.Fatalf("expected error message: %v", env)
		}
	})
}

func TestIntegrationsHandler_SendEmailUsesSharedResendServiceWithoutSMTP(t *testing.T) {
	emailSvc := &stubIntegrationEmailService{available: true}
	h := NewIntegrationsHandler(platformcfg.Config{
		ResendAPIKey: "configured-for-test",
		SMTPFrom:     "sender@example.com",
	}, nil, testNoAI, testAuthz).WithEmailService(emailSvc)
	body := []byte(`{"to":"Recipient <recipient@example.com>","subject":"Hello","body":"one\ntwo <unsafe>"}`)
	req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = withIntegrationTestAuthRequest(req, "tenant_admin")
	rr := httptest.NewRecorder()

	h.Routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
	if emailSvc.to != "recipient@example.com" || emailSvc.subject != "Hello" {
		t.Fatalf("delivery=%+v", emailSvc)
	}
	if emailSvc.body != "one<br>two &lt;unsafe&gt;" {
		t.Fatalf("body=%q, want escaped HTML with preserved newline", emailSvc.body)
	}
}

func TestIntegrationsHandler_SendEmailReturnsDeliveryFailure(t *testing.T) {
	emailSvc := &stubIntegrationEmailService{available: true, err: errors.New("provider unavailable")}
	h := NewIntegrationsHandler(platformcfg.Config{
		ResendAPIKey: "configured-for-test",
		SMTPFrom:     "sender@example.com",
	}, nil, testNoAI, testAuthz).WithEmailService(emailSvc)
	req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader(
		[]byte(`{"to":"recipient@example.com","subject":"Hello","html":"<p>hello</p>"}`),
	))
	req.Header.Set("Content-Type", "application/json")
	req = withIntegrationTestAuthRequest(req, "tenant_admin")
	rr := httptest.NewRecorder()

	h.Routes().ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
}

// /SendEmail is for integrations: a cashier (sale:create) cannot send
// arbitrary mail from the company's domain; receipts go through
// emailSaleReceipt.
func TestIntegrationsHandler_SendEmailRefusesCashier(t *testing.T) {
	emailSvc := &stubIntegrationEmailService{available: true}
	h := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz).WithEmailService(emailSvc)
	req := httptest.NewRequest(http.MethodPost, "/SendEmail", bytes.NewReader([]byte(`{"to":"a@b.com","subject":"s","body":"b"}`)))
	req.Header.Set("Content-Type", "application/json")
	req = withIntegrationTestAuthRequest(req, "cashier")
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden || emailSvc.to != "" {
		t.Fatalf("code=%d sent to %q", rr.Code, emailSvc.to)
	}
}

// /SendSMS is for integrations too: a cashier cannot text anyone from the
// company's sender.
func TestIntegrationsHandler_SendSMSRefusesCashier(t *testing.T) {
	h := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz)
	req := httptest.NewRequest(http.MethodPost, "/SendSMS", bytes.NewReader([]byte(`{"to":"+15551234567","body":"hello"}`)))
	req.Header.Set("Content-Type", "application/json")
	req = withIntegrationTestAuthRequest(req, "cashier")
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("code=%d", rr.Code)
	}
}

func TestIntegrationsHandler_SendSMS(t *testing.T) {
	h := NewIntegrationsHandler(platformcfg.Config{}, nil, testNoAI, testAuthz)
	routes := h.Routes()

	t.Run("missing to", func(t *testing.T) {
		body := []byte(`{"body":"x"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendSMS", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("code %d", rr.Code)
		}
	})

	t.Run("missing body", func(t *testing.T) {
		body := []byte(`{"to":"+15551234567"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendSMS", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("code %d", rr.Code)
		}
	})

	t.Run("stub when Twilio not configured", func(t *testing.T) {
		body := []byte(`{"to":"+15551234567","body":"hello"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendSMS", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, req)
		if rr.Code == http.StatusOK {
			t.Fatalf("expected error status, got %d", rr.Code)
		}
		var env struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatal(err)
		}
		if env.Error.Message == "" {
			t.Fatalf("expected error message: %v", env)
		}
	})

	t.Run("stub when Twilio missing auth token or sender", func(t *testing.T) {
		partial := NewIntegrationsHandler(platformcfg.Config{
			TwilioAccountSID: "AC123",
		}, nil, testNoAI, testAuthz)
		body := []byte(`{"to":"+15551234567","body":"hello"}`)
		req := httptest.NewRequest(http.MethodPost, "/SendSMS", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req = withIntegrationTestAuthRequest(req, "tenant_admin")
		rr := httptest.NewRecorder()
		partial.Routes().ServeHTTP(rr, req)
		if rr.Code != http.StatusNotImplemented {
			t.Fatalf("expected 501 for partial Twilio config, got %d: %s", rr.Code, rr.Body.String())
		}
	})
}

type fakeTwilioEgress struct {
	status int
	body   string
	form   neturl.Values
	path   string
}

func (f *fakeTwilioEgress) Do(_ context.Context, req *http.Request) (*http.Response, error) {
	raw, _ := io.ReadAll(req.Body)
	f.form, _ = neturl.ParseQuery(string(raw))
	f.path = req.URL.Path
	return &http.Response{StatusCode: f.status, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

// /SendSMS sends through the server's one Twilio client and outbound seam.
func TestIntegrationsHandler_SendSMSUsesTheSharedClient(t *testing.T) {
	cfg := platformcfg.Config{TwilioAccountSID: "AC123", TwilioAuthToken: "tok", TwilioFromNumber: "+15550001111"}
	send := func(egress *fakeTwilioEgress) *httptest.ResponseRecorder {
		h := NewIntegrationsHandler(cfg, nil, testNoAI, testAuthz).WithEgress(egress)
		req := httptest.NewRequest(http.MethodPost, "/SendSMS", bytes.NewReader([]byte(`{"to":"+15551234567","body":"hello"}`)))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		h.Routes().ServeHTTP(rr, withIntegrationTestAuthRequest(req, "tenant_admin"))
		return rr
	}

	sent := &fakeTwilioEgress{status: http.StatusCreated, body: `{"sid":"SM42"}`}
	rr := send(sent)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "SM42") {
		t.Fatalf("code=%d body=%s", rr.Code, rr.Body.String())
	}
	if sent.path != "/2010-04-01/Accounts/AC123/Messages.json" || sent.form.Get("To") != "+15551234567" || sent.form.Get("From") != "+15550001111" || sent.form.Get("Body") != "hello" {
		t.Fatalf("path=%s form=%v", sent.path, sent.form)
	}

	refused := send(&fakeTwilioEgress{status: http.StatusBadRequest, body: `{"code":21211,"message":"The 'To' number is not valid"}`})
	if refused.Code != http.StatusInternalServerError || strings.Contains(refused.Body.String(), "not valid") {
		t.Fatalf("a refusal answers 500 without Twilio's words: code=%d body=%s", refused.Code, refused.Body.String())
	}
}
