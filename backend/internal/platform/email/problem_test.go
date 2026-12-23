package email

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
)

type ownServer struct {
	server *Sender
	seen   []error
}

func (o *ownServer) Own(context.Context) (*Sender, error) { return o.server, nil }
func (o *ownServer) Sent(_ context.Context, err error)    { o.seen = append(o.seen, err) }

func TestMailToManyNeverLeavesFromTheSharedAddress(t *testing.T) {
	cfg, exchange := fakeSMTP(t)
	shared := 0
	company := &ownServer{}
	svc := NewService(NewDeliverer(Config{ExternalSendFunc: func(context.Context, string, string, string) error {
		shared++
		return nil
	}})).WithOwnServers(company)
	message := Message{
		To: []string{"amal@example.com"}, Subject: "Offers", Text: "Hello",
		UnsubscribeURL: "https://shop.example.com/stop/abc",
	}
	if _, err := svc.SendMessage(context.Background(), message); !errors.Is(err, ErrNoOwnServer) || shared != 0 {
		t.Fatalf("a company without its own server: %v, %d mails left", err, shared)
	}

	company.server = NewSender(cfg)
	if _, err := svc.SendMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"List-Unsubscribe: <https://shop.example.com/stop/abc>\r\n", "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"} {
		if !strings.Contains(exchange.data, want) {
			t.Errorf("the mail has no %q:\n%s", want, exchange.data)
		}
	}
	if shared != 0 || len(company.seen) != 1 || company.seen[0] != nil {
		t.Errorf("the mail went %d times through the shared address, outcomes %v", shared, company.seen)
	}

	message.UnsubscribeURL = "https://shop.example.com/stop/abc>\r\nBcc: x@example.com"
	if _, err := svc.SendMessage(context.Background(), message); err == nil || !IsPermanent(err) {
		t.Errorf("an address with a line break was taken: %v", err)
	}
}

func TestProblemNamesWhatToCheck(t *testing.T) {
	for want, err := range map[string]error{
		"user name and password": fmt.Errorf("authenticate: %w", &textproto.Error{Code: 535}),
		"send from this address": &textproto.Error{Code: 553},
		"No mail server":         &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host"}},
		"could not be reached":   &net.OpError{Op: "dial", Err: errors.New("connection refused")},
		"encrypted":              fmt.Errorf("smtp server x: %w", errNoEncryption),
		"does not take":          errors.New("smtp: server doesn't support AUTH"),
		"could not be used":      errors.New("something else"),
	} {
		if got := Problem(err); !strings.Contains(got, want) {
			t.Errorf("Problem(%v) = %q, want it to say %q", err, got, want)
		}
	}
}
