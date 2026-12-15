package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestNewStorage(t *testing.T) {
	if s, err := NewStorage("local", map[string]string{"base_dir": t.TempDir()}); err != nil || s == nil {
		t.Fatalf("local: %v", err)
	}
	for _, provider := range []string{"", "local", "unknown"} {
		if _, err := NewStorage(provider, map[string]string{}); err == nil {
			t.Fatalf("provider %q without config: expected an error", provider)
		}
	}
}

func TestLocalStorage_UploadDownloadDelete(t *testing.T) {
	s := NewLocalStorage(t.TempDir())
	ctx := context.Background()
	if err := s.Upload(ctx, "a/b.txt", strings.NewReader("hello"), "text/plain"); err != nil {
		t.Fatal(err)
	}
	rc, err := s.Download(ctx, "a/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(got) != "hello" {
		t.Fatalf("downloaded %q", got)
	}
	if err := s.Delete(ctx, "a/b.txt"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "missing"); err != nil {
		t.Fatal(err)
	}
}

func TestLocalStorage_RejectsEscapingKeys(t *testing.T) {
	s := NewLocalStorage(t.TempDir())
	for _, key := range []string{"../x", "a/../../x", "/etc/passwd", "", "."} {
		if err := s.Upload(context.Background(), key, strings.NewReader("x"), "text/plain"); err == nil {
			t.Fatalf("key %q accepted", key)
		}
	}
}
