package events

import "fmt"

const (
	// DefaultEventVersion is the envelope version written to outbox.schema_version.
	DefaultEventVersion = 1
	// DefaultSchemaVersion is the canonical schema identifier for domain events.
	DefaultSchemaVersion = "linearbits.events.v1"
)

// SchemaVersionFromInt maps a numeric envelope version to its schema string.
func SchemaVersionFromInt(version int) string {
	if version <= 0 {
		version = DefaultEventVersion
	}
	return fmt.Sprintf("linearbits.events.v%d", version)
}

// NormalizeEnvelope fills version and schema_version when absent so every
// published or persisted event carries a stable compatibility marker.
func (e *Event) NormalizeEnvelope() {
	if e.Version <= 0 {
		e.Version = DefaultEventVersion
	}
	if e.SchemaVersion == "" {
		e.SchemaVersion = SchemaVersionFromInt(e.Version)
	}
}
