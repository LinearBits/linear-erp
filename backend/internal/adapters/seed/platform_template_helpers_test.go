package seed

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestMustJSONHelpers(t *testing.T) {
	if string(mustJSONObj(nil)) != "{}" {
		t.Fatal("nil obj should be {}")
	}
	if string(mustJSONArr(nil)) != "[]" {
		t.Fatal("nil arr should be []")
	}
	obj := mustJSONObj(map[string]any{"k": "v"})
	var parsed map[string]any
	if err := json.Unmarshal(obj, &parsed); err != nil || parsed["k"] != "v" {
		t.Fatalf("obj marshal failed: %s", obj)
	}
	arr := mustJSONArr([]string{"a"})
	var arrParsed []string
	if err := json.Unmarshal(arr, &arrParsed); err != nil || len(arrParsed) != 1 {
		t.Fatalf("arr marshal failed: %s", arr)
	}
	if jsonOrNil(nil) != nil {
		t.Fatal("jsonOrNil nil should be nil")
	}
	if jsonOrNil(map[string]any{"x": 1}) == nil {
		t.Fatal("jsonOrNil object should not be nil")
	}
}

func TestIntValAndStrValDefault(t *testing.T) {
	if intVal(3.0, 0) != 3 || intVal("x", 7) != 7 {
		t.Fatal("intVal mismatch")
	}
	if strValDefault("", "def") != "def" || strValDefault("ok", "def") != "ok" {
		t.Fatal("strValDefault mismatch")
	}
}

func TestParseTime(t *testing.T) {
	before := time.Now()
	got := parseTime(nil)
	if got.Before(before) {
		t.Fatal("nil should use now")
	}
	fixed := parseTime("2020-01-02T03:04:05Z")
	if fixed.Format(time.RFC3339) != "2020-01-02T03:04:05Z" {
		t.Fatalf("got %v", fixed)
	}
	if parseTime("bad-date").Before(before) {
		t.Fatal("invalid should fall back to now")
	}
}

func TestReadJSONFile(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/data.json"
	payload := `[{"id":"1"}]`
	if err := os.WriteFile(path, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	if err := readJSONFile(path, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0]["id"] != "1" {
		t.Fatalf("got %#v", out)
	}
}
