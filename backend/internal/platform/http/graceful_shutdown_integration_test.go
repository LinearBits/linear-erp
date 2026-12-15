//go:build integration

package http

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

// TestGracefulShutdown_InFlightCompletes_NewRequestsRejected verifies that when the server
// is shutting down, an in-flight request completes and new requests are rejected (connection closed or 503).
func TestGracefulShutdown_InFlightCompletes_NewRequestsRejected(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping graceful shutdown integration test in short mode")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	listener, err := net.Listen("tcp", "localhost:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(listener)
	}()

	addr := "http://" + listener.Addr().String()
	client := &http.Client{Timeout: 2 * time.Second}

	// Start in-flight request
	inFlightStatusChan := make(chan int, 1)
	go func() {
		req, reqErr := http.NewRequestWithContext(context.Background(), http.MethodGet, addr+"/slow", nil)
		if reqErr != nil {
			inFlightStatusChan <- 0
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			inFlightStatusChan <- 0
			return
		}
		defer resp.Body.Close()
		inFlightStatusChan <- resp.StatusCode
	}()

	time.Sleep(20 * time.Millisecond)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	inFlightStatus := <-inFlightStatusChan
	if inFlightStatus != http.StatusOK {
		t.Errorf("in-flight request should complete with 200, got %d", inFlightStatus)
	}

	// New request after shutdown should fail (connection refused or similar)
	req, reqErr := http.NewRequestWithContext(context.Background(), http.MethodGet, addr+"/slow", nil)
	if reqErr != nil {
		t.Fatalf("build request: %v", reqErr)
	}
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Error("new request after shutdown should fail")
	}
}
