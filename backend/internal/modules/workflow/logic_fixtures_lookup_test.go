package workflow

import "testing"

func TestUnmarshalGoldenFixtures(t *testing.T) {
	got, err := unmarshalGoldenFixtures(nil)
	if err != nil || got != nil {
		t.Fatalf("empty raw: got %#v err %v", got, err)
	}
	got, err = unmarshalGoldenFixtures([]byte(`[{"name":"ok","input":{"a":1},"expected":{"b":2}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "ok" {
		t.Fatalf("got %#v", got)
	}
}
