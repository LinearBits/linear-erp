-- name: CreateSaleIdempotent :one
INSERT INTO sales (
  id, company_id, tenant_id, customer_id, register_id, session_id, cashier_id,
  sale_number, status, payment_method, subtotal, tax, discount, total,
  sale_date, raw_payload, exchange_rate, idempotency_key
)
VALUES (
  $1, $2, $3, $4, $5, $6, $7,
  $8, $9, $10, $11, $12, $13, $14,
  $15, $16, $17, $18
)
ON CONFLICT (tenant_id, company_id, idempotency_key) WHERE idempotency_key IS NOT NULL AND idempotency_key::text <> '' DO NOTHING
RETURNING *;
