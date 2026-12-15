//go:build !erp_custom

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestOpenAPIMetadata_FunctionsMatchRegistry(t *testing.T) {
	meta, err := BuildOpenAPIMetadata()
	if err != nil {
		t.Fatalf("BuildOpenAPIMetadata: %v", err)
	}
	if len(meta.Functions) == 0 {
		t.Fatal("expected function names from runtime registry")
	}

	swaggerPath := filepath.Join("..", "..", "..", "docs", "swagger", "swagger.json")
	raw, err := os.ReadFile(swaggerPath)
	if err != nil {
		t.Fatalf("read swagger.json: %v", err)
	}
	var spec struct {
		Registered []string `json:"x-registered-functions"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("decode swagger.json: %v", err)
	}
	if len(spec.Registered) == 0 {
		t.Fatal("swagger missing x-registered-functions")
	}

	metaFns := append([]string(nil), meta.Functions...)
	specFns := append([]string(nil), spec.Registered...)
	sort.Strings(metaFns)
	sort.Strings(specFns)

	metaSet := make(map[string]struct{}, len(metaFns))
	for _, name := range metaFns {
		metaSet[name] = struct{}{}
	}
	specSet := make(map[string]struct{}, len(specFns))
	for _, name := range specFns {
		specSet[name] = struct{}{}
	}

	var missing, extra []string
	for _, name := range metaFns {
		if _, ok := specSet[name]; !ok {
			missing = append(missing, name)
		}
	}
	for _, name := range specFns {
		if _, ok := metaSet[name]; !ok {
			extra = append(extra, name)
		}
	}
	if len(missing) == 0 && len(extra) == 0 {
		return
	}
	const maxDiff = 20
	trim := func(xs []string) []string {
		if len(xs) > maxDiff {
			return append(xs[:maxDiff], "...")
		}
		return xs
	}
	t.Fatalf("function set mismatch: missing_from_swagger=%v extra_in_swagger=%v (metadata=%d swagger=%d)",
		trim(missing), trim(extra), len(metaFns), len(specFns))
}
