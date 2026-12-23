package workspacedata

// IsSecretColumn reports whether a column holds sign-in material or a key, which
// no copy of data carries.
func IsSecretColumn(name string) bool { return isSecretColumn(name) }

// WithoutSecrets returns a stored value with the secrets inside it replaced.
func WithoutSecrets(value, columnType string) string { return withoutSecrets(value, columnType) }
