package events

import "strings"

// Record changes. Every write of a record through the CRUD service (create,
// update, delete, lifecycle action, or a module's own write announced with
// crud.PublishCreated, PublishUpdated, PublishStatusChange or PublishDeleted)
// publishes exactly one event marked as its record change: the entity's own
// event for that change when it names one (product.created,
// purchase_order.approved, ...), else the generic entity.created,
// entity.updated, entity.status_changed or entity.deleted. Further events of
// the same write (a status event next to an entity's update event) carry no
// mark. A "record created / updated / status changed / deleted" trigger
// therefore matches the one marked event of a write, never two.
const (
	// PayloadRecordChange is RecordCreated, RecordUpdated or RecordDeleted.
	PayloadRecordChange = "record_change"
	// PayloadOldStatus and PayloadNewStatus are set when the write moved the
	// record's status (new only, on a create).
	PayloadOldStatus = "old_status"
	PayloadNewStatus = "new_status"

	// PayloadAboutType is the kind of record a note, a comment or a file belongs
	// to. Such a record keeps it in a column of its own named entity_type, where
	// an event names the kind of the note itself.
	PayloadAboutType = "about_type"

	RecordCreated = "created"
	RecordUpdated = "updated"
	RecordDeleted = "deleted"
)

// MarkRecordChange stamps payload as the record change of its write and
// returns it. oldStatus and newStatus are recorded when the status moved.
func MarkRecordChange(payload map[string]any, change, oldStatus, newStatus string) map[string]any {
	if payload == nil {
		payload = make(map[string]any)
	}
	payload[PayloadRecordChange] = change
	if newStatus != "" && newStatus != oldStatus {
		payload[PayloadNewStatus] = newStatus
		if oldStatus != "" {
			payload[PayloadOldStatus] = oldStatus
		}
	}
	return payload
}

// NameRecord writes the kind of record an event is about into its payload. What
// the record says in an entity_type of its own stays readable as about_type.
func NameRecord(payload map[string]any, entityType string) {
	if own, _ := payload["entity_type"].(string); own != "" && !strings.EqualFold(own, entityType) {
		payload[PayloadAboutType] = own
	}
	payload["entity_type"] = entityType
}

// RecordChangeOf reports the record change an event is marked with, and the
// status it moved to ("" when the status did not move).
func RecordChangeOf(event Event) (change, newStatus string) {
	change, _ = event.Payload[PayloadRecordChange].(string)
	newStatus, _ = event.Payload[PayloadNewStatus].(string)
	return change, newStatus
}
