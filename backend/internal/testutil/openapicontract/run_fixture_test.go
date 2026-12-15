package openapicontract

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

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
