package nodes

import (
	"errors"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestErrorTextDropsTheLogCode(t *testing.T) {
	err := apperr.NotFound("Product", "p-1")
	if got := ErrorText(err); got == err.Error() || got == "" {
		t.Fatalf("ErrorText(%q) = %q", err.Error(), got)
	}
	plain := errors.New("dial tcp: refused")
	if ErrorText(plain) != plain.Error() {
		t.Fatal("a non-ERP error changed")
	}
}
