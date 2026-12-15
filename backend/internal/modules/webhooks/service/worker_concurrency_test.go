package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// One endpoint that holds its connection must not make every other workspace's
// deliveries wait behind it.
func TestProcessQueue_SlowEndpointDoesNotHoldOtherDeliveries(t *testing.T) {
	release := make(chan struct{})
	var fast atomic.Int32
	slowStarted := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "slow") {
			select {
			case slowStarted <- struct{}{}:
			default:
			}
			<-release
		} else {
			fast.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	item := func(id, path string) map[string]any {
		return map[string]any{
			"id": id, "webhook_id": "wh-1", "tenant_id": "t1",
			"event": "sale.created", "url": "https://8.8.8.8/" + path,
			"secret": testEncryptedSecret, "payload": map[string]any{},
			"status": "pending", "attempts": float64(0),
		}
	}
	repo := &stubWebhookRepo{listByEntity: map[string][]map[string]any{
		webhookQueueEntity: {item("q-slow", "slow"), item("q-1", "a"), item("q-2", "b"), item("q-3", "c")},
	}}
	svc := testDeliveryService(repo, srv)
	done := make(chan int, 1)
	go func() { done <- svc.processQueue(context.Background()) }()

	select {
	case <-slowStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the slow delivery did not start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for fast.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if fast.Load() != 3 {
		close(release)
		t.Fatalf("%d of 3 other deliveries went out while one endpoint was slow", fast.Load())
	}
	close(release)
	select {
	case attempted := <-done:
		if attempted != 4 {
			t.Fatalf("attempted=%d, want 4", attempted)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queue processing did not finish")
	}
}

// A delivery that ran out of attempts through lost claims is recorded as a
// dead letter with its payload and leaves the queue; it used to stay
// "pending" forever with no log.
func TestProcessQueue_DeadLettersDeliveriesPastTheirBudget(t *testing.T) {
	repo := &stubWebhookRepo{pastBudget: []map[string]any{{
		"id": "q-lost", "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1",
		"event": "sale.created", "url": "https://8.8.8.8/hook", "payload": map[string]any{"k": "v"},
		"status": "pending", "attempts": float64(5), "max_retries": float64(4),
	}}}
	svc := testDeliveryService(repo, httptest.NewServer(nil))
	if got := svc.processQueue(context.Background()); got != 0 {
		t.Fatalf("attempted=%d: a delivery past its budget is not sent again", got)
	}
	if repo.lastCreateEntity != webhookLogEntity || repo.lastCreated["dead_letter"] != true {
		t.Fatalf("no dead-letter log was written: entity=%q row=%#v", repo.lastCreateEntity, repo.lastCreated)
	}
	if repo.lastCreated["company_id"] != "c1" || repo.lastCreated["webhook_id"] != "wh-1" {
		t.Fatalf("dead-letter log = %#v", repo.lastCreated)
	}
	if repo.lastDeleteEntity != webhookQueueEntity || repo.lastDeleteID != "q-lost" {
		t.Fatalf("the row stayed in the queue: delete %q %q", repo.lastDeleteEntity, repo.lastDeleteID)
	}
}

// A delivery deferred behind an open breaker uses no attempt. For an endpoint
// that never comes back that meant an ever-growing queue; after a day it is
// dead-lettered instead.
func TestProcessDelivery_OldDeliveryBehindAnOpenBreakerIsDeadLettered(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	repo := &stubWebhookRepo{}
	svc := testDeliveryService(repo, srv)
	item := func(id string, queuedAt time.Time) map[string]any {
		return map[string]any{
			"id": id, "webhook_id": "wh-1", "tenant_id": "t1", "company_id": "c1",
			"event": "sale.created", "url": "https://8.8.8.8/down",
			"secret": testEncryptedSecret, "payload": map[string]any{"k": "v"},
			"status": "processing", "attempts": float64(0), "max_retries": float64(4),
			"created_at": queuedAt.UTC().Format(time.RFC3339),
		}
	}
	// Trip the breaker for the host.
	for i := 0; i < breakerMaxFailures+1; i++ {
		svc.processDelivery(context.Background(), item("trip", time.Now()))
	}
	repo.mu.Lock()
	repo.lastCreated, repo.lastCreateEntity, repo.lastDeleteID = nil, "", ""
	repo.mu.Unlock()

	if deferred := svc.processDelivery(context.Background(), item("fresh", time.Now())); !deferred {
		t.Fatal("the breaker should be open and defer a fresh delivery")
	}
	if repo.lastDeleteID == "fresh" || (repo.lastCreated != nil && repo.lastCreated["dead_letter"] == true) {
		t.Fatalf("a fresh delivery was dead-lettered: %#v", repo.lastCreated)
	}
	svc.processDelivery(context.Background(), item("day-old", time.Now().Add(-25*time.Hour)))
	if repo.lastCreateEntity != webhookLogEntity || repo.lastCreated["dead_letter"] != true {
		t.Fatalf("a day-old delivery behind a dead endpoint was not dead-lettered: %q %#v", repo.lastCreateEntity, repo.lastCreated)
	}
	if repo.lastDeleteID != "day-old" {
		t.Fatalf("it stayed in the queue (delete id %q)", repo.lastDeleteID)
	}
}
