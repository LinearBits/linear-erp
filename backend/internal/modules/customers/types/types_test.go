package types

import "testing"

func TestListCustomersRequest_Normalize(t *testing.T) {
	t.Run("limit to size", func(t *testing.T) {
		req := ListCustomersRequest{Limit: 50}
		req.Normalize()
		if req.Size != 50 {
			t.Errorf("expected Size 50; got %d", req.Size)
		}
	})

	t.Run("size takes precedence", func(t *testing.T) {
		req := ListCustomersRequest{Size: 20, Limit: 50}
		req.Normalize()
		if req.Size != 20 {
			t.Errorf("expected Size 20; got %d", req.Size)
		}
	})
}
