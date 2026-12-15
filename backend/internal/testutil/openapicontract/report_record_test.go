package openapicontract

import (
	"net/http"
	"testing"
)

func TestReportRetainsProblemDetailForDocumentedCreateRejection(t *testing.T) {
	report := NewReport()
	report.Record("catalog", Operation{
		Kind: KindEntity, EntityName: "product", Method: http.MethodPost,
		PathTemplate:       "/api/v1/entities/product",
		DocumentedStatuses: map[int]bool{http.StatusUnprocessableEntity: true},
	}, Result{StatusCode: http.StatusUnprocessableEntity, Body: []byte(`{"error":{"detail":"product name is required","request_id":"ignored"}}`)})

	entry := report.Modules["catalog"].Operations[0]
	if entry.Outcome != OutcomePass || entry.Detail != "product name is required" {
		t.Fatalf("documented rejection = %#v, want the normalized problem detail", entry)
	}
	if err := report.GateTenantEntityCreateCoverage(); err == nil {
		t.Fatal("entity create gate accepted a validation error")
	}
}
