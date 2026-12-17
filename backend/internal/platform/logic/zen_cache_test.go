package logic

import (
	"fmt"
	"sync"
	"testing"
)

func simpleTableJDM(threshold int) []byte {
	return []byte(fmt.Sprintf(`{
  "nodes": [
    {"id": "in", "type": "inputNode", "name": "Input", "position": {"x": 0, "y": 0}},
    {"id": "tbl", "type": "decisionTableNode", "name": "Check", "position": {"x": 200, "y": 0}, "content": {
      "hitPolicy": "first",
      "inputs": [{"id": "i1", "name": "Amount", "field": "amount", "type": "expression"}],
      "outputs": [{"id": "o1", "name": "Allowed", "field": "allowed", "type": "expression"}],
      "rules": [
        {"_id": "r1", "i1": ">= %d", "o1": "true"},
        {"_id": "r2", "i1": "", "o1": "false"}
      ]
    }},
    {"id": "out", "type": "outputNode", "name": "Output", "position": {"x": 400, "y": 0}}
  ],
  "edges": [
    {"id": "e1", "sourceId": "in", "targetId": "tbl", "type": "edge"},
    {"id": "e2", "sourceId": "tbl", "targetId": "out", "type": "edge"}
  ]
}`, threshold))
}

func TestZenDecisionCache_HitsAndConcurrentEvaluations(t *testing.T) {
	ResetDecisionCache()
	jdm := simpleTableJDM(100)
	z := NewZen()

	before := GetDecisionCacheStats()
	const workers = 16
	const iters = 25
	var wg sync.WaitGroup
	errs := make(chan error, workers*iters)

	for w := range workers {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := range iters {
				amount := float64(50 + ((worker + i) % 2 * 100))
				want := amount >= 100
				out, err := z.Evaluate(jdm, map[string]any{"amount": amount})
				if err != nil {
					errs <- err
					return
				}
				if out["allowed"] != want {
					errs <- fmt.Errorf("amount=%v allowed=%v want=%v", amount, out["allowed"], want)
					return
				}
				exp, err := z.ExplainPath(jdm, map[string]any{"amount": amount})
				if err != nil {
					errs <- err
					return
				}
				if exp.Result["allowed"] != want || len(exp.Trace) == 0 {
					errs <- fmt.Errorf("explain mismatch: %+v", exp)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	after := GetDecisionCacheStats()
	if after.Hits <= before.Hits {
		t.Fatalf("expected cache hits to increase: before=%+v after=%+v", before, after)
	}
	if after.Size < 1 {
		t.Fatalf("expected compiled decision retained in cache, got size=%d", after.Size)
	}
}

func TestZenDecisionCache_EvictionUnderConcurrencyIsSafe(t *testing.T) {
	c := newDecisionCache(3)
	docs := make([][]byte, 12)
	for i := range docs {
		docs[i] = simpleTableJDM(i * 10)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := range 30 {
				doc := docs[(id+i)%len(docs)]
				entry, err := c.acquire(doc)
				if err != nil {
					errs <- err
					return
				}
				res, err := entry.decision.Evaluate([]byte(`{"amount":50}`))
				entry.release()
				if err != nil || len(res.Result) == 0 {
					errs <- fmt.Errorf("eval failed: %v", err)
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	stats := c.stats()
	if stats.Size > 3 || stats.Evictions == 0 {
		t.Fatalf("expected bounded LRU evictions (max=3), got %+v", stats)
	}
	c.reset()
	if got := c.stats().Size; got != 0 {
		t.Fatalf("expected empty cache after reset, got %d", got)
	}
}

func TestNeedsNumberSanitization_FastAndSlowPaths(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"small_ints_and_decimals", `{"amount":250.5,"qty":12,"neg":-42.75}`, false},
		{"scientific_inside_string_ignored", `{"note":"1e99 and 12345678901234567890","ok":true}`, false},
		{"escaped_quote_in_string", `{"note":"a\"1e99\"b","n":10}`, false},
		{"scientific_number", `{"tiny":5.55e-17}`, true},
		{"long_decimal", `{"precise":1234567890.123456789}`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsNumberSanitization([]byte(tc.raw)); got != tc.want {
				t.Fatalf("needsNumberSanitization(%s) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}
