package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/LinearBits/linear-bits/shared/egress"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

func main() {
	port := config.ResolveListenPort()
	for _, c := range port {
		if c < '0' || c > '9' {
			port = "8081"
			break
		}
	}

	client := egress.NewClient(egress.Options{Name: "erp_healthcheck", Timeout: 3 * time.Second})
	url := fmt.Sprintf("http://localhost:%s/healthz", port)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil) // #nosec G704
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: failed to create request: %v\n", err)
		os.Exit(1)
	}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: request to %s failed: %v\n", url, err)
		if resp != nil {
			_ = resp.Body.Close()
		}
		os.Exit(1)
	}

	if resp.StatusCode >= 500 {
		fmt.Fprintf(os.Stderr, "healthcheck: %s returned status %d\n", url, resp.StatusCode)
		_ = resp.Body.Close()
		os.Exit(1)
	}
	_ = resp.Body.Close()
}
