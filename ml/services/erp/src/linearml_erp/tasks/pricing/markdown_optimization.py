"""pricing.markdown_optimization — sell-through vs markdown for perishables."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
WITH daily_totals AS (
    SELECT sm.tenant_id,
           sm.company_id,
           sm.product_id,
           date_trunc('day', COALESCE(sm.moved_at, sm.created_at))::date AS move_day,
           sum(abs(sm.quantity)) AS daily_qty
    FROM stock_movements sm
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR sm.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR sm.company_id = CAST(:company_id AS text))
      AND sm.movement_type IN ('sale', 'out')
      AND sm.deleted_at IS NULL
    GROUP BY sm.tenant_id,
             sm.company_id,
             sm.product_id,
             date_trunc('day', COALESCE(sm.moved_at, sm.created_at))::date
),
daily_sales AS (
    SELECT tenant_id,
           company_id,
           product_id,
           avg(daily_qty) AS avg_daily_sales
    FROM daily_totals
    GROUP BY tenant_id, company_id, product_id
)
SELECT b.id::text AS batch_id,
       p.category_id::text AS category,
       (b.expiry_date::date - now()::date) AS days_to_expiry,
       COALESCE(NULLIF(b.raw_payload->>'current_markdown_pct', '')::double precision, 0)
           AS current_markdown,
       COALESCE(b.quantity, 0) AS on_hand,
       COALESCE(d.avg_daily_sales, 0) AS avg_daily_sales,
       GREATEST(
           0,
           LEAST(
               1,
               (NULLIF(b.raw_payload->>'initial_quantity', '')::double precision
                - COALESCE(b.quantity, 0))
               / NULLIF(b.raw_payload->>'initial_quantity', '')::double precision
           )
       ) AS sell_through_rate
FROM batches b
JOIN products p
  ON p.id = b.product_id
 AND p.tenant_id = b.tenant_id
 AND p.company_id = b.company_id
 AND p.deleted_at IS NULL
LEFT JOIN daily_sales d
       ON d.product_id = b.product_id
      AND d.tenant_id = b.tenant_id
      AND d.company_id = b.company_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR b.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR b.company_id = CAST(:company_id AS text))
  AND b.deleted_at IS NULL
  AND b.expiry_date IS NOT NULL
  AND NULLIF(b.raw_payload->>'initial_quantity', '')::double precision > 0
"""

SPEC = FeatureSpec(
    id_cols=["batch_id"],
    numeric=["days_to_expiry", "current_markdown", "on_hand", "avg_daily_sales"],
    categorical=["category"],
    label="sell_through_rate",
    cardinality={"category": 15},
)


@register
class MarkdownOptimization(TabularSupervisedTask):
    name: ClassVar[str] = "pricing.markdown_optimization"
    domain: ClassVar[str] = "pricing"
    title: ClassVar[str] = "Markdown optimization"
    description: ClassVar[str] = "Predict sell-through to set optimal markdown before expiry."
    output_target: ClassVar[str] = "erp.ml_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
