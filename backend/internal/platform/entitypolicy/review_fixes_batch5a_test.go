package entitypolicy

import (
	"reflect"
	"testing"
)

func TestParentPermissionResourcesIncludesSaleItem(t *testing.T) {
	got := ParentPermissionResources("SaleItem")
	want := []string{"sale", "pos"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParentPermissionResources(SaleItem) = %v, want %v", got, want)
	}
}
