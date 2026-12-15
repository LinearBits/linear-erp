package config

import (
	"strings"
	"testing"
)

func TestLoadStorageURLStyle(t *testing.T) {
	for _, tc := range []struct{ name, upload, backup, wantUpload, wantBackup, invalidKey string }{
		{"defaults", "", "", "path", "path", ""},
		{"railway", "virtual", "virtual", "virtual", "virtual", ""},
		{"independent backup", "path", "virtual", "path", "virtual", ""},
		{"invalid upload", "invalid", "path", "", "", "S3_URL_STYLE"},
		{"invalid backup", "path", "invalid", "", "", "BACKUP_S3_URL_STYLE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("JWT_SECRET", "test-secret")
			if tc.upload != "" {
				t.Setenv("S3_URL_STYLE", tc.upload)
			}
			if tc.backup != "" {
				t.Setenv("BACKUP_S3_URL_STYLE", tc.backup)
			}
			cfg, err := Load()
			if tc.invalidKey != "" {
				if err == nil || !strings.Contains(err.Error(), tc.invalidKey+" must be path or virtual") {
					t.Fatalf("error=%v; expected invalid %s", err, tc.invalidKey)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.S3URLStyle != tc.wantUpload || cfg.BackupS3URLStyle != tc.wantBackup {
				t.Fatalf("styles=%q/%q; expected %q/%q", cfg.S3URLStyle, cfg.BackupS3URLStyle, tc.wantUpload, tc.wantBackup)
			}
		})
	}
}
