package service

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
)

// Unit tests have no database: payment numbers come from an in-memory series.
func init() {
	var mu sync.Mutex
	next := map[string]int64{}
	nextPaymentNumber = func(_ context.Context, _ db.DBTX, tenantID, companyID, series, prefix string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		key := tenantID + "|" + companyID + "|" + series
		next[key]++
		return docnumber.Format(prefix, next[key]), nil
	}
}
