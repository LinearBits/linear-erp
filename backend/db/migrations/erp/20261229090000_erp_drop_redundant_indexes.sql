-- Drop 18 strictly overlapping non-unique indexes whose columns are already
-- covered by a surviving unfiltered or broader IS NOT NULL index on the same
-- table. Distinct status-selective partial indexes and unique partial indexes
-- are intentionally preserved.

DROP INDEX IF EXISTS erp.idx_cash_movements_cashier_id;
DROP INDEX IF EXISTS erp.idx_cash_movements_session_id;
DROP INDEX IF EXISTS erp.idx_cashier_ledgers_session;
DROP INDEX IF EXISTS erp.idx_customers_tenant_company_deleted_archived;
DROP INDEX IF EXISTS erp.idx_employees_user_id;
DROP INDEX IF EXISTS erp.idx_invoices_tenant_company_deleted_voided;
DROP INDEX IF EXISTS erp.idx_leave_requests_employee_id;
DROP INDEX IF EXISTS erp.idx_parked_orders_session;
DROP INDEX IF EXISTS erp.idx_products_tenant_company_deleted_archived;
DROP INDEX IF EXISTS erp.idx_purchase_order_items_product_variant_id;
DROP INDEX IF EXISTS erp.idx_sale_items_product_variant_id;
DROP INDEX IF EXISTS erp.idx_sales_customer;
DROP INDEX IF EXISTS erp.idx_sales_items_product_id;
DROP INDEX IF EXISTS erp.idx_sales_tenant_company_deleted_voided;
DROP INDEX IF EXISTS erp.idx_stock_movements_warehouse_id;
DROP INDEX IF EXISTS erp.idx_webhook_queue_polling;
DROP INDEX IF EXISTS erp.idx_workflow_feedback_criteria_workflow;
DROP INDEX IF EXISTS erp.idx_workflow_feedback_execution;
