package training_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestCheckGenericArchive_TrainingEnrollment(t *testing.T) {
	if err := entitypolicy.CheckGenericArchive("TrainingEnrollment", map[string]any{"status": "assigned"}); !apperr.IsConflict(err) {
		t.Fatalf("archiving assigned enrollment = %v, want Conflict", err)
	}
	for _, status := range []string{"completed", "cancelled"} {
		if err := entitypolicy.CheckGenericArchive("TrainingEnrollment", map[string]any{"status": status}); err != nil {
			t.Fatalf("archiving %s enrollment = %v, want nil", status, err)
		}
	}
}
