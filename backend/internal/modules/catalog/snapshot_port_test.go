package catalog

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// readlessPort panics on any call: a blank id has nothing to read.
type readlessPort struct{ plugincaps.CRUDPort }

func TestSnapshotOfABlankIDDoesNotExist(t *testing.T) {
	port := NewCatalogProductSnapshotPort(readlessPort{})
	product, err := port.GetProductSnapshot(context.Background(), "")
	if err != nil || product == nil || product.Exists {
		t.Fatalf("product = %+v, err = %v", product, err)
	}
	variant, err := port.GetVariantSnapshot(context.Background(), "")
	if err != nil || variant == nil || variant.Exists {
		t.Fatalf("variant = %+v, err = %v", variant, err)
	}
}
