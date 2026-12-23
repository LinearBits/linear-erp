package suites

import "strings"

// tableOwners names the owning module of every table that no plugin manifest
// declares as an entity: platform ledgers, queues, audit and token tables,
// migration backups. Together with manifest entities it gives every ERP table
// exactly one owning suite (internal/quality checks this against the
// migrations), which decides the schema the table lives in once its suite is
// moved out of public (internal/platform/suiteschema).
var tableOwners = map[string]string{
	"ai_tenant_quotas":                             "ai",
	"ai_usage_monthly":                             "ai",
	"company_api_keys":                             "apikeys",
	"record_attachments":                           "attachments",
	"access_reviews":                               "auth",
	"permission_pairs":                             "auth",
	"auth_tokens":                                  "auth",
	"auth_totp_used_steps":                         "auth",
	"permissions":                                  "auth",
	"platform_plans":                               "billing",
	"stripe_customers":                             "billing",
	"stripe_invoices":                              "billing",
	"stripe_payment_methods":                       "billing",
	"stripe_subscriptions":                         "billing",
	"booking_pages":                                "bookings",
	"calendly_availability_overrides":              "bookings",
	"calendly_availability_rules":                  "bookings",
	"calendly_booking_calendar_events":             "bookings",
	"calendly_booking_outbox":                      "bookings",
	"calendly_booking_reminders":                   "bookings",
	"calendly_calendar_connections":                "bookings",
	"calendly_calendar_links":                      "bookings",
	"calendly_calendar_oauth_states":               "bookings",
	"calendly_event_types":                         "bookings",
	"collab_boards":                                "collaboration",
	"collab_room_bans":                             "collaboration",
	"employee_certifications":                      "hr",
	"employee_changes":                             "hr",
	"staff_date_reminders":                         "hr",
	"document_tombstones":                          "knowledge",
	"admin_feedback_digest_deliveries":             "support",
	"admin_feedback_digest_settings":               "support",
	"feedback_saved_replies":                       "support",
	"product_feedback_screenshots":                 "support",
	"notification_email_outbox":                    "system",
	"notification_preferences":                     "system",
	"workspace_mail_days":                          "system",
	"company_mail_accounts":                        "system",
	"outbound_emails":                              "system",
	"migration_000097_pricing_graph_backup":        "catalog",
	"noor_product_thumbnail_backups":               "catalog",
	"product_barcodes":                             "catalog",
	"product_components":                           "catalog",
	"customer_balance_split_log":                   "customers",
	"customer_balance_split_review":                "customers",
	"customer_consents":                            "customers",
	"customer_contacts":                            "customers",
	"customer_campaign_people":                     "customers",
	"customer_segment_members":                     "customers",
	"customer_page_visits":                         "customers",
	"customer_pages":                               "customers",
	"dashboard_definitions":                        "dashboard",
	"dashboard_widget_instances":                   "dashboard",
	"dashboards":                                   "dashboard",
	"import_file_metrics":                          "export",
	"import_rejections":                            "export",
	"bank_statement_lines":                         "finance",
	"bank_statement_matches":                       "finance",
	"card_settlement_lines":                        "finance",
	"collection_notices":                           "finance",
	"cost_center_defaults":                         "finance",
	"credit_refund_allocations":                    "finance",
	"deposit_uses":                                 "finance",
	"einvoice_documents":                           "finance",
	"intercompany_documents":                       "finance",
	"intercompany_partners":                        "finance",
	"intercompany_payments":                        "finance",
	"invoice_allocations":                          "finance",
	"journal_post_requests":                        "finance",
	"migration_000096_invoice_metadata_state":      "finance",
	"posting_accounts":                             "finance",
	"revenue_schedule_lines":                       "finance",
	"gift_card_pins":                               "giftcards",
	"delivered_goods_costs":                        "inventory",
	"batch_stock":                                  "inventory",
	"invoice_stock_documents":                      "inventory",
	"stock_assemblies":                             "inventory",
	"stock_assembly_lines":                         "inventory",
	"stock_movement_batches":                       "inventory",
	"stock_value_days":                             "inventory",
	"stock_value_positions":                        "inventory",
	"company_invitations":                          "invitations",
	"membership_periods":                           "memberships",
	"platform_announcements":                       "platformadmin",
	"platform_demo_requests":                       "platformadmin",
	"platform_feature_flag_bundles":                "platformadmin",
	"online_order_pages":                           "pos",
	"online_orders":                                "pos",
	"pos_audit_log":                                "pos",
	"pos_currency_relabel_000342":                  "pos",
	"pos_devices":                                  "pos",
	"pos_ephemeral_kv":                             "pos",
	"pos_tenant_security":                          "pos",
	"pos_user_activity":                            "pos",
	"document_share_links":                         "sales",
	"document_share_opens":                         "sales",
	"invoice_emails":                               "sales",
	"layaways":                                     "sales",
	"recurring_invoice_runs":                       "sales",
	"migration_000093_coupon_discount_type_backup": "promotions",
	"migration_000094_promotion_rows_backup":       "promotions",
	"migration_000094_promotion_schema_state":      "promotions",
	"interview_canvas_sessions":                    "recruitment",
	"report_schedule_runs":                         "reports",
	"report_schedules":                             "reports",
	"approval_token_nonces":                        "system",
	"code_revisions":                               "system",
	"custom_field_definitions":                     "system",
	"approval_stand_ins":                           "system",
	"document_locks":                               "system",
	"document_sequences":                           "system",
	"event_outbox":                                 "system",
	"http_idempotency_keys":                        "system",
	"import_rows":                                  "export",
	"job_runs":                                     "system",
	"backup_runs":                                  "system",
	"ws_tickets":                                   "system",
	"audit_logs_archive":                           "system",
	"event_outbox_dead":                            "system",
	"event_outbox_deliveries":                      "system",
	"tenant_erp_security":                          "system",
	"tenant_plugin_settings":                       "system",
	"tenant_settings":                              "system",
	"tax_rate_history":                             "tax",
	"workspace_deletions":                          "system",
	"privacy_requests":                             "system",
	"privacy_settings":                             "system",
	"workspace_exports":                            "system",
	"plugin_webhook_dead_letters":                  "webhooks",
	"logic_bundle_templates":                       "workflow",
	"logic_executions":                             "workflow",
	"logic_marketplace_templates":                  "workflow",
	"logic_process_runs":                           "workflow",
	"workflow_bot_triggers":                        "workflow",
	"workflow_bots":                                "workflow",
	"workflow_collaborators":                       "workflow",
	"workflow_credential_types":                    "workflow",
	"workflow_credentials":                         "workflow",
	"workflow_databases":                           "workflow",
	"workflow_dataset_items":                       "workflow",
	"workflow_datasets":                            "workflow",
	"workflow_email_triggers":                      "workflow",
	"workflow_emails":                              "workflow",
	"workflow_endpoint_triggers":                   "workflow",
	"workflow_endpoints":                           "workflow",
	"workflow_execution_data":                      "workflow",
	"workflow_feedback":                            "workflow",
	"workflow_feedback_criteria":                   "workflow",
	"workflow_integrations":                        "workflow",
	"workflow_queues":                              "workflow",
	"workflow_run_waits":                           "workflow",
	"workflow_scheduled_triggers":                  "workflow",
	"workflow_schemas":                             "workflow",
	"workflow_secrets":                             "workflow",
	"workflow_shares":                              "workflow",
	"workflow_tags":                                "workflow",
	"workflows_tags_mapping":                       "workflow",
}

// pinnedPublicTables never leave public: the migration ledger, the retired
// ERP runner's ledger a database it migrated keeps (the ERP baseline adoption
// reads it), and the bookkeeping read before any suite layout is known.
var pinnedPublicTables = map[string]bool{
	"erp_schema_migrations": true,
	"schema_migrations":     true,
	"seed_metadata":         true,
	"suite_fk_archive":      true,
}

// UnlistedTables returns every table → module entry of tableOwners.
func UnlistedTables() map[string]string {
	out := make(map[string]string, len(tableOwners))
	for t, m := range tableOwners {
		out[t] = m
	}
	return out
}

// IsPinnedPublicTable reports whether table always stays in public.
func IsPinnedPublicTable(table string) bool {
	return pinnedPublicTables[strings.ToLower(table)]
}

// Schemas returns every suite's Postgres schema in catalog order (kernel first).
func Schemas() []string {
	out := make([]string, 0, len(catalog))
	for _, s := range catalog {
		out = append(out, s.Schema)
	}
	return out
}

// SearchPath is the search_path ERP sessions run with: public first (shared
// types and functions, migration ledgers, Pad's own tables in a shared
// database), then every suite schema. Unqualified table names resolve wherever
// the table currently lives, so code and migrations work in either layout.
func SearchPath() string {
	return "public, " + strings.Join(Schemas(), ", ")
}
