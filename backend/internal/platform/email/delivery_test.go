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

// A host that can carry files gets them with the email's name; one that cannot
// still gets the email.
func TestSendWithFilesThroughTheHost(t *testing.T) {
	var plain int
	send := func(context.Context, string, string, string) error { plain++; return nil }
	pdf := Attachment{Filename: "Invoice 7.pdf", ContentType: "application/pdf", Content: []byte("%PDF")}

	var got Message
	carries := NewService(externalDeliverer{send: send, sendFiles: func(_ context.Context, m Message) error { got = m; return nil }})
	if err := carries.SendWithFiles(context.Background(), "a@shop.example", "Invoice 7", "<p>x</p>", "invoice/7", pdf); err != nil {
		t.Fatal(err)
	}
	if plain != 0 || len(got.Attachments) != 1 || got.Attachments[0].Filename != pdf.Filename || got.IdempotencyKey != "invoice/7" || got.To[0] != "a@shop.example" || got.HTML != "<p>x</p>" {
		t.Fatalf("sent %+v (plain sends %d)", got, plain)
	}
	if err := NewService(externalDeliverer{send: send}).SendWithFiles(context.Background(), "a@shop.example", "Invoice 7", "<p>x</p>", "", pdf); err != nil || plain != 1 {
		t.Fatalf("a host without files: %v, %d sends", err, plain)
	}
}
