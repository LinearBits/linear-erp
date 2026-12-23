package pluginkit

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/extensions"
)

func TestManifestExtendsIsValidated(t *testing.T) {
	if m := New("loyalty").Title("Loyalty").Extends("customer", extensions.Before, extensions.After).Build(); m.ValidationError != nil || len(m.Extends) != 2 {
		t.Fatalf("extends = %v, err = %v", m.Extends, m.ValidationError)
	}
	own := New("customers").Title("Customers").Entity("Customer", "customers").Extends("customer", extensions.Before).Build()
	if own.ValidationError == nil || !strings.Contains(own.ValidationError.Error(), "its own entity") {
		t.Fatalf("a module extended its own entity: %v", own.ValidationError)
	}
	misspelt := New("loyalty").Title("Loyalty").Extends("Customer", extensions.Before).Build()
	if misspelt.ValidationError == nil {
		t.Fatal("an entity in another spelling was accepted")
	}
}
