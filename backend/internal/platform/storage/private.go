package storage

import "strings"

// PrivateFolder holds the files of a workspace that open only through a check
// of the reader's rights. It is out of reach of the public file route, whose
// keys are workspace/company/name.ext.
func PrivateFolder(tenantID string) string { return "private/" + strings.ToLower(tenantID) + "/" }
