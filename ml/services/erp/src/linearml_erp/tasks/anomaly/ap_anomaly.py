"""anomaly.ap_anomaly — accounts-payable / expense anomaly detection."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import AnomalyTask

SQL = """
WITH baseline AS (
    SELECT COALESCE(e2.raw_payload->>'vendor_id', e2.category, 'uncategorized') AS group_key,
           avg(e2.amount) AS avg_amount,
           stddev(e2.amount) AS std_amount
    FROM expenses e2
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR e2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR e2.company_id = CAST(:company_id AS text))
      AND e2.deleted_at IS NULL
    GROUP BY 1
)
SELECT e.id::text                                                                        AS expense_id,
       e.amount                                                                          AS amount,
       COALESCE(v.avg_amount, e.amount)                                                  AS vendor_avg_amount,
       CASE WHEN COALESCE(v.std_amount, 0) > 0
            THEN (e.amount - v.avg_amount) / v.std_amount ELSE 0 END                     AS amount_zscore,
       COALESCE(NULLIF(e.raw_payload->>'line_items', '')::int, 1)                        AS line_items,
       CASE WHEN e.amount > 0
            THEN COALESCE(NULLIF(e.raw_payload->>'tax_amount', '')::double precision, 0) / e.amount
            ELSE 0 END                                                                   AS tax_ratio,
       COALESCE(EXTRACT(DAY FROM (e.paid_at - COALESCE(e.expense_date, e.created_at))), 0) AS days_to_pay
FROM expenses e
LEFT JOIN baseline v
       ON v.group_key = COALESCE(e.raw_payload->>'vendor_id', e.category, 'uncategorized')
WHERE (CAST(:tenant_id AS uuid) IS NULL OR e.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR e.company_id = CAST(:company_id AS text))
  AND e.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["expense_id"],
    numeric=[
        "amount",
        "vendor_avg_amount",
        "amount_zscore",
        "line_items",
        "tax_ratio",
        "days_to_pay",
    ],
)


@register
class APAnomaly(AnomalyTask):
    name: ClassVar[str] = "anomaly.ap_anomaly"
    domain: ClassVar[str] = "anomaly"
    title: ClassVar[str] = "AP / expense anomaly"
    description: ClassVar[str] = "Detect duplicate or out-of-pattern payables and expenses."
    output_target: ClassVar[str] = "ai_predictions"

    quantile: ClassVar[float] = 0.99
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=25, batch_size=128)
