"""anomaly.ap_anomaly — accounts-payable / expense anomaly detection."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import AnomalyTask

SQL = """
WITH baseline AS (
    SELECT e2.tenant_id,
           e2.company_id,
           COALESCE(e2.raw_payload->>'vendor_id', e2.category, 'uncategorized') AS group_key,
           count(e2.amount) AS cnt,
           avg(e2.amount::double precision) AS avg_amount,
           stddev_samp(e2.amount::double precision) AS std_amount
    FROM expenses e2
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR e2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR e2.company_id = CAST(:company_id AS text))
      AND e2.deleted_at IS NULL
    GROUP BY e2.tenant_id, e2.company_id, 3
),
scored AS (
    SELECT e.id::text AS expense_id,
           e.amount,
           e.raw_payload,
           e.paid_at,
           e.expense_date,
           e.created_at,
           CASE WHEN e.amount IS NOT NULL AND v.cnt > 1
                THEN v.cnt - 1
                ELSE v.cnt END AS loo_cnt,
           CASE WHEN e.amount IS NOT NULL AND v.cnt > 1
                THEN v.avg_amount - (e.amount::double precision - v.avg_amount) / (v.cnt - 1)
                WHEN e.amount IS NULL
                THEN v.avg_amount
                ELSE NULL END AS loo_avg,
           v.cnt AS grp_cnt,
           v.avg_amount AS grp_avg,
           v.std_amount AS grp_std
    FROM expenses e
    LEFT JOIN baseline v
           ON v.tenant_id = e.tenant_id
          AND v.company_id = e.company_id
          AND v.group_key = COALESCE(e.raw_payload->>'vendor_id', e.category, 'uncategorized')
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR e.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR e.company_id = CAST(:company_id AS text))
      AND e.deleted_at IS NULL
)
SELECT s.expense_id,
       s.amount AS amount,
       COALESCE(s.loo_avg, s.amount) AS vendor_avg_amount,
       CASE WHEN s.amount IS NOT NULL AND s.loo_cnt > 1 AND s.grp_std IS NOT NULL
            THEN (
                CASE WHEN sqrt(
                    GREATEST(
                        0.0,
                        (s.grp_cnt - 1) * s.grp_std * s.grp_std
                        - (s.amount::double precision - s.grp_avg)
                          * (s.amount::double precision - s.loo_avg)
                    ) / (s.loo_cnt - 1)
                ) > 0
                     THEN (s.amount::double precision - s.loo_avg)
                          / sqrt(
                              GREATEST(
                                  0.0,
                                  (s.grp_cnt - 1) * s.grp_std * s.grp_std
                                  - (s.amount::double precision - s.grp_avg)
                                    * (s.amount::double precision - s.loo_avg)
                              ) / (s.loo_cnt - 1)
                          )
                     ELSE 0 END
            )
            ELSE 0 END AS amount_zscore,
       COALESCE(NULLIF(s.raw_payload->>'line_items', '')::int, 1) AS line_items,
       CASE WHEN s.amount > 0
            THEN COALESCE(NULLIF(s.raw_payload->>'tax_amount', '')::double precision, 0) / s.amount
            ELSE 0 END AS tax_ratio,
       COALESCE(EXTRACT(DAY FROM (s.paid_at - COALESCE(s.expense_date, s.created_at))), 0)
           AS days_to_pay
FROM scored s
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
    definition_version: ClassVar[int] = 2

    quantile: ClassVar[float] = 0.99
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=25, batch_size=128)
