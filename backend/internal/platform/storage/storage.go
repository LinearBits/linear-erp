// Package storage persists uploaded files: S3 (or an S3-compatible service)
// in staging and production, the local filesystem in development.
package storage

import (
	"context"
	"fmt"
	"io"
	"path"
	"strings"
)

// Storage stores objects by key. Keys are slash-separated relative paths;
// implementations reject keys that would escape their root.
type Storage interface {
	Upload(ctx context.Context, key string, reader io.Reader, contentType string) error
	Download(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	// List returns every object under prefix, which names a folder and ends
	// with a slash ("<tenant>/"): "<tenant>" alone would match another tenant
	// whose id starts the same way.
	List(ctx context.Context, prefix string) ([]Object, error)
}

// Object is one stored file.
type Object struct {
	Key  string
	Size int64
}

// folderPrefix checks a List prefix: a folder below the root.
func folderPrefix(prefix string) (string, error) {
	folder := strings.TrimSuffix(prefix, "/")
	if folder == prefix || folder == "" || path.Clean(folder) != folder || path.IsAbs(folder) || strings.HasPrefix(folder, "..") || folder == "." {
		return "", fmt.Errorf("storage: %q does not name a folder", prefix)
	}
	return folder, nil
}

// NewStorage returns the Storage for provider: "local" (config base_dir) or
// "s3" (see NewS3Storage).
func NewStorage(provider string, config map[string]string) (Storage, error) {
	switch provider {
	case "local":
		if config["base_dir"] == "" {
			return nil, fmt.Errorf("local storage: base_dir is required")
		}
		return NewLocalStorage(config["base_dir"]), nil
	case "s3":
		return NewS3Storage(config)
	default:
		return nil, fmt.Errorf("unknown storage provider %q", provider)
	}
}
