package export

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type auditGrowingExportRepo struct {
	plugincaps.CRUDPort
	count int64
}

func (r auditGrowingExportRepo) Count(context.Context, string, map[string]any) (int64, error) {
	return r.count, nil
}

func (auditGrowingExportRepo) List(_ context.Context, _ string, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	var rows []map[string]any
	for i := offset; i < offset+limit && i < 603; i++ {
		rows = append(rows, map[string]any{"id": i})
	}
	return rows, 603, nil
}

func TestAuditHTTPExportGrowthCannotLookComplete(t *testing.T) {
	entitypolicy.RegisterEntitySupport("product", entitypolicy.SupportImplemented)
	for _, format := range []string{"csv", "json"} {
		t.Run(format, func(t *testing.T) {
			h := exportHandlerWithAdminScope(auditGrowingExportRepo{count: 601}, 601)
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"entity_name":"product","format":"`+format+`"}`))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			response := rec.Result()
			defer response.Body.Close()
			if rec.Code != http.StatusOK {
				t.Fatalf("late stream failure should retain committed 200 status, got %d", rec.Code)
			}
			if response.Trailer.Get("X-Export-Status") != "error" {
				t.Fatalf("missing failure trailer: %v", response.Trailer)
			}
			if format == "csv" && !strings.Contains(rec.Body.String(), "# EXPORT INCOMPLETE") {
				t.Fatal("partial CSV looks like a successful export")
			}
			if format == "json" && json.Valid(rec.Body.Bytes()) {
				t.Fatal("partial JSON looks like a successful export")
			}
		})
	}
}

func TestAuditHTTPExportPreflightRefusesOversizeDownload(t *testing.T) {
	entitypolicy.RegisterEntitySupport("product", entitypolicy.SupportImplemented)
	h := exportHandlerWithAdminScope(auditGrowingExportRepo{count: 603}, 601)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"entity_name":"product","format":"csv"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge || rec.Header().Get("Content-Disposition") != "" {
		t.Fatalf("oversize export response = %d (%v)", rec.Code, rec.Header())
	}
}
