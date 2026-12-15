package events

// Record changes. Every write of a record through the CRUD service (create,
// update, lifecycle action, or a module's own status write published with
// crud.PublishStatusChange) publishes exactly one event marked as its record
// change: the entity's own event for that change when it names one
// (product.created, purchase_order.approved, ...), else the generic
// entity.created, entity.updated or entity.status_changed. Further events
// of the same write (a status event next to an entity's update event) carry
// no mark. A "record created / updated / status changed" trigger therefore
// matches the one marked event of a write, never two.
const (
	// PayloadRecordChange is RecordCreated or RecordUpdated.
	PayloadRecordChange = "record_change"
	// PayloadOldStatus and PayloadNewStatus are set when the write moved the
	// record's status (new only, on a create).
	PayloadOldStatus = "old_status"
	PayloadNewStatus = "new_status"

	RecordCreated = "created"
	RecordUpdated = "updated"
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

// RecordChangeOf reports the record change an event is marked with, and the
// status it moved to ("" when the status did not move).
func RecordChangeOf(event Event) (change, newStatus string) {
	change, _ = event.Payload[PayloadRecordChange].(string)
	newStatus, _ = event.Payload[PayloadNewStatus].(string)
	return change, newStatus
}
