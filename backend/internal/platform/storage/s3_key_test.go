package storage

import "testing"

func TestS3ObjectKeyStaysUnderThePrefix(t *testing.T) {
	s := &S3Storage{prefix: "tenant/"}
	if got, err := s.objectKey("docs/a.pdf"); err != nil || got != "tenant/docs/a.pdf" {
		t.Fatalf("objectKey = %q, %v", got, err)
	}
	for _, key := range []string{"", " ", ".", "../other/secret", "/abs/key", "docs/../../x"} {
		if got, err := s.objectKey(key); err == nil {
			t.Errorf("objectKey(%q) = %q, want refused", key, got)
		}
	}
}
