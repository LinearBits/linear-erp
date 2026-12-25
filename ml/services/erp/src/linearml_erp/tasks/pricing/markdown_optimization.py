"""pricing.markdown_optimization — sell-through vs markdown for perishables."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
WITH daily_sales AS (
    SELECT sm.product_id,
           avg(abs(sm.quantity)) AS avg_daily_sales
    FROM stock_movements sm
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR sm.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR sm.company_id = CAST(:company_id AS text))
      AND sm.movement_type IN ('sale', 'out')
      AND sm.deleted_at IS NULL
    GROUP BY sm.product_id
)
SELECT b.id::text                                                                        AS batch_id,
       p.category_id::text                                                               AS category,
       (b.expiry_date::date - now()::date)                                               AS days_to_expiry,
       COALESCE(NULLIF(b.raw_payload->>'current_markdown_pct', '')::double precision, 0) AS current_markdown,
       COALESCE(b.quantity, 0)                                                           AS on_hand,
       COALESCE(d.avg_daily_sales, 0)                                                    AS avg_daily_sales,
       CASE WHEN COALESCE(NULLIF(b.raw_payload->>'initial_quantity', '')::double precision, b.quantity, 0) > 0
            THEN GREATEST(
                   0,
                   (COALESCE(NULLIF(b.raw_payload->>'initial_quantity', '')::double precision, b.quantity)
                    - COALESCE(b.quantity, 0))
                   / COALESCE(NULLIF(b.raw_payload->>'initial_quantity', '')::double precision, b.quantity)
                 )
            ELSE 0 END                                                                   AS sell_through_rate
FROM batches b
JOIN products p
  ON p.id = b.product_id
 AND p.tenant_id = b.tenant_id
 AND p.company_id = b.company_id
 AND p.deleted_at IS NULL
LEFT JOIN daily_sales d ON d.product_id = b.product_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR b.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR b.company_id = CAST(:company_id AS text))
  AND b.deleted_at IS NULL
  AND b.expiry_date IS NOT NULL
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

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
