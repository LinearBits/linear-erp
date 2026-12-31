"""pricing.price_elasticity — demand-vs-price model (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

# Grain: one row per (tenant_id, company_id, product_id, sale_day).
# Uses an as-of LATERAL lookup for the single effective price row at sale_day
# to avoid fan-out double-counting. price_histories stores the product's own
# prior price (previous_price), not a competitor's price.
SQL = """
WITH daily_sales AS (
    SELECT si.tenant_id,
           si.company_id,
           si.product_id,
           date_trunc('day', si.created_at)::date AS sale_day,
           sum(si.quantity) AS units_sold,
           CASE WHEN sum(si.quantity) > 0
                THEN sum(si.quantity * si.unit_price) / sum(si.quantity)
                ELSE avg(si.unit_price) END AS realized_price
    FROM sale_items si
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR si.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR si.company_id = CAST(:company_id AS text))
      AND si.deleted_at IS NULL
    GROUP BY si.tenant_id, si.company_id, si.product_id, date_trunc('day', si.created_at)::date
)
SELECT ds.product_id::text                                      AS product_id,
       p.category_id::text                                      AS category,
       ds.sale_day                                              AS as_of,
       COALESCE(ph.new_price, ph.price, ds.realized_price)      AS price,
       COALESCE(ph.old_price, ph.price, ds.realized_price)      AS previous_price,
       CASE WHEN COALESCE(ph.old_price, 0) > 0
            THEN GREATEST(0, (ph.old_price
                - COALESCE(ph.new_price, ph.price, ph.old_price)) / ph.old_price)
            ELSE 0 END                                          AS discount_pct,
       EXTRACT(DOW FROM ds.sale_day)                            AS day_of_week,
       ds.units_sold                                            AS units_sold
FROM daily_sales ds
JOIN products p
  ON p.id = ds.product_id
 AND p.tenant_id = ds.tenant_id
 AND p.company_id = ds.company_id
 AND p.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT ph2.old_price, ph2.new_price, ph2.price
    FROM price_histories ph2
    WHERE ph2.product_id = ds.product_id
      AND ph2.tenant_id = ds.tenant_id
      AND ph2.company_id = ds.company_id
      AND ph2.deleted_at IS NULL
      AND COALESCE(ph2.effective_at, ph2.created_at) < ds.sale_day + interval '1 day'
      AND (CAST(:tenant_id AS uuid) IS NULL OR ph2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR ph2.company_id = CAST(:company_id AS text))
    ORDER BY (ph2.variant_id IS NULL) DESC,
             COALESCE(ph2.effective_at, ph2.created_at) DESC,
             ph2.created_at DESC,
             ph2.id DESC
    LIMIT 1
) ph ON true
WHERE (CAST(:tenant_id AS uuid) IS NULL OR ds.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR ds.company_id = CAST(:company_id AS text))
"""

SPEC = FeatureSpec(
    id_cols=["product_id"],
    numeric=["price", "previous_price", "discount_pct", "day_of_week"],
    categorical=["category"],
    label="units_sold",
    date_col="as_of",
    cardinality={"category": 15},
)


@register
class PriceElasticity(TabularSupervisedTask):
    name: ClassVar[str] = "pricing.price_elasticity"
    domain: ClassVar[str] = "pricing"
    title: ClassVar[str] = "Price elasticity"
    description: ClassVar[str] = "Model demand as a function of price to find optimal pricing."
    output_target: ClassVar[str] = "erp.ml_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
