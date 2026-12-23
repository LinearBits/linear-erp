package email

import (
	"context"
	"errors"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type countedMail struct {
	sent int
	err  error
}

func (c *countedMail) Available() bool { return true }

func (c *countedMail) Send(context.Context, string, string, string) error {
	_, err := c.SendMessage(context.Background(), Message{})
	return err
}

func (c *countedMail) SendMessage(context.Context, Message) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	c.sent++
	return "id", nil
}

type allowance struct{ left int }

func (a *allowance) Take(_ context.Context, mails int) error {
	if mails > a.left {
		return &Refusal{Reason: "Enough for today.", Again: time.Now().Add(time.Hour)}
	}
	a.left -= mails
	return nil
}

func (a *allowance) GiveBack(_ context.Context, mails int) { a.left += mails }

func TestSharedAddressRefusesThePlatformsName(t *testing.T) {
	mail := &countedMail{}
	service := NewService(mail).WithSharedRules(nil, []string{"LinearBits", " ERP Escape ", ""})
	for name, allowed := range map[string]bool{
		"Nile Trading":         true,
		"Linear Optics":        true,
		"Bits and Pieces":      true,
		"":                     true,
		"LinearBits":           false,
		"The linear-bits team": false,
		"L1NEAR B1TS billing":  false,
		"Lіnеаr Bіts":          false,
		"Ｌｉｎｅａｒ Ｂｉｔｓ":          false,
		"Línear Bits":          false,
		"Erp.Escape Support":   false,
	} {
		_, err := service.SendMessage(context.Background(), Message{FromName: name, To: []string{"a@example.com"}, Subject: "x", HTML: "x"})
		var refusal *Refusal
		if refused := errors.As(err, &refusal); refused == allowed || (refused && !IsPermanent(err)) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestSharedAddressCountsWhatLeaves(t *testing.T) {
	mail, left := &countedMail{}, &allowance{left: 3}
	service := NewService(mail).WithSharedRules(left, nil)
	two := Message{To: []string{"a@example.com"}, Bcc: []string{"b@example.com"}, Subject: "x", HTML: "x"}
	ctx := context.Background()

	mail.err = errors.New("down")
	if _, err := service.SendMessage(ctx, two); err == nil || left.left != 3 {
		t.Fatalf("a mail that did not leave was counted: %v, %d left", err, left.left)
	}
	mail.err = nil
	if _, err := service.SendMessage(ctx, two); err != nil || left.left != 1 {
		t.Fatalf("got %v, %d left", err, left.left)
	}
	_, err := service.SendMessage(ctx, two)
	if IsPermanent(err) || mail.sent != 1 {
		t.Fatalf("over the limit: %v, sent %d", err, mail.sent)
	}
	if answer := DeliveryFailed(err); !apperr.IsConflict(answer) || apperr.ClientMessage(answer) != "Enough for today." {
		t.Errorf("the sender is told %v", answer)
	}
	if err := service.SendRaw(ctx, "a@example.com", "x", "x"); err != nil || left.left != 0 {
		t.Errorf("raw mail: %v, %d left", err, left.left)
	}
	if err := service.SendTemplate(ctx, "a@example.com", "x", TemplateNotification, NotificationData{Title: "x"}); err != nil {
		t.Errorf("the platform's own mail is not a workspace's: %v", err)
	}
}
