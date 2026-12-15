package seed

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func strVal(v any) string {
	if v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func loadIDSetMerged(seedDataDir, profile, filename string) (map[string]bool, error) {
	data, err := readMergedFile(seedDataDir, profile, filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: read: %w", filename, err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", filename, err)
	}
	ids := make(map[string]bool, len(items))
	for _, item := range items {
		if id, ok := item["id"].(string); ok && id != "" {
			ids[id] = true
		}
	}
	return ids, nil
}

func loadCompanyTenantMapMerged(seedDataDir, profile, filename string) (map[string]string, error) {
	data, err := readMergedFile(seedDataDir, profile, filename)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: read: %w", filename, err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", filename, err)
	}
	m := make(map[string]string, len(items))
	for _, item := range items {
		id, _ := item["id"].(string)
		tid, _ := item["tenant_id"].(string)
		if id != "" {
			m[id] = tid
		}
	}
	return m, nil
}

func floatVal(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case string:
		if t == "" {
			return 0, true
		}
		f, err := strconv.ParseFloat(t, 64)
		if err == nil {
			return f, true
		}
		return 0, false
	case nil:
		return 0, true
	}
	return 0, false
}

func isValidSeedDate(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	if !ok {
		return false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999", // Handle microseconds without timezone
		"2006-01-02T15:04:05",        // Handle without fractional seconds or timezone
		"2006-01-02 15:04:05",
		"2006-01-02",
	} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}
