package pagination

import "testing"

func TestInt32Page(t *testing.T) {
	if Int32Page(0) != 0 || Int32Page(-1) != 0 {
		t.Fatal()
	}
	if Int32Page(5) != 5 {
		t.Fatal()
	}
	const maxInt32 = int(^uint32(0) >> 1)
	if Int32Page(maxInt32+1) != int32(maxInt32) {
		t.Fatal()
	}
}

func TestInt32Offset(t *testing.T) {
	if Int32Offset(0, 10) != 0 || Int32Offset(1, 10) != 0 {
		t.Fatal()
	}
	if Int32Offset(3, 10) != 20 {
		t.Fatal()
	}
}

func TestInt32Size(t *testing.T) {
	if Int32Size(0) != 0 || Int32Size(-1) != 0 {
		t.Fatal()
	}
	if Int32Size(100) != 100 {
		t.Fatal()
	}
}
