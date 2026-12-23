package config

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
)

func (cfg *Config) setEncryptionKeys(raw *configRaw) error {
	current, previous, err := parseEncryptionKeys(raw.EncryptionKey, raw.EncryptionKeysPrevious)
	if err != nil {
		return err
	}
	cfg.EncryptionKey, cfg.EncryptionKeysPrevious = current, previous
	return nil
}

// RekeySecretsJob is what the command that seals stored secrets again needs. It
// reads none of the server's other settings, so it runs wherever these are set.
type RekeySecretsJob struct {
	// DatabaseURL belongs to a role that sees the rows of every workspace.
	DatabaseURL string
	Current     []byte
	Previous    [][]byte
}

// LoadRekeySecretsJob reads the RekeySecretsJob settings.
func LoadRekeySecretsJob() (RekeySecretsJob, error) {
	current, previous, err := parseEncryptionKeys(os.Getenv("APP_ENCRYPTION_KEY"), os.Getenv("APP_ENCRYPTION_KEY_PREVIOUS"))
	if err != nil {
		return RekeySecretsJob{}, err
	}
	if len(previous) == 0 {
		return RekeySecretsJob{}, errors.New("APP_ENCRYPTION_KEY_PREVIOUS is required: put the key you are replacing there")
	}
	job := RekeySecretsJob{Current: current, Previous: previous}
	for _, name := range []string{"RLS_BYPASS_DATABASE_URL", "OWNER_DATABASE_URL", "DATABASE_URL"} {
		if job.DatabaseURL = strings.TrimSpace(os.Getenv(name)); job.DatabaseURL != "" {
			return job, nil
		}
	}
	return RekeySecretsJob{}, errors.New("DATABASE_URL is required")
}

// parseEncryptionKeys decodes the current key and the comma-separated list of
// others. A key that appears twice is a mistake that would leave out the key
// the operator meant to list, so it is refused rather than dropped.
func parseEncryptionKeys(rawCurrent, rawPrevious string) ([]byte, [][]byte, error) {
	current, err := parseEncryptionKey("APP_ENCRYPTION_KEY", strings.TrimSpace(rawCurrent))
	if err != nil {
		return nil, nil, err
	}
	var previous [][]byte
	seen := [][]byte{current}
	for _, part := range strings.Split(rawPrevious, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		key, err := parseEncryptionKey("APP_ENCRYPTION_KEY_PREVIOUS", part)
		if err != nil {
			return nil, nil, err
		}
		for _, other := range seen {
			if bytes.Equal(key, other) {
				return nil, nil, errors.New("APP_ENCRYPTION_KEY_PREVIOUS repeats a key; list only the keys that differ from APP_ENCRYPTION_KEY")
			}
		}
		seen = append(seen, key)
		previous = append(previous, key)
	}
	return current, previous, nil
}

// parseEncryptionKey decodes one key: 32 random bytes as 64 hex characters
// (openssl rand -hex 32). Every environment requires APP_ENCRYPTION_KEY.
func parseEncryptionKey(setting, raw string) ([]byte, error) {
	if raw == "" {
		return nil, fmt.Errorf("%s is required (generate with: openssl rand -hex 32)", setting)
	}
	key, err := hex.DecodeString(raw)
	if err != nil || len(key) != secretbox.KeySize {
		return nil, fmt.Errorf("%s must be %d bytes as %d hex characters (openssl rand -hex 32)", setting, secretbox.KeySize, 2*secretbox.KeySize)
	}
	return key, nil
}
