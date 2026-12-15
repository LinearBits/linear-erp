package crud

import (
	"context"
	"testing"
)

func TestRequiredFieldsValidatorAcceptsTypedScalarValues(t *testing.T) {
	t.Parallel()

	validator := RequiredFieldsValidator{Fields: []string{"amount", "enabled"}}
	if err := validator.Validate(context.Background(), map[string]any{
		"amount":  12.5,
		"enabled": false,
	}); err != nil {
		t.Fatalf("typed scalar values must count as present: %v", err)
	}
}

func TestRequiredFieldsValidatorRejectsMissingAndBlankValues(t *testing.T) {
	t.Parallel()

	validator := RequiredFieldsValidator{Fields: []string{"amount", "name"}}
	if err := validator.Validate(context.Background(), map[string]any{"name": "  "}); err == nil {
		t.Fatal("expected missing amount and blank name to be rejected")
	}
}

// An update patch that changes a required number or flag is not refused as
// "required": only a blank or missing value in the patch is.
func TestUpdateValidationAcceptsTypedRequiredValuesInThePatch(t *testing.T) {
	t.Parallel()

	s := &CRUDService{cfg: EntityConfig{Validators: RequireFields("amount", "enabled", "name")}}
	patch := map[string]any{"amount": 7.5, "enabled": false}
	keys := map[string]struct{}{"amount": {}, "enabled": {}}
	if err := s.validateForUpdate(context.Background(), patch, keys, true); err != nil {
		t.Fatalf("typed values in the patch must count as present: %v", err)
	}
	blank := map[string]any{"name": " "}
	if err := s.validateForUpdate(context.Background(), blank, map[string]struct{}{"name": {}}, true); err == nil {
		t.Fatal("a blank required field in the patch must be refused")
	}
}
