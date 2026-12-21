package email

import (
	"context"
	"strings"
	"testing"
)

func TestExternalDelivererSendMessage(t *testing.T) {
	var gotTo, gotSubject, gotBody string
	d := externalDeliverer{send: func(_ context.Context, to, subject, body string) error {
		gotTo, gotSubject, gotBody = to, subject, body
		return nil
	}}
	id, err := d.SendMessage(context.Background(), Message{
		To:      []string{"owner@shop.example"},
		Subject: "Daily summary",
		Text:    "Total <100>",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "host-mail" {
		t.Fatalf("got id %q, want host-mail", id)
	}
	if gotTo != "owner@shop.example" || gotSubject != "Daily summary" {
		t.Fatalf("got to=%q subject=%q", gotTo, gotSubject)
	}
	if !strings.Contains(gotBody, "Total &lt;100&gt;") {
		t.Fatalf("expected escaped plain-text body, got %q", gotBody)
	}

	if _, err := d.SendMessage(context.Background(), Message{
		To:          []string{"owner@shop.example"},
		Subject:     "PDF",
		HTML:        "<p>hi</p>",
		Attachments: []Attachment{{Filename: "invoice.pdf", Content: []byte("pdf")}},
	}); err == nil {
		t.Fatal("expected error when attachments are passed to host mail bridge")
	}
}
