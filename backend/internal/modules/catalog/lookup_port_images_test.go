package catalog

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func TestCatalogLookupPreservesPrimaryProductPhoto(t *testing.T) {
	url := "/uploads/custom-spice.jpg"
	for _, images := range [][]string{{}, {"/product-images/noor/v1/cumin.jpg"}} {
		t.Run(fmt.Sprintf("gallery_%d", len(images)), func(t *testing.T) {
			product, err := conv.ToStructResult[types.Product](map[string]any{
				"id": "spice", "image_url": url, "images": images,
			})
			if err != nil {
				t.Fatal(err)
			}
			row, err := productToMap(&product)
			if err != nil {
				t.Fatal(err)
			}
			if row["image_url"] != url {
				t.Fatalf("catalog lookup primary photo = %#v, want %q", row["image_url"], url)
			}
			if !reflect.DeepEqual(row["images"], images) {
				t.Fatalf("catalog gallery = %#v, want %#v", row["images"], images)
			}
		})
	}
}
