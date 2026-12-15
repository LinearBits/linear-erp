package email

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
)

var composeTime = time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)

func parseComposed(t *testing.T, m Message) *mail.Message {
	t.Helper()
	raw, err := m.compose("ERP <no-reply@erp.example>", "<id-1@erp.example>", composeTime)
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	for _, line := range bytes.Split(raw, []byte("\r\n")) {
		if len(line) > 998 {
			t.Fatalf("composed line is %d bytes, over the SMTP limit", len(line))
		}
	}
	parsed, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("composed message does not parse: %v", err)
	}
	return parsed
}

func decodePart(t *testing.T, encoding string, body io.Reader) string {
	t.Helper()
	if encoding == "quoted-printable" {
		body = quotedprintable.NewReader(body)
	}
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read part: %v", err)
	}
	return string(data)
}

func TestComposeEncodesTheSubjectAndBody(t *testing.T) {
	subject := "فاتورة رقم ٤٢ — مستحقة الدفع"
	html := "<p>" + strings.Repeat("مرحبا ", 400) + "</p>"
	parsed := parseComposed(t, Message{To: []string{"a@example.com", "b@example.com"}, Subject: subject, HTML: html})

	rawSubject := parsed.Header.Get("Subject")
	if !strings.HasPrefix(rawSubject, "=?utf-8?q?") {
		t.Fatalf("a non-ASCII subject must be RFC 2047 encoded, got %q", rawSubject)
	}
	if decoded, err := new(mime.WordDecoder).DecodeHeader(rawSubject); err != nil || decoded != subject {
		t.Fatalf("subject decodes to %q (%v), want %q", decoded, err, subject)
	}
	if parsed.Header.Get("To") != "a@example.com, b@example.com" || parsed.Header.Get("Message-Id") != "<id-1@erp.example>" {
		t.Fatalf("headers = %v", parsed.Header)
	}
	if got := decodePart(t, parsed.Header.Get("Content-Transfer-Encoding"), parsed.Body); got != html {
		t.Fatalf("HTML body did not survive the transfer encoding")
	}
}

func TestComposeKeepsBccOutOfTheHeaders(t *testing.T) {
	parsed := parseComposed(t, Message{
		To: []string{"a@example.com"}, Cc: []string{"c@example.com"}, Bcc: []string{"hidden@example.com"},
		ReplyTo: "sales@example.com", Subject: "Hi", Text: "hello",
	})
	if parsed.Header.Get("Cc") != "c@example.com" || parsed.Header.Get("Reply-To") != "sales@example.com" {
		t.Fatalf("headers = %v", parsed.Header)
	}
	for name, values := range parsed.Header {
		if strings.Contains(strings.Join(values, " "), "hidden@example.com") {
			t.Fatalf("the Bcc recipient appears in the %s header", name)
		}
	}
	if !strings.HasPrefix(parsed.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("a text-only message must be text/plain, got %q", parsed.Header.Get("Content-Type"))
	}
}

func TestComposeAlternativeBodiesAndAttachments(t *testing.T) {
	file := bytes.Repeat([]byte{0x00, 0xff, 0x10}, 4000)
	parsed := parseComposed(t, Message{
		To: []string{"a@example.com"}, Subject: "Report", Text: "plain", HTML: "<b>rich</b>",
		Attachments: []Attachment{{Filename: "تقرير.pdf", ContentType: "application/pdf", Content: file}},
	})
	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/mixed" {
		t.Fatalf("content type = %q (%v), want multipart/mixed", mediaType, err)
	}
	mixed := multipart.NewReader(parsed.Body, params["boundary"])

	body, err := mixed.NextPart()
	if err != nil {
		t.Fatalf("body part: %v", err)
	}
	altType, altParams, _ := mime.ParseMediaType(body.Header.Get("Content-Type"))
	if altType != "multipart/alternative" {
		t.Fatalf("first part = %q, want multipart/alternative", altType)
	}
	alternatives := multipart.NewReader(body, altParams["boundary"])
	var seen []string
	for {
		part, err := alternatives.NextPart()
		if err != nil {
			break
		}
		partType, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		seen = append(seen, partType+"="+decodePart(t, "", part))
	}
	if strings.Join(seen, "|") != "text/plain=plain|text/html=<b>rich</b>" {
		t.Fatalf("alternatives = %v", seen)
	}

	attachment, err := mixed.NextPart()
	if err != nil {
		t.Fatalf("attachment part: %v", err)
	}
	if attachment.FileName() != "تقرير.pdf" || attachment.Header.Get("Content-Type") != "application/pdf" {
		t.Fatalf("attachment headers = %v", attachment.Header)
	}
	if got := decodeBase64(t, attachment); !bytes.Equal(got, file) {
		t.Fatalf("attachment content changed in transit (%d bytes)", len(got))
	}
}

func decodeBase64(t *testing.T, r io.Reader) []byte {
	t.Helper()
	encoded, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read attachment: %v", err)
	}
	decoded, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(bytes.ReplaceAll(encoded, []byte("\r\n"), nil))))
	if err != nil {
		t.Fatalf("decode attachment: %v", err)
	}
	return decoded
}

func TestMessageValidate(t *testing.T) {
	valid := Message{To: []string{"a@example.com"}, Subject: "s", Text: "x"}
	tests := []struct {
		name   string
		mutate func(*Message)
	}{
		{"no recipient", func(m *Message) { m.To = nil }},
		{"address with a display name", func(m *Message) { m.To = []string{"Ann <a@example.com>"} }},
		{"two addresses in one entry", func(m *Message) { m.To = []string{"a@example.com,b@example.com"} }},
		{"header injection through an address", func(m *Message) { m.Cc = []string{"a@example.com\r\nBcc: x@evil.example"} }},
		{"header injection through the subject", func(m *Message) { m.Subject = "hi\r\nBcc: x@evil.example" }},
		{"invalid reply-to", func(m *Message) { m.ReplyTo = "not an address" }},
		{"attachment without a name", func(m *Message) { m.Attachments = []Attachment{{Content: []byte("x")}} }},
		{"no body", func(m *Message) { m.Text = "" }},
	}
	if err := valid.validate(); err != nil {
		t.Fatalf("valid message rejected: %v", err)
	}
	for _, tc := range tests {
		m := valid
		tc.mutate(&m)
		if err := m.validate(); err == nil {
			t.Errorf("%s: expected a validation error", tc.name)
		}
	}
}

func TestSendMessageReportsWhenEmailIsNotConfigured(t *testing.T) {
	message := Message{To: []string{"a@example.com"}, Subject: "s", Text: "x"}
	for name, deliverer := range map[string]deliverer{"smtp": NewSender(Config{}), "resend": NewResendSender("", "")} {
		if _, err := NewService(deliverer).SendMessage(context.Background(), message); !errors.Is(err, ErrNotConfigured) {
			t.Errorf("%s: err = %v, want ErrNotConfigured", name, err)
		}
	}
	if _, err := NewSender(Config{Host: "smtp.example.com", From: "f@example.com"}).SendMessage(context.Background(), Message{}); err == nil {
		t.Error("an invalid message must be rejected before any delivery attempt")
	}
}

func TestEnvelopeAddress(t *testing.T) {
	if got := envelopeAddress("Linear Bits <no-reply@example.com>"); got != "no-reply@example.com" {
		t.Fatalf("envelopeAddress = %q", got)
	}
	if got := envelopeAddress("no-reply@example.com"); got != "no-reply@example.com" {
		t.Fatalf("envelopeAddress = %q", got)
	}
}
