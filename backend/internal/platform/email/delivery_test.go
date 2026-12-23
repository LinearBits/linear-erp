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

func TestHostBridgeSendsFullMessagesWhole(t *testing.T) {
	var got []Message
	host := externalDeliverer{
		send: func(context.Context, string, string, string) error { t.Fatal("the plain sender was used"); return nil },
		sendMessage: func(_ context.Context, m Message) (string, error) {
			got = append(got, m)
			return "id-1", nil
		},
	}
	id, err := host.SendMessage(context.Background(), Message{
		To: []string{"a@example.com"}, ReplyTo: "shop@example.com", FromName: "Shop", Subject: "Hi", Text: "Hello",
		Attachments: []Attachment{{Filename: "a.csv", Content: []byte("x")}}, IdempotencyKey: "k",
	})
	if err != nil || id != "id-1" || len(got) != 1 {
		t.Fatalf("id=%q err=%v got=%d", id, err, len(got))
	}
	if got[0].ReplyTo != "shop@example.com" || got[0].FromName != "Shop" || got[0].IdempotencyKey != "k" || len(got[0].Attachments) != 1 {
		t.Fatalf("message lost fields: %#v", got[0])
	}
}

// A host that can carry files gets them with the email's name; one that cannot
// still gets the email.
func TestSendWithFilesThroughTheHost(t *testing.T) {
	var plain int
	send := func(context.Context, string, string, string) error { plain++; return nil }
	message := Message{
		To: []string{"a@shop.example"}, FromName: "Shop", ReplyTo: "shop@example.com", Subject: "Invoice 7", HTML: "<p>x</p>", IdempotencyKey: "invoice/7",
		Attachments: []Attachment{{Filename: "Invoice 7.pdf", ContentType: "application/pdf", Content: []byte("%PDF")}},
	}
	var got Message
	carries := NewService(externalDeliverer{send: send, sendMessage: func(_ context.Context, m Message) (string, error) { got = m; return "id", nil }})
	if err := carries.SendWithFiles(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if plain != 0 || len(got.Attachments) != 1 || got.IdempotencyKey != "invoice/7" || got.ReplyTo != "shop@example.com" || got.HTML != "<p>x</p>" {
		t.Fatalf("sent %+v (plain sends %d)", got, plain)
	}
	if err := NewService(externalDeliverer{send: send}).SendWithFiles(context.Background(), message); err != nil || plain != 1 {
		t.Fatalf("a host without files: %v, %d sends", err, plain)
	}
}
