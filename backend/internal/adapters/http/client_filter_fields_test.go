package http

import (
	"context"
	"testing"
)

func TestEnsureFunctionPermission_NilRegistryFailsClosed(t *testing.T) {
	if err := ensureFunctionPermission(context.Background(), nil, nil, "anything"); err == nil {
		t.Fatal("a handler without a function registry must refuse, not panic or allow")
	}
}
