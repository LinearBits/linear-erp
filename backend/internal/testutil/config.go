package testutil

import (
	"bytes"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/config"
)

// EncryptionKey is a fixed APP_ENCRYPTION_KEY for tests.
var EncryptionKey = bytes.Repeat([]byte{0x5a}, 32)

// Config returns the minimal valid configuration a service needs in a unit
// test: the test environment, an encryption key and the default POS device
// token lifetime.
func Config() config.Config {
	return config.Config{AppEnv: config.EnvTest, EncryptionKey: EncryptionKey, POSDeviceTTL: 30 * 24 * time.Hour}
}
