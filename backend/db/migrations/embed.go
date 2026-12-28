// Package migrations embeds the ERP SQL migration files (`erp/*.sql`).
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed erp/*.sql
var rawFS embed.FS

// FS returns an fs.FS rooted at the directory containing `erp/*.sql`.
func FS() fs.FS {
	return rawFS
}
