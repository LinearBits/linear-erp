package openapicontract

import (
	"encoding/json"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimitedProbeDoesNotCountAsCoverage(t *testing.T) {
	op := Operation{DocumentedStatuses: map[int]bool{http.StatusTooManyRequests: true}}
	if outcome, _ := Classify(op, Result{StatusCode: http.StatusTooManyRequests}); outcome != OutcomeHard {
		t.Fatalf("a throttled request counted as %s", outcome)
	}
}

func TestContractTransportsUploadBillsAndStopAfterTheFirstEvent(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/api/v1/ai/bill/files":
			file, _, err := req.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			defer file.Close()
			if _, err := png.Decode(file); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusOK)
		case "/api/v1/workflow/tenants/example/events/stream":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(": connected\n\n"))
			w.(http.Flusher).Flush()
			<-req.Context().Done()
		}
	})
	server := httptest.NewServer(handler)
	defer server.Close()
	for _, transport := range []Transport{
		&HandlerTransport{Handler: handler},
		&HTTPTransport{Client: server.Client(), BaseURL: server.URL},
	} {
		if code, _, err := transport.Execute(http.MethodPost, "/api/v1/ai/bill/files", []byte("{}")); err != nil || code != http.StatusOK {
			t.Fatalf("bill upload: %d, %v", code, err)
		}
		if code, _, err := transport.Execute(http.MethodGet, "/api/v1/workflow/tenants/example/events/stream", nil); err != nil || code != http.StatusOK {
			t.Fatalf("event stream: %d, %v", code, err)
		}
	}
}

func TestRunnerPreparesEntityCollectionCreates(t *testing.T) {
	runner := Runner{
		Transport: &HandlerTransport{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if r.URL.Path == "/api/v1/entities/product" && body["name"] != "Product fixture" {
				t.Errorf("create body = %#v, want the prepared name", body)
			}
			if r.URL.Path == "/api/v1/entities/product/list" && len(body) != 0 {
				t.Errorf("list body = %#v, want an empty object", body)
			}
			w.WriteHeader(http.StatusOK)
		})},
		Registry: NewRegistry(nil),
		PrepareEntityCreate: func(op Operation, body map[string]any) error {
			if op.EntityName != "product" || op.PathTemplate != "/api/v1/entities/product" {
				t.Fatalf("unexpected fixture operation: %s", op.ID())
			}
			body["name"] = "Product fixture"
			return nil
		},
	}

	for _, path := range []string{"/api/v1/entities/product", "/api/v1/entities/product/list"} {
		op := Operation{Kind: KindEntity, EntityName: "product", Method: http.MethodPost, PathTemplate: path}
		if got := runner.execute(op); got.Err != nil || got.StatusCode != http.StatusOK {
			t.Fatalf("%s result = %#v", op.ID(), got)
		}
	}
}

func TestRunnerReportsEntityFixturePreparationError(t *testing.T) {
	fixtureErr := errors.New("required fixture is missing")
	runner := Runner{
		Registry: NewRegistry(nil),
		PrepareEntityCreate: func(Operation, map[string]any) error {
			return fixtureErr
		},
	}
	op := Operation{Kind: KindEntity, EntityName: "product", Method: http.MethodPost, PathTemplate: "/api/v1/entities/product"}
	if got := runner.execute(op); !errors.Is(got.Err, fixtureErr) || got.StatusCode != 0 {
		t.Fatalf("fixture result = %#v, want preparation error without dispatch", got)
	}
}
