package events

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestPublishSkipping_RetriesOnlyFailedSubscribers(t *testing.T) {
	bus := NewBus()
	var errCalls, okCalls int
	fail := true
	bus.Subscribe("t.err", "flaky", func(context.Context, Event) error {
		errCalls++
		if fail {
			return errors.New("db down")
		}
		return nil
	})
	bus.Subscribe("t.err", "steady", func(context.Context, Event) error { okCalls++; return nil })

	ok, succeeded := bus.PublishSkipping(context.Background(), Event{Type: "t.err"}, nil)
	if ok {
		t.Fatal("a returned error must report a failed delivery")
	}
	if !reflect.DeepEqual(succeeded, []string{"steady"}) {
		t.Fatalf("succeeded=%v want [steady]", succeeded)
	}
	// The outbox persists the names, so the retry (on any replica) skips them.
	delivered := map[string]bool{"steady": true}
	fail = false
	ok, succeeded = bus.PublishSkipping(context.Background(), Event{Type: "t.err"}, delivered)
	if !ok || !reflect.DeepEqual(succeeded, []string{"flaky"}) {
		t.Fatalf("retry ok=%v succeeded=%v", ok, succeeded)
	}
	if errCalls != 2 || okCalls != 1 {
		t.Fatalf("retry must re-run only the failed subscriber: err=%d ok=%d", errCalls, okCalls)
	}
}

func TestSubscribe_NamesAreUniquePerEventReach(t *testing.T) {
	bus := NewBus()
	noop := func(context.Context, Event) error { return nil }
	cases := []struct {
		eventType Type
		name      string
		want      string
	}{
		{"a", "cache", "cache"},
		{"b", "cache", "cache"}, // different type: events never reach both
		{"a", "cache", "cache#2"},
		{"*", "cache", "cache#3"}, // wildcard shares events with a and b
		{"c", "cache", "cache"},   // c only shares events with the wildcard (cache#3)
		{"a", unroutableSubscriberName, unroutableSubscriberName + "#2"},
	}
	for _, tc := range cases {
		if got := bus.Subscribe(tc.eventType, tc.name, noop).Name; got != tc.want {
			t.Fatalf("Subscribe(%q, %q) name=%q want %q", tc.eventType, tc.name, got, tc.want)
		}
	}
}

func TestSubscribe_RequiresName(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("an unnamed subscriber must be refused")
		}
	}()
	NewBus().Subscribe("a", " ", func(context.Context, Event) error { return nil })
}

func TestPublishSkipping_UnroutableHandlerIsTracked(t *testing.T) {
	bus := NewBus()
	calls := 0
	bus.SetUnroutableHandler(func(context.Context, Event) error { calls++; return nil })
	ok, succeeded := bus.PublishSkipping(context.Background(), Event{Type: "none"}, nil)
	if !ok || calls != 1 || !reflect.DeepEqual(succeeded, []string{unroutableSubscriberName}) {
		t.Fatalf("ok=%v calls=%d succeeded=%v", ok, calls, succeeded)
	}
	bus.PublishSkipping(context.Background(), Event{Type: "none"}, map[string]bool{unroutableSubscriberName: true})
	if calls != 1 {
		t.Fatalf("delivered unroutable handler ran again: calls=%d", calls)
	}
}
