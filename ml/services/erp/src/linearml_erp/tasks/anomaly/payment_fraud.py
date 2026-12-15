"""anomaly.payment_fraud — supervised payment fraud classifier (DNN)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
WITH scoped_payments AS (
    SELECT p.id,
           p.customer_id,
           COALESCE(p.payment_type, 'payment') AS channel,
           COALESCE(p.payment_method, 'unknown') AS method,
           p.amount,
           COALESCE(p.paid_at, p.created_at) AS event_at,
           p.raw_payload,
           p.status,
           p.refund_status
    FROM payments p
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR p.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR p.company_id = CAST(:company_id AS text))
      AND COALESCE(p.voided, false) = false
      AND p.deleted_at IS NULL
)
SELECT sp.id::text                                                                        AS txn_id,
       sp.channel                                                                         AS channel,
       sp.method                                                                          AS method,
       sp.amount                                                                          AS amount,
       COALESCE(NULLIF(sp.raw_payload->>'num_txn_last_hour', '')::int, 0)                 AS num_txn_last_hour,
       COALESCE(
           avg(sp.amount) OVER (PARTITION BY sp.customer_id),
           sp.amount
       )                                                                                  AS avg_amount,
       COALESCE(
           EXTRACT(
               EPOCH FROM (
                   sp.event_at - lag(sp.event_at) OVER (PARTITION BY sp.customer_id ORDER BY sp.event_at, sp.id)
               )
           ),
           0
       )                                                                                  AS time_since_last,
       (COALESCE(NULLIF(sp.raw_payload->>'is_fraud', '')::boolean, false)
        OR sp.status = 'chargeback'
        OR sp.refund_status = 'disputed')::int                                            AS is_fraud
FROM scoped_payments sp
"""

SPEC = FeatureSpec(
    id_cols=["txn_id"],
    numeric=["amount", "num_txn_last_hour", "avg_amount", "time_since_last"],
    categorical=["channel", "method"],
    label="is_fraud",
    cardinality={"channel": 4, "method": 6},
)


@register
class PaymentFraud(TabularSupervisedTask):
    name: ClassVar[str] = "anomaly.payment_fraud"
    domain: ClassVar[str] = "anomaly"
    title: ClassVar[str] = "Payment fraud"
    description: ClassVar[str] = "Score payment transactions for fraud risk (real-time capable)."
    output_target: ClassVar[str] = "ai_predictions"

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=15, batch_size=512)
