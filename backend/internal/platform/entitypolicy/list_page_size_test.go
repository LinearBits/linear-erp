package entitypolicy

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/constants"
)

func TestMaxListPageSize_EntityOverride(t *testing.T) {
	Register("TestListCapEntity", Behavior{ListMaxPageSize: 75})
	if got := MaxListPageSize("TestListCapEntity"); got != 75 {
		t.Fatalf("MaxListPageSize() = %d, want 75", got)
	}
}

func TestMaxListPageSize_Default(t *testing.T) {
	if got := MaxListPageSize("UnknownEntityXYZ"); got != constants.MaxListSize {
		t.Fatalf("MaxListPageSize() = %d, want platform default %d", got, constants.MaxListSize)
	}
}

func TestMaxListPageSize_AuditLog(t *testing.T) {
	if got := MaxListPageSize("AuditLog"); got != 100 {
		t.Fatalf("MaxListPageSize(AuditLog) = %d, want 100", got)
	}
}
