package logic

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEngineNumberKeepsWhatWasMeantAndRoundsOffTheNoise(t *testing.T) {
	cases := map[string]string{
		"0":                                    "0",
		"42":                                   "42",
		"-12.50":                               "-12.50",
		"0.30000000000000004":                  "0.3",
		"1.0999999999999999":                   "1.1",
		"453.92999999999995":                   "453.93",
		"-453.92999999999995":                  "-453.93",
		"7.000000000000001":                    "7",
		"99.99999999999999":                    "100",
		"99999999.990000002":                   "99999999.99",
		"33.333333333333336":                   "33.3333333333",
		"2.2737367544323206e-13":               "0",
		"1234567890123.4567":                   "1234567890123.46",
		"1234567890123456.8":                   "1234567890123457",
		"0.123456789012":                       "0.123456789012",
		"9007199254740993":                     "9007199254740993",
		"1e+21":                                "1000000000000000000000",
		"1.5e3":                                "1500",
		"-2.5E-3":                              "-0.0025",
		"1e-7":                                 "0.0000001",
		"7.9e28":                               "79000000000000000000000000000",
		"5.551115123125783e-17":                "0",
		"-5.551115123125783e-17":               "0",
		"-1e-40":                               "0",
		"0e999999999999":                       "0",
		"1e-999999999999":                      "0",
		"0.00000000000000000000000000010":      "0",
		"0.1000000000000000055511151231257827": "0.1",
		"12345678901234567890.12345678901234567890": "12345678901234567890",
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
	if got, ok := out["noise"].(float64); !ok || got != 0 {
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

// A shop that charges exactly its minimum price, or gives exactly the credit
// that is left, is within the rule.
func TestARuleMeetsWorkedOutNumbersAsPeopleWriteThem(t *testing.T) {
	table := `{"nodes":[{"id":"in","type":"inputNode","name":"in","position":{"x":0,"y":0}},
		{"id":"t","type":"decisionTableNode","name":"Limits","position":{"x":1,"y":0},"content":{"hitPolicy":"first",
			"inputs":[{"id":"p","name":"Price","field":"price"},{"id":"o","name":"Owed","field":"owed"},{"id":"l","name":"Lines","field":"lines[0].pct"}],
			"outputs":[{"id":"a","name":"Allowed","field":"allowed"}],
			"rules":[{"_id":"1","p":">= 1.1","o":"0","l":"7","a":"true"},{"_id":"2","p":"","o":"","l":"","a":"false"}]}},
		{"id":"out","type":"outputNode","name":"out","position":{"x":2,"y":0}}],
		"edges":[{"id":"e1","sourceId":"in","targetId":"t","type":"edge"},{"id":"e2","sourceId":"t","targetId":"out","type":"edge"}]}`
	three, limit, owed, given := 3.3, 1200.0, 746.07, 7.000000000000001
	out, err := NewZen().Evaluate([]byte(table), map[string]any{
		"price": three / 3,
		"owed":  limit - owed - 453.93,
		"lines": []map[string]any{{"pct": given}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["allowed"] != true {
		t.Fatalf("the rule answered %v for a price of 1.1, nothing owed and 7 percent", out)
	}
}
