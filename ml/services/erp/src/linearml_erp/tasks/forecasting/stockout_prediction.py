"""forecasting.stockout_prediction — will this SKU stock out within N days."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

# Label: projected stockout within a fixed 14-day horizon if demand continues
# (cover days after safety stock < 14). Features keep lead_time_days as an
# operational signal but omit reorder_point and precomputed days_of_supply so
# the label is not `on_hand <= reorder_point` (or cover <= lead_time).
# avg_daily_demand = total outflow / days spanned (not mean movement size). A
# stock level is one warehouse's stock of one variant, so demand is counted for
# the same warehouse and variant. The days spanned stay the product's own, or a
# warehouse with a single sale would look like it sells that much every day.
SQL = """
WITH demand AS (
    SELECT sm.product_id,
           sm.product_variant_id,
           sm.warehouse_id,
           sum(abs(sm.quantity))
             / GREATEST(
                 (max(max(COALESCE(sm.moved_at, sm.created_at))) OVER product::date
                    - min(min(COALESCE(sm.moved_at, sm.created_at))) OVER product::date) + 1,
                 1
               ) AS avg_daily_demand
    FROM stock_movements sm
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR sm.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR sm.company_id = CAST(:company_id AS text))
      AND sm.movement_type IN ('sale', 'out')
      AND sm.deleted_at IS NULL
    GROUP BY sm.product_id, sm.product_variant_id, sm.warehouse_id
    WINDOW product AS (PARTITION BY sm.product_id)
)
SELECT sl.product_id::text                                      AS product_id,
       sl.warehouse_id::text                                    AS warehouse_id,
       p.category_id::text                                      AS category,
       sl.quantity_on_hand                                      AS on_hand,
       COALESCE(d.avg_daily_demand, 0)                          AS avg_daily_demand,
       COALESCE(p.lead_time_days, 7)                            AS lead_time_days,
       COALESCE(p.min_stock_level, p.reorder_level, 0)          AS safety_stock,
       (
         CASE
           WHEN COALESCE(d.avg_daily_demand, 0) <= 0 THEN 0
           WHEN (sl.quantity_on_hand - COALESCE(p.min_stock_level, p.reorder_level, 0))
                  / d.avg_daily_demand < 14
           THEN 1
           ELSE 0
         END
       )::int                                                   AS will_stockout
FROM stock_levels sl
JOIN products p
  ON p.id = sl.product_id
 AND p.tenant_id = sl.tenant_id
 AND p.company_id = sl.company_id
 AND p.deleted_at IS NULL
LEFT JOIN demand d
  ON d.product_id = sl.product_id
 AND d.product_variant_id IS NOT DISTINCT FROM sl.product_variant_id
 AND d.warehouse_id IS NOT DISTINCT FROM sl.warehouse_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR sl.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR sl.company_id = CAST(:company_id AS text))
  AND sl.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["product_id", "warehouse_id"],
    numeric=[
        "on_hand",
        "avg_daily_demand",
        "lead_time_days",
        "safety_stock",
    ],
    categorical=["warehouse_id", "category"],
    label="will_stockout",
    cardinality={"warehouse_id": 8, "category": 15},
)


@register
class StockoutPrediction(TabularSupervisedTask):
    name: ClassVar[str] = "forecasting.stockout_prediction"
    domain: ClassVar[str] = "forecasting"
    title: ClassVar[str] = "Stock-out risk"
    description: ClassVar[str] = (
        "Probability a SKU stocks out within the next 14 days at current demand."
    )
    output_target: ClassVar[str] = "ai_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "binary"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=12, batch_size=256)
