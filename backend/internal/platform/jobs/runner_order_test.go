package jobs

import "testing"

func TestSortJobSpecs(t *testing.T) {
	specs := []jobSpec{{name: "b"}, {name: "a", critical: true}, {name: "c", critical: true}}
	sortJobSpecs(specs)
	if specs[0].name != "a" || specs[1].name != "c" || specs[2].name != "b" {
		t.Fatalf("order = %s %s %s", specs[0].name, specs[1].name, specs[2].name)
	}
}
