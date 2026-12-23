package email

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestAddresses(t *testing.T) {
	t.Parallel()
	got, err := Addresses(" pay@shop.test; Ana <ana@shop.test>, PAY@shop.test ")
	if err != nil || !slices.Equal(got, []string{"pay@shop.test", "ana@shop.test"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, raw := range []string{"", " , ", "not an address", "a@shop.test, nope", "a@shop.test\nb@shop.test"} {
		if _, err := Addresses(raw); err == nil {
			t.Errorf("%q was taken", raw)
		}
	}
	if _, err := Addresses("a@x.test,b@x.test,c@x.test,d@x.test,e@x.test,f@x.test,g@x.test,h@x.test,i@x.test,j@x.test,k@x.test"); err == nil {
		t.Error("eleven addresses were taken")
	}
}

func TestSendEach(t *testing.T) {
	t.Parallel()
	refused := errors.New("no such mailbox")
	var keys []string
	send := func(_ context.Context, m Message) error {
		if len(m.To) != 1 {
			t.Fatalf("one mail went to %v", m.To)
		}
		keys = append(keys, m.IdempotencyKey)
		if m.To[0] == "gone@shop.test" {
			return refused
		}
		return nil
	}
	reached, err := SendEach(t.Context(), send, Message{IdempotencyKey: "invoice/1"}, []string{"gone@shop.test", "pay@shop.test"})
	if !errors.Is(err, refused) || !slices.Equal(reached, []string{"pay@shop.test"}) {
		t.Fatalf("reached %v, %v", reached, err)
	}
	if keys[0] == keys[1] {
		t.Fatal("two people share one mail's key")
	}
	keys = nil
	if _, err := SendEach(t.Context(), send, Message{IdempotencyKey: "invoice/1"}, []string{"pay@shop.test"}); err != nil || keys[0] != "invoice/1" {
		t.Fatalf("a mail to one person keeps its key: %v, %v", keys, err)
	}
}
