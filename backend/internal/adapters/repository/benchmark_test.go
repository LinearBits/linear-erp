package repository

import (
	"fmt"
	"testing"
)

func BenchmarkBuildWhereClause_NoFilters(b *testing.B) {
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = buildWhereClause("product", nil, 1)
	}
}

func BenchmarkBuildWhereClause_FiveFilters(b *testing.B) {
	filters := map[string]any{
		"tenant_id":  "t-1",
		"company_id": "c-1",
		"status":     "active",
		"category":   "electronics",
		"archived":   false,
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = buildWhereClause("product", filters, 1)
	}
}

func BenchmarkBuildWhereClause_WithInOperator(b *testing.B) {
	filters := map[string]any{
		"tenant_id": "t-1",
		"status":    map[string]any{"$in": []any{"active", "pending", "draft"}},
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = buildWhereClause("product", filters, 1)
	}
}

func BenchmarkBuildInsertParts_SmallPayload(b *testing.B) {
	payload := map[string]any{
		"id":        "test-id",
		"name":      "Test Product",
		"status":    "active",
		"tenant_id": "t-1",
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = buildInsertParts(payload)
	}
}

func BenchmarkBuildInsertParts_LargePayload(b *testing.B) {
	payload := make(map[string]any, 20)
	for j := 0; j < 20; j++ {
		payload[fmt.Sprintf("field_%d", j)] = fmt.Sprintf("value_%d", j)
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = buildInsertParts(payload)
	}
}

func BenchmarkResolveTable(b *testing.B) {
	repo := &PostgresEntityRepository{}
	entities := []string{"Product", "Sale", "Invoice", "Customer", "StockLevel", "CashierSession"}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = repo.resolveTable(entities[i%len(entities)])
	}
}

func BenchmarkNormalizeOffsetPagination(b *testing.B) {
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = normalizeOffsetPagination(50, int32(i%1000))
	}
}
