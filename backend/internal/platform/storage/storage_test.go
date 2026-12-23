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

func TestLocalStorageListsOneFolder(t *testing.T) {
	s := NewLocalStorage(t.TempDir())
	ctx := context.Background()
	for _, key := range []string{"shop/a.txt", "shop/deep/b.txt", "shop-2/c.txt", "other/d.txt"} {
		if err := s.Upload(ctx, key, strings.NewReader("hello"), "text/plain"); err != nil {
			t.Fatal(err)
		}
	}
	found, err := s.List(ctx, "shop/")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, object := range found {
		got[object.Key] = object.Size
	}
	if len(got) != 2 || got["shop/a.txt"] != 5 || got["shop/deep/b.txt"] != 5 {
		t.Fatalf("List = %v, want the two files of shop alone", got)
	}
	if found, err := s.List(ctx, "nobody/"); err != nil || len(found) != 0 {
		t.Fatalf("a folder that does not exist = %v, %v", found, err)
	}
	for _, prefix := range []string{"", "/", "shop", "../", "shop/../other/"} {
		if found, err := s.List(ctx, prefix); err == nil {
			t.Errorf("List(%q) = %v, want an error", prefix, found)
		}
	}
}
