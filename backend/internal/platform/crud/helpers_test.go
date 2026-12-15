package crud

import (
	"testing"
)

func TestStringify(t *testing.T) {
	if Stringify("hello") != "hello" {
		t.Errorf("Stringify string")
	}
	if Stringify(nil) != "" {
		t.Errorf("Stringify nil")
	}
	if Stringify(42) != "" {
		t.Errorf("Stringify non-string")
	}
}
