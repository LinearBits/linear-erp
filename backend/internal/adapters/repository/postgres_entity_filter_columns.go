package repository

import (
	"context"
	"strings"
)

// defaultListColumnsByEntity maps canonical entity keys to lean list/filter projections.
// Detail/get still returns full rows. Omitted columns are typically heavy JSONB blobs.
var defaultListColumnsByEntity = map[string][]string{
	"auditlog": defaultAuditLogListColumns,
	"sale": {
		"id", "tenant_id", "company_id", "invoice_number", "customer_id", "customer_name",
		"sale_number", "sale_date",
		"total", "subtotal", "tax", "discount", "currency", "status",
		// cashier_name is what the sales lists and the POS admin display show
		// for the cashier; cashier_id alone names nobody.
		"payment_method", "register_id", "cashier_id", "cashier_name", "session_id",
		"created_at", "updated_at", "voided_at", "notes",
		// return_status drives the "partially / fully returned" badges on
		// listed sales (POS recent sales, order details, refund picker).
		"return_status",
		"items", "raw_payload",
	},
	"salesorder": {
		"id", "tenant_id", "company_id", "order_number", "customer_id", "customer_name",
		"order_date", "total", "status", "payment_status", "has_backorder", "created_at", "updated_at",
		// raw_payload carries the rule decisions (logic_applied) the detail shows.
		"approval_note", "raw_payload",
	},
	"return": {
		"id", "tenant_id", "company_id", "return_number", "customer_id", "sale_id",
		"return_date", "total", "status", "session_id", "register_id", "created_at", "updated_at",
	},
	"invoice": {
		"id", "tenant_id", "company_id", "invoice_number", "customer_id", "customer_name",
		"status", "total", "due_at", "paid_at", "created_at", "updated_at",
		"amount_paid", "balance_due",
		// raw_payload carries the rule decisions (logic_applied) the detail shows.
		"raw_payload",
	},
	"quotation": {
		"id", "tenant_id", "company_id", "quotation_number", "customer_id", "customer_name",
		"valid_until", "total", "status", "created_at", "updated_at",
	},
	// POS init converts Product and ProductVariant list rows into checkout data;
	// both use full rows until that payload requests its own field set.
	"entityrevisions": {
		"id", "tenant_id", "company_id", "entity_name", "entity_id", "edited_by",
		"edit_reason", "is_rollback", "rollback_from_id", "created_at",
	},
	"role": {
		// name is the label the auth module writes; role_name is a legacy
		// column it leaves empty.
		"id", "tenant_id", "company_id", "name", "description", "role_name", "role_code", "base_role_type",
		"is_active", "priority", "parent_role_id", "is_system_role", "created_at", "updated_at",
	},
	"userrole": {
		"id", "tenant_id", "company_id", "member_id", "user_id", "role_id", "role_name",
		"role_type", "base_role_type", "is_active", "created_at", "updated_at",
		// status, is_default, valid_from, and expires_at decide whether a
		// role can be switched to and whether a note-only update wipes the
		// assignment's expiry and default flag.
		"status", "is_default", "valid_from", "expires_at",
		// The branches the role is limited to: without them it would pass for
		// one that covers the whole company.
		// Whoever acts for a user later (an approval, a schedule, a notice)
		// reads the branches their role is held to from this list.
		"warehouse_ids",
	},
	"user": {
		"id", "tenant_id", "default_company_id", "email", "full_name", "status",
		"employee_id", "last_login_at", "created_at", "updated_at", "is_active",
	},
	"workflow": {
		"id", "tenant_id", "company_id", "name", "description", "trigger", "runtime",
		"enabled", "kind", "logic_key", "logic_status", "published_revision_id",
		"created_at", "updated_at",
	},
	"workflowtemplate": {
		"id", "tenant_id", "company_id", "name", "description", "trigger", "created_at", "updated_at",
	},
	// action_url opens the record from the bell; metadata carries the quick actions.
	"notification": {
		"id", "tenant_id", "company_id", "auth_user_id", "type", "title", "message", "is_read",
		"read_at", "priority", "entity_type", "entity_id", "entity_name", "action_url", "metadata",
		"actor_id", "actor_name", "created_at", "updated_at",
	},
	"document": {
		"id", "tenant_id", "company_id", "title", "category", "status", "approval_status",
		"author_name", "version", "entity_type", "entity_id", "created_at", "updated_at",
	},
	"task": {
		"id", "tenant_id", "company_id", "title", "status", "priority", "assigned_to",
		"due_at", "parent_task_id", "linked_entity_type", "linked_entity_id", "progress",
		"created_at", "updated_at",
	},
	"importhistory": {
		"id", "tenant_id", "company_id", "import_type", "status", "file_name",
		"total_records", "successful_records", "failed_records", "progress_percentage",
		"import_date", "completed_at", "created_at",
	},
	"payment": {
		"id", "tenant_id", "company_id", "reference_id", "reference_type", "customer_id", "amount", "status",
		"payment_type", "payment_method", "direction", "paid_at", "created_at", "updated_at",
	},
	"customer": {
		"id", "tenant_id", "company_id", "full_name", "email", "phone", "status",
		"customer_number", "account_balance", "store_credit_balance", "created_at", "updated_at",
		// loyalty_points/total_points_earned/total_points_redeemed are read and
		// written by AdjustLoyaltyPoints's ListForUpdate lock; credit_limit and
		// allow_credit are read by the customer list/credit check. Without
		// these, a locked or listed customer reads every one of these as zero.
		"loyalty_points", "total_points_earned", "total_points_redeemed",
		"credit_limit", "allow_credit",
		// A new invoice takes the picked customer's payment terms.
		"payment_terms",
		// The till and the document forms charge a tax-exempt customer no tax.
		"tax_exempt",
	},
	"purchaseorder": {
		"id", "tenant_id", "company_id", "order_number", "supplier_id", "status", "total",
		"expected_at", "created_at", "updated_at",
	},
	"employee": {
		"id", "tenant_id", "company_id", "full_name", "email", "employee_number",
		"department_id", "pos_role", "created_at", "updated_at",
		// salary and employment_status are read by payroll run processing;
		// omitting them made every listed employee's salary read as 0.
		"salary", "employment_status",
		// A leaver signs in at no till, and approves nothing, once their last
		// working day has passed.
		"termination_date", "leaving_status",
		// user_id and badge_id identify who is signing in at the POS. Omitting
		// them made every PIN login fail as "user_id or badge_id is required".
		"user_id", "badge_id",
	},
	"stocklevel": {
		"id", "tenant_id", "company_id", "product_id", "product_variant_id", "warehouse_id",
		"quantity_on_hand", "quantity_reserved", "quantity_available", "updated_at",
		// raw_payload carries the reorder rule's decision (logic_applied) the product's stock tab shows.
		"raw_payload",
	},
}

// defaultAuditLogListColumns excludes heavy JSONB blobs from list/filter scans.
var defaultAuditLogListColumns = []string{
	"id",
	"tenant_id",
	"company_id",
	"actor_id",
	"user_id",
	"action",
	"entity_name",
	"entity_type",
	"entity_id",
	"created_at",
	"updated_at",
	"severity",
	"status",
	"user_email",
	"user_name",
	"role_type",
	"role_id",
	"resource",
	"resource_action",
	"ip_address",
	"request_id",
	"session_id",
	"error_message",
	"plugin_id",
	"impersonator_id",
	"impersonator_role",
}

// DefaultListColumns are the columns a list of entity returns when the caller
// names none, or nil when it returns whole rows.
func DefaultListColumns(entity string) []string {
	return defaultListColumnsByEntity[normalizeEntityKey(entity)]
}

func extractColumnProjection(filters map[string]any) []string {
	if filters == nil {
		return nil
	}
	if fieldList, ok := filters["__fields"].([]string); ok && len(fieldList) > 0 {
		delete(filters, "__fields")
		return fieldList
	}
	if fieldAny, ok := filters["__fields"].([]any); ok && len(fieldAny) > 0 {
		delete(filters, "__fields")
		return stringifyFieldList(fieldAny)
	}
	return nil
}

func resolveListColumns(entityKey string, all []string, requested []string) []string {
	if len(requested) > 0 {
		return projectListColumns(all, requested)
	}
	if defaults, ok := defaultListColumnsByEntity[entityKey]; ok {
		return projectListColumns(all, defaults)
	}
	return all
}

// Locked reads need the full row for write decisions unless the caller
// explicitly requests a narrower projection.
func resolveLockedListColumns(all []string, requested []string) []string {
	if len(requested) > 0 {
		return projectListColumns(all, requested)
	}
	return all
}

func (r *PostgresEntityRepository) resolveFilterColumnList(
	ctx context.Context,
	entityKey string,
	table string,
	projection []string,
) (string, error) {
	cols, err := r.getTableColumns(ctx, table)
	if err != nil {
		return "", err
	}
	cols = resolveListColumns(entityKey, cols, projection)
	if len(cols) == 0 {
		return "", nil
	}
	return strings.Join(cols, ", "), nil
}
