package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func quotationHooks(repo *testutil.MockEntityRepository) salesDocumentHooks {
	return salesDocumentHooks{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}, doc: quotationDocument}
}

func TestQuotationDefaults_ValidityInTheCompanyTimezoneAndStandardTerms(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "timezone": "Africa/Cairo"})
	h := quotationHooks(repo)
	// 23:30 UTC on 9 Oct is already 10 Oct in Cairo.
	now := time.Date(2026, 10, 9, 23, 30, 0, 0, time.UTC)

	settings := salessettings.Defaults()
	data := map[string]any{}
	if err := h.applyQuotationDefaults(context.Background(), "c1", settings, data, now); err != nil {
		t.Fatal(err)
	}
	if data["valid_until"] != "2026-11-09" || data["terms"] != nil {
		t.Fatalf("defaults: valid_until=%v terms=%v, want 30 days from 10 Oct and no terms", data["valid_until"], data["terms"])
	}

	settings.QuotationValidityDays = 7
	settings.QuotationTerms = "50% advance"
	data = map[string]any{"valid_until": "2026-12-01"}
	if err := h.applyQuotationDefaults(context.Background(), "c1", settings, data, now); err != nil {
		t.Fatal(err)
	}
	if data["valid_until"] != "2026-12-01" || data["terms"] != "50% advance" {
		t.Fatalf("given date kept, terms filled: %+v", data)
	}
	// Cleared on the form: kept cleared.
	data = map[string]any{"valid_until": nil, "terms": ""}
	if err := h.applyQuotationDefaults(context.Background(), "c1", settings, data, now); err != nil {
		t.Fatal(err)
	}
	if data["valid_until"] != nil || data["terms"] != "" {
		t.Fatalf("cleared values were refilled: %+v", data)
	}

	settings.QuotationValidityDays = 0
	data = map[string]any{"terms": "Own terms"}
	if err := h.applyQuotationDefaults(context.Background(), "c1", settings, data, now); err != nil {
		t.Fatal(err)
	}
	if data["valid_until"] != nil || data["terms"] != "Own terms" {
		t.Fatalf("0 days leaves the quotation open-ended: %+v", data)
	}
}

func TestSalesDocumentNumberPrefixFollowsTheSettings(t *testing.T) {
	settings := salessettings.Defaults()
	if quotationDocument.numberPrefix(settings) != "QT" || salesOrderDocument.numberPrefix(settings) != "SO" {
		t.Fatal("default prefixes changed")
	}
	settings.QuotationPrefix, settings.SalesOrderPrefix = "QUO", "ORD"
	if quotationDocument.numberPrefix(settings) != "QUO" || salesOrderDocument.numberPrefix(settings) != "ORD" {
		t.Fatal("saved prefixes not used")
	}
}
