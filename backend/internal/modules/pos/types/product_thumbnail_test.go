package types

import (
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

func TestPosCatalogPreservesProductThumbnail(t *testing.T) {
	url := "/product-images/noor/v1/cumin.jpg"
	product, err := conv.ToStructResult[Product](map[string]any{
		"id": "cumin", "image_url": url, "images": []string{url},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(product)
	if err != nil {
		t.Fatal(err)
	}
	var catalogRow map[string]any
	if err := json.Unmarshal(encoded, &catalogRow); err != nil {
		t.Fatal(err)
	}
	if catalogRow["image_url"] != url {
		t.Fatalf("catalog thumbnail = %#v, want %q", catalogRow["image_url"], url)
	}
	images, ok := catalogRow["images"].([]any)
	if !ok || len(images) != 1 || images[0] != url {
		t.Fatalf("catalog gallery = %#v, want thumbnail", catalogRow["images"])
	}
}
