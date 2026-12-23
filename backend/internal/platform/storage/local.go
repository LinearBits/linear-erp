package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// LocalStorage keeps objects on the local filesystem under baseDir. It is for
// development: staging and production use S3.
type LocalStorage struct {
	baseDir string
}

// NewLocalStorage returns a Storage rooted at baseDir.
func NewLocalStorage(baseDir string) *LocalStorage {
	return &LocalStorage{baseDir: baseDir}
}

// path maps key to a file under baseDir, refusing keys that escape it.
func (s *LocalStorage) path(key string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(key))
	if clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("storage: invalid key %q", key)
	}
	return filepath.Join(s.baseDir, clean), nil
}

func (s *LocalStorage) Upload(ctx context.Context, key string, reader io.Reader, _ string) error {
	full, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "storage.local.mkdir_failed", "storage.LocalStorage.Upload", "mkdir", err)
	}
	f, err := os.Create(full) // #nosec G304 -- confined to baseDir by s.path
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "storage.local.create_failed", "storage.LocalStorage.Upload", "create", err)
	}
	if _, err := io.Copy(f, reader); err != nil {
		_ = f.Close()
		_ = os.Remove(full)
		return logging.LogInfraErrorAndReturn(ctx, "storage.local.write_failed", "storage.LocalStorage.Upload", "write", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(full)
		return logging.LogInfraErrorAndReturn(ctx, "storage.local.close_failed", "storage.LocalStorage.Upload", "close", err)
	}
	return nil
}

func (s *LocalStorage) Download(ctx context.Context, key string) (io.ReadCloser, error) {
	full, err := s.path(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full) // #nosec G304 -- confined to baseDir by s.path
	if errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "storage.local.open_failed", "storage.LocalStorage.Download", "open", err)
	}
	return f, nil
}

func (s *LocalStorage) Delete(ctx context.Context, key string) error {
	full, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return logging.LogInfraErrorAndReturn(ctx, "storage.local.remove_failed", "storage.LocalStorage.Delete", "remove", err)
	}
	return nil
}

func (s *LocalStorage) List(ctx context.Context, prefix string) ([]Object, error) {
	folder, err := folderPrefix(prefix)
	if err != nil {
		return nil, err
	}
	root, err := s.path(folder)
	if err != nil {
		return nil, err
	}
	var out []Object
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if file == root && errors.Is(walkErr, fs.ErrNotExist) {
				return fs.SkipAll
			}
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(s.baseDir, file)
		if err != nil {
			return err
		}
		out = append(out, Object{Key: filepath.ToSlash(rel), Size: info.Size()})
		return nil
	})
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "storage.local.list_failed", "storage.LocalStorage.List", "walk", err)
	}
	return out, nil
}
