package config

import (
	"fmt"
	"os"
	"strings"
)

// resolveDatabaseURLFromEnv selects the DSN based on DATABASE_CONNECTION:
//   - dev (default) → DATABASE_URL
//   - public → DATABASE_PUBLIC_URL
//   - prod → DATABASE_URL_PRODUCTION
//
// Railway: DATABASE_URL (private) + DATABASE_PUBLIC_URL (TCP proxy); set
// DATABASE_CONNECTION=public to use the proxy from your laptop.
func resolveDatabaseURLFromEnv(primary string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("DATABASE_CONNECTION")))

	switch mode {
	case "", "dev":
		dev := strings.TrimSpace(primary)
		if dev == "" {
			return "", fmt.Errorf("set DATABASE_URL for the dev connection")
		}
		return dev, nil
	case "public":
		public := strings.TrimSpace(os.Getenv("DATABASE_PUBLIC_URL"))
		if public == "" {
			return "", fmt.Errorf("DATABASE_CONNECTION=public requires DATABASE_PUBLIC_URL")
		}
		return public, nil
	case "prod":
		prod := strings.TrimSpace(os.Getenv("DATABASE_URL_PRODUCTION"))
		if prod == "" {
			return "", fmt.Errorf("DATABASE_CONNECTION=prod requires DATABASE_URL_PRODUCTION")
		}
		return prod, nil
	default:
		return "", fmt.Errorf("invalid DATABASE_CONNECTION %q (use dev, prod or public)", mode)
	}
}
