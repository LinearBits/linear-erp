"""pricing.price_elasticity — demand-vs-price model (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
SELECT si.product_id::text                                      AS product_id,
       p.category_id::text                                      AS category,
       COALESCE(ph.new_price, ph.price, si.unit_price)          AS price,
       COALESCE(ph.old_price, ph.price, si.unit_price)          AS competitor_price,
       CASE WHEN COALESCE(ph.old_price, 0) > 0
            THEN GREATEST(0, (ph.old_price
                - COALESCE(ph.new_price, ph.price, ph.old_price)) / ph.old_price)
            ELSE 0 END                                          AS discount_pct,
       EXTRACT(DOW FROM si.created_at)                          AS day_of_week,
       sum(si.quantity)                                         AS units_sold
FROM sale_items si
JOIN products p
  ON p.id = si.product_id
 AND p.tenant_id = si.tenant_id
 AND p.company_id = si.company_id
 AND p.deleted_at IS NULL
JOIN price_histories ph
  ON ph.product_id = si.product_id
 AND ph.tenant_id = si.tenant_id
 AND ph.company_id = si.company_id
 AND ph.deleted_at IS NULL
 AND date_trunc('day', COALESCE(ph.effective_at, ph.created_at)) = date_trunc('day', si.created_at)
WHERE (CAST(:tenant_id AS uuid) IS NULL OR si.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR si.company_id = CAST(:company_id AS text))
  AND si.deleted_at IS NULL
GROUP BY 1, 2, 3, 4, 5, 6
"""

SPEC = FeatureSpec(
    id_cols=["product_id"],
    numeric=["price", "competitor_price", "discount_pct", "day_of_week"],
    categorical=["category"],
    label="units_sold",
    cardinality={"category": 15},
)


@register
class PriceElasticity(TabularSupervisedTask):
    name: ClassVar[str] = "pricing.price_elasticity"
    domain: ClassVar[str] = "pricing"
    title: ClassVar[str] = "Price elasticity"
    description: ClassVar[str] = "Model demand as a function of price to find optimal pricing."
    output_target: ClassVar[str] = "erp.ml_predictions"

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
