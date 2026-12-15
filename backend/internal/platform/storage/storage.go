// Package storage persists uploaded files: S3 (or an S3-compatible service)
// in staging and production, the local filesystem in development.
package storage

import (
	"context"
	"fmt"
	"io"
)

// Storage stores objects by key. Keys are slash-separated relative paths;
// implementations reject keys that would escape their root.
type Storage interface {
	Upload(ctx context.Context, key string, reader io.Reader, contentType string) error
	Download(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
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
