package http

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestStartRedisSubscriberSurvivesHandlerPanic(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	var delivered atomic.Int32
	StartRedisSubscriber(ctx, rdb, "test_sub", "test:channel", func(payload string) {
		if payload == "boom" {
			panic("bad message")
		}
		delivered.Add(1)
	})

	publishUntil := func(payload string, done func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !done() {
			if time.Now().After(deadline) {
				t.Fatalf("subscriber never handled %q", payload)
			}
			rdb.Publish(context.Background(), "test:channel", payload)
			time.Sleep(50 * time.Millisecond)
		}
	}

	publishUntil("ok", func() bool { return delivered.Load() > 0 })
	rdb.Publish(context.Background(), "test:channel", "boom")
	before := delivered.Load()
	// The panic ends that subscription; the loop must reconnect and keep delivering.
	publishUntil("ok", func() bool { return delivered.Load() > before })
}

func TestStartRedisSubscriberNilClientIsNoop(t *testing.T) {
	StartRedisSubscriber(context.Background(), nil, "test_sub", "c", func(string) { t.Fatal("unexpected message") })
}
