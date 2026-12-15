package logic

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEngineNumberKeepsWhatTheEngineHoldsAndRoundsTheRest(t *testing.T) {
	cases := map[string]string{
		"0":                                    "0",
		"42":                                   "42",
		"-12.50":                               "-12.50",
		"0.30000000000000004":                  "0.30000000000000004",
		"1e+21":                                "1000000000000000000000",
		"1.5e3":                                "1500",
		"-2.5E-3":                              "-0.0025",
		"1e-28":                                "0.0000000000000000000000000001",
		"7.9e28":                               "79000000000000000000000000000",
		"5.551115123125783e-17":                "0.0000000000000000555111512313",
		"1.2345678901234567e-15":               "0.0000000000000012345678901235",
		"1e-29":                                "0",
		"5e-29":                                "0.0000000000000000000000000001",
		"-1e-40":                               "0",
		"0e999999999999":                       "0",
		"1e-999999999999":                      "0",
		"0.00000000000000000000000000010":      "0.0000000000000000000000000001",
		"0.1000000000000000055511151231257827": "0.1000000000000000055511151231",
		"12345678901234567890.12345678901234567890": "12345678901234567890.12345679",
		"79228162514264337593543950335":             "79228162514264337593543950335",
	}
	for in, want := range cases {
		got, err := engineNumber(json.Number(in), "input.x")
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if string(got) != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestEngineNumberRefusesWhatIsTooLarge(t *testing.T) {
	for _, in := range []string{"8e28", "1e40", "-1e40", "1.7976931348623157e308", "79228162514264337593543950336", "123456789012345678901234567890", "1e999999999999"} {
		if got, err := engineNumber(json.Number(in), "input.x"); err == nil {
			t.Errorf("%s: accepted as %s", in, got)
		} else if !strings.Contains(err.Error(), "input.x") {
			t.Errorf("%s: the error does not name the field: %v", in, err)
		}
	}
}

const passThroughJDM = `{"nodes":[{"id":"in","type":"inputNode","name":"in","position":{"x":0,"y":0}},{"id":"out","type":"outputNode","name":"out","position":{"x":1,"y":0}}],"edges":[{"id":"e","sourceId":"in","targetId":"out","type":"edge"}]}`

// Each of these numbers used to abort the process inside the engine.
func TestEvaluateSurvivesNumbersTheEngineCannotHold(t *testing.T) {
	a, b, c := 0.1, 0.2, 0.3
	noise := a + b - c // 5.551115123125783e-17 at run time
	out, err := NewZen().Evaluate([]byte(passThroughJDM), map[string]any{
		"noise":  noise,
		"tiny":   1e-40,
		"nested": map[string]any{"rows": []any{map[string]any{"rate": json.Number("0.1000000000000000055511151231257827")}}},
	})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got, _ := out["noise"].(float64); got < 5.5e-17 || got > 5.6e-17 {
		t.Errorf("noise came back as %v", out["noise"])
	}
	if got, ok := out["tiny"].(float64); !ok || got != 0 {
		t.Errorf("tiny came back as %v", out["tiny"])
	}

	_, err = NewZen().Evaluate([]byte(passThroughJDM), map[string]any{"order": map[string]any{"total": 1e40}})
	if err == nil || !strings.Contains(err.Error(), "input.order.total") {
		t.Errorf("a number too large was not refused by name: %v", err)
	}
}
