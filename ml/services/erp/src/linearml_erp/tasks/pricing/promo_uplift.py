"""pricing.promo_uplift — incremental sales from promotions (uplift/regression).

Trains a response model of units ~ (promo features). Uplift is derived at
scoring time by contrasting promo-on vs promo-off feature rows.
"""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask

SQL = """
WITH base AS (
    SELECT si2.product_id,
           avg(si2.quantity) AS base_units
    FROM sale_items si2
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR si2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR si2.company_id = CAST(:company_id AS text))
      AND si2.deleted_at IS NULL
      AND NOT EXISTS (
          SELECT 1
          FROM sale_promotion_claims spc2
          WHERE spc2.sale_id = si2.sale_id
            AND spc2.tenant_id = si2.tenant_id
            AND spc2.company_id = si2.company_id
            AND COALESCE(spc2.released, false) = false
      )
    GROUP BY si2.product_id
)
SELECT p.id::text                                                   AS product_id,
       COALESCE(pr.promotion_type, 'none')                          AS promo_type,
       cat.id::text                                                 AS category,
       COALESCE(pr.discount_value, 0)                               AS discount_pct,
       COALESCE(EXTRACT(DAY FROM (pr.ends_at - pr.starts_at)), 0)   AS promo_duration,
       COALESCE(base.base_units, 0)                                 AS base_units,
       sum(si.quantity)                                             AS units_sold
FROM sale_items si
JOIN products p
  ON p.id = si.product_id
 AND p.tenant_id = si.tenant_id
 AND p.company_id = si.company_id
 AND p.deleted_at IS NULL
JOIN categories cat
  ON cat.id = p.category_id
 AND cat.tenant_id = si.tenant_id
 AND cat.company_id = si.company_id
 AND cat.deleted_at IS NULL
LEFT JOIN sale_promotion_claims spc
       ON spc.sale_id = si.sale_id
      AND spc.tenant_id = si.tenant_id
      AND spc.company_id = si.company_id
      AND COALESCE(spc.released, false) = false
LEFT JOIN promotions pr
       ON pr.id = spc.promotion_id
      AND pr.tenant_id = si.tenant_id
      AND pr.company_id = si.company_id
LEFT JOIN base ON base.product_id = si.product_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR si.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR si.company_id = CAST(:company_id AS text))
  AND si.deleted_at IS NULL
GROUP BY 1, 2, 3, 4, 5, 6
"""

SPEC = FeatureSpec(
    id_cols=["product_id"],
    numeric=["discount_pct", "promo_duration", "base_units"],
    categorical=["promo_type", "category"],
    label="units_sold",
    cardinality={"promo_type": 6, "category": 15},
)


@register
class PromoUplift(TabularSupervisedTask):
    name: ClassVar[str] = "pricing.promo_uplift"
    domain: ClassVar[str] = "pricing"
    title: ClassVar[str] = "Promotion uplift"
    description: ClassVar[str] = "Estimate incremental units driven by a promotion."
    output_target: ClassVar[str] = "erp.ml_predictions"

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
