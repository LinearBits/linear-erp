package app

import (
	"fmt"
	"log/slog"
	"strings"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
)

func buildFileStorage(cfg platformcfg.Config) (storage.Storage, error) {
	provider := cfg.StorageProvider
	if provider == "" {
		provider = "local"
	}
	fileStorage, err := storage.ForConfig(cfg)
	if err != nil {
		logging.InfraEvent(
			logging.RootContext("server", "storage"), slog.LevelError, "server.boot.storage_init_failed",
			logging.ErrorAttr(err),
			slog.String("provider", provider),
			slog.String(logging.FieldFailureLocation, "app.buildFileStorage"),
			slog.String(logging.FieldFailureStep, "new_storage"),
		)
		return nil, fmt.Errorf("storage: %w", err)
	}
	return fileStorage, nil
}

func buildFilesHandler(cfg platformcfg.Config) (*platformhttp.FilesHandler, error) {
	fileStorage, err := buildFileStorage(cfg)
	if err != nil {
		logging.LogInfraFailure(logging.RootContext("server", "storage"), "server.boot.files_storage_failed", "app.buildFilesHandler", "build_file_storage", err)
		return nil, err
	}
	h := platformhttp.NewFilesHandler(fileStorage, cfg.FileUploadMaxMB*1024*1024)
	// Stored file URLs carry a permanent signature. FILES_SIGNING_KEY keeps them
	// independent of JWT secret rotation; without it JWT_SECRET signs. The JWT
	// secrets stay accepted so URLs stored before a switch or a rotation keep working.
	h = h.WithSigningKey([]byte(filesSigningKey(cfg)),
		[]byte(cfg.JWTSecret), []byte(cfg.JWTSecretPrevious))
	return h, nil
}

func filesSigningKey(cfg platformcfg.Config) string {
	if k := strings.TrimSpace(cfg.FilesSigningKey); k != "" {
		return k
	}
	return cfg.JWTSecret
}
