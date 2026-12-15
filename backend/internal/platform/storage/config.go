package storage

import "github.com/LinearBits/linear-erp/internal/platform/config"

// ForConfig returns the file storage the server is configured with: S3 (or
// an S3-compatible service) when STORAGE_PROVIDER says so, otherwise the
// local upload directory. Everything that stores or reads uploaded files
// builds its storage here, so they all see the same files.
func ForConfig(cfg config.Config) (Storage, error) {
	if cfg.StorageProvider == "s3" {
		return NewStorage("s3", map[string]string{
			"region":            cfg.S3Region,
			"bucket":            cfg.S3Bucket,
			"prefix":            cfg.S3Prefix,
			"endpoint":          cfg.S3Endpoint,
			"url_style":         cfg.S3URLStyle,
			"access_key_id":     cfg.S3AccessKeyID,
			"secret_access_key": cfg.S3SecretAccessKey,
		})
	}
	provider := cfg.StorageProvider
	if provider == "" {
		provider = "local"
	}
	return NewStorage(provider, map[string]string{"base_dir": cfg.FileUploadDir})
}
