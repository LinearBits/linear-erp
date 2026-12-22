package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestHasDegradedJobStatus(t *testing.T) {
	tests := []struct {
		name string
		jobs map[string]string
		want bool
	}{
		{
			name: "all ok",
			jobs: map[string]string{
				"cleanup": "ok",
				"audit":   "ok",
			},
			want: false,
		},
		{
			name: "recent failure",
			jobs: map[string]string{
				"cleanup": "recent_failure",
				"audit":   "ok",
			},
			want: true,
		},
		{
			name: "other non ok status",
			jobs: map[string]string{
				"cleanup": "degraded",
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hasDegradedJobStatus(tt.jobs)
			if got != tt.want {
				t.Fatalf("hasDegradedJobStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWorkerStatsHandler(t *testing.T) {
	h := WorkerStatsHandler(func(context.Context) map[string]any {
		return map[string]any{
			"audit": map[string]any{
				"queue_depth": 4,
			},
		}
	})

	req := httptest.NewRequest("GET", "/workerz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("data missing or invalid: %T", body["data"])
	}
	if got, _ := data["status"].(string); got != "ok" {
		t.Fatalf("status=%q, want ok", got)
	}
	if _, ok := data["stats"].(map[string]any); !ok {
		t.Fatalf("stats missing or invalid: %T", data["stats"])
	}
}
