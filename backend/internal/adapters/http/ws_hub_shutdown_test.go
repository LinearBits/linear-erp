package http

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestWSHub_PresenceConcurrentMutationsSafe(t *testing.T) {
	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			uid := fmt.Sprintf("user-%d", id)
			hub.TrackUser("t1", "c1", uid, UserPresence{Name: uid})
			hub.JoinDoc("t1", "c1", "doc-1", PresencePeer{UserID: uid, Name: uid})
			if id%2 == 0 {
				hub.LeaveDoc("t1", "c1", "doc-1", uid)
				hub.RemoveUser("t1", "c1", uid)
			}
		}(i)
	}
	wg.Wait()

	users := hub.tenantPresenceSnapshot("t1", "c1")
	peers := hub.docPeersSnapshot("t1", "c1", "doc-1")
	if len(users) != 10 || len(peers) != 10 {
		t.Fatalf("expected 10 remaining users and peers, got users=%d peers=%d", len(users), len(peers))
	}
}

func TestWSHub_StoppedUnblocksChannelSend(t *testing.T) {
	hub := NewWSHub()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		hub.Run(ctx)
		close(done)
	}()
	cancel()
	<-done

	c := &WSClient{hub: hub, send: make(chan []byte, 1), done: make(chan struct{})}
	select {
	case hub.register <- c:
		t.Fatalf("register succeeded on stopped hub")
	case <-hub.stoppedCh():
	case <-time.After(time.Second):
		t.Fatalf("hub.stoppedCh did not unblock register")
	}
	select {
	case hub.unregister <- c:
		t.Fatalf("unregister succeeded on stopped hub")
	case <-hub.stoppedCh():
	case <-time.After(time.Second):
		t.Fatalf("hub.stoppedCh did not unblock unregister")
	}
}
