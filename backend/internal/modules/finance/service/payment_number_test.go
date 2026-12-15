package service

import (
	"context"
	"sync/atomic"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
)

// Unit tests run without a database: payments are numbered from a counter.
func init() {
	var n atomic.Int64
	allocatePaymentNumber = func(_ context.Context, _ db.DBTX, _, _, _, prefix string) (string, error) {
		return docnumber.Format(prefix, n.Add(1)), nil
	}
}
