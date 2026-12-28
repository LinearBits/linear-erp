package resilience

import (
	"errors"
	"testing"
)

func TestEndpointError(t *testing.T) {
	if EndpointError(nil, 200) != nil {
		t.Fatal("200")
	}
	if err := EndpointError(nil, 503); err == nil || err.Error() != "endpoint returned status 503" {
		t.Fatalf("503 = %v", err)
	}
	sentinel := errors.New("down")
	if !errors.Is(EndpointError(sentinel, 500), sentinel) {
		t.Fatal("expected the original error")
	}
}
