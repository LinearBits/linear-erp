package http

import (
	"fmt"
	"testing"
)

func TestIsClientGoneWriteError(t *testing.T) {
	if !isClientGoneWriteError(fmt.Errorf("write tcp: broken pipe")) {
		t.Fatal("broken pipe should match")
	}
	if isClientGoneWriteError(fmt.Errorf("other error")) {
		t.Fatal("unrelated errors should not match")
	}
}
