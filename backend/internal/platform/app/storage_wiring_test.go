package app

import (
	"testing"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestBuildFileStorage_Local(t *testing.T) {
	cfg := platformcfg.Config{
		StorageProvider: "",
		FileUploadDir:   t.TempDir(),
		EncryptionKey:   testutil.EncryptionKey,
	}
	s, err := buildFileStorage(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s == nil {
		t.Fatal("nil storage")
	}
}

func TestBuildFilesHandler_Local(t *testing.T) {
	cfg := platformcfg.Config{
		FileUploadDir:   t.TempDir(),
		EncryptionKey:   testutil.EncryptionKey,
		FileUploadMaxMB: 1,
	}
	h, err := buildFilesHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if h == nil {
		t.Fatal("nil handler")
	}
}
