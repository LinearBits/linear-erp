package online

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestMessagesRequiresOrderID(t *testing.T) {
	t.Parallel()
	s := &Service{}
	if _, err := s.Messages(context.Background(), MessagesRequest{}); !apperr.IsBadRequest(err) {
		t.Fatalf("expected validation error for missing order_id, got %v", err)
	}
}
