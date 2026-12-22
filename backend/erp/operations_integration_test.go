//go:build integration

package erp

import (
	"context"
	"testing"
)

// The host's alert worker asks the running ERP itself, without /workerz or its
// token, so every part must be readable through the runtime's own pools.
func TestRuntimeReportsStoppedWorkToTheHost(t *testing.T) {
	ctx := context.Background()
	rt, _ := openIntegrationRuntime(ctx, t)
	if ops := rt.Operations(ctx); len(ops.Unavailable) != 0 {
		t.Fatalf("the ERP could not read %v", ops.Unavailable)
	}
}
