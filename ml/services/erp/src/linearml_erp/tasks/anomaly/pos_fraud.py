"""anomaly.pos_fraud — cashier-session anomaly detection (autoencoder)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import AnomalyTask

SQL = """
SELECT cs.id::text                                                                   AS session_id,
       count(a.id) FILTER (WHERE a.event_type = 'void')                              AS void_count,
       count(a.id) FILTER (WHERE a.event_type = 'refund')                            AS refund_count,
       count(a.id) FILTER (WHERE a.event_type = 'no_sale')                           AS no_sale_count,
       COALESCE(sum(NULLIF(a.meta->>'discount_amount', '')::double precision), 0)    AS discount_amount,
       CASE WHEN COALESCE(cs.total_transactions, 0) > 0
            THEN COALESCE(cs.total_sales, 0) / cs.total_transactions
            ELSE COALESCE(avg(NULLIF(a.meta->>'amount', '')::double precision), 0)
       END                                                                           AS avg_transaction,
       COALESCE(cs.total_transactions, count(a.id))                                  AS transactions,
       COALESCE(cs.variance, 0)                                                      AS cash_variance
FROM cashier_sessions cs
LEFT JOIN pos_audit_log a
       ON a.tenant_id = cs.tenant_id
      AND a.company_id = cs.company_id
      AND a.register_id = cs.register_id
      AND a.created_at >= cs.opened_at
      AND (cs.closed_at IS NULL OR a.created_at <= cs.closed_at)
WHERE (CAST(:tenant_id AS uuid) IS NULL OR cs.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR cs.company_id = CAST(:company_id AS text))
  AND cs.deleted_at IS NULL
GROUP BY cs.id, cs.variance, cs.total_sales, cs.total_transactions
"""

SPEC = FeatureSpec(
    id_cols=["session_id"],
    numeric=[
        "void_count",
        "refund_count",
        "no_sale_count",
        "discount_amount",
        "avg_transaction",
        "transactions",
        "cash_variance",
    ],
)


@register
class POSFraud(AnomalyTask):
    name: ClassVar[str] = "anomaly.pos_fraud"
    domain: ClassVar[str] = "anomaly"
    title: ClassVar[str] = "POS fraud / anomaly"
    description: ClassVar[str] = "Flag cashier sessions with unusual void/refund/variance patterns."
    output_target: ClassVar[str] = "ai_predictions"

    quantile: ClassVar[float] = 0.98
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=25, batch_size=128)
