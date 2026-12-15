package logicdefaults

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed logic_fixtures/*.json
var extendedFixturesFS embed.FS

// GoldenFixture is a single logic engine golden test case.
type GoldenFixture struct {
	Name        string                    `json:"name"`
	Label       string                    `json:"label,omitempty"`
	Description string                    `json:"description,omitempty"`
	Input       map[string]any            `json:"input"`
	Expected    map[string]any            `json:"expected"`
	Templates   map[string]map[string]any `json:"templates,omitempty"`
}

// ExtendedGoldenFixtures returns platform golden fixtures for extended catalog keys.
func ExtendedGoldenFixtures(logicKey string) ([]GoldenFixture, error) {
	if logicKey == "" {
		return nil, nil
	}
	fname := strings.ReplaceAll(logicKey, ".", "_") + ".json"
	data, err := extendedFixturesFS.ReadFile("logic_fixtures/" + fname)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read extended golden fixtures %q: %w", fname, err)
	}
	var fixtures []GoldenFixture
	if err := json.Unmarshal(data, &fixtures); err != nil {
		return nil, err
	}
	return fixtures, nil
}
