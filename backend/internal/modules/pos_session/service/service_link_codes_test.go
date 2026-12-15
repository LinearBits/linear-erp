package service

import "testing"

func TestDeviceLinkCodes(t *testing.T) {
	hexCode, err := randomHex(4)
	if err != nil || len(hexCode) != 8 {
		t.Fatalf("hex = %q err=%v", hexCode, err)
	}
	code, err := generateNumericCode(6)
	if err != nil || len(code) != 6 {
		t.Fatalf("code = %q err=%v", code, err)
	}
}
