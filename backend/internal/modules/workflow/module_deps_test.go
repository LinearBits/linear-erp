package workflow

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/email"
)

// A host without email passes a nil *email.Service. Wrapped in the nodes'
// interface it would look configured and panic on the first Available call.
func TestBuildEmailService_NilServiceIsNoService(t *testing.T) {
	var missing *email.Service
	if svc := buildEmailService(missing); svc != nil {
		t.Fatalf("a nil email service must stay nil, got %T", svc)
	}
	if svc := buildEmailService(email.NewService(nil)); svc == nil {
		t.Fatal("a configured email service was dropped")
	}
}
