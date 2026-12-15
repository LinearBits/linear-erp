package service

import "testing"

func TestStockMovementItemNameNamesTheVariant(t *testing.T) {
	names := map[string]string{"p": "Shirt", "v": "Shirt - M / Black", "v2": ""}
	cases := []struct {
		cmd  stockMutationCommand
		want string
	}{
		{stockMutationCommand{ProductID: "p"}, "Shirt"},
		{stockMutationCommand{ProductID: "p", VariantID: "v"}, "Shirt - M / Black"},
		// A variant whose name could not be read falls back to the product.
		{stockMutationCommand{ProductID: "p", VariantID: "v2"}, "Shirt"},
	}
	for _, c := range cases {
		if got := stockMovementItemName(names, c.cmd); got != c.want {
			t.Errorf("stockMovementItemName(%+v) = %q, want %q", c.cmd, got, c.want)
		}
	}
}
