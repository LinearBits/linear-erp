package openapicontract

import (
	"net/http"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
)

func TestSynthesizeOperationBodyUsesValidBusinessFields(t *testing.T) {
	status := openapi3.NewStringSchema()
	status.Default = "active"
	schema := &openapi3.Schema{
		Type:     &openapi3.Types{"object"},
		Required: []string{"currency", "from_currency", "to_currency", "timezone", "fiscal_year", "status", "appointment_start", "appointment_end"},
		Properties: openapi3.Schemas{
			"currency":          &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"from_currency":     &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"to_currency":       &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"timezone":          &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"fiscal_year":       &openapi3.SchemaRef{Value: openapi3.NewStringSchema()},
			"status":            &openapi3.SchemaRef{Value: status},
			"appointment_start": &openapi3.SchemaRef{Value: openapi3.NewDateTimeSchema()},
			"appointment_end":   &openapi3.SchemaRef{Value: openapi3.NewDateTimeSchema()},
		},
	}
	op := Operation{Kind: KindEntity, EntityName: "sample", Method: http.MethodPost, PathTemplate: "/api/v1/entities/sample"}
	body := SynthesizeOperationBody(schema, NewRegistry(nil), op)
	want := map[string]string{
		"currency": "USD", "from_currency": "USD", "to_currency": "EUR", "timezone": "UTC",
		"fiscal_year": time.Now().UTC().Format("2006"), "status": "active",
	}
	for field, expected := range want {
		if body[field] != expected {
			t.Errorf("%s = %v, want %s", field, body[field], expected)
		}
	}
	start, startErr := time.Parse(time.RFC3339, body["appointment_start"].(string))
	end, endErr := time.Parse(time.RFC3339, body["appointment_end"].(string))
	if startErr != nil || endErr != nil || !start.After(time.Now()) || !end.After(start) {
		t.Fatalf("appointment window = %v to %v, want a future increasing window", body["appointment_start"], body["appointment_end"])
	}
}
