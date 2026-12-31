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
WITH sale_promo AS (
    SELECT DISTINCT ON (spc.tenant_id, spc.company_id, spc.sale_id)
           spc.tenant_id,
           spc.company_id,
           spc.sale_id,
           spc.promotion_id
    FROM sale_promotion_claims spc
    LEFT JOIN promotions pr_ord
           ON pr_ord.id = spc.promotion_id
          AND pr_ord.tenant_id = spc.tenant_id
          AND pr_ord.company_id = spc.company_id
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR spc.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR spc.company_id = CAST(:company_id AS text))
      AND COALESCE(spc.released, false) = false
    ORDER BY spc.tenant_id,
             spc.company_id,
             spc.sale_id,
             pr_ord.priority DESC NULLS LAST,
             spc.created_at ASC,
             spc.id ASC
),
daily_non_promo AS (
    SELECT si2.tenant_id,
           si2.company_id,
           si2.product_id,
           date_trunc('day', si2.created_at)::date AS sale_day,
           sum(si2.quantity) AS daily_units
    FROM sale_items si2
    LEFT JOIN sale_promo sp2
           ON sp2.sale_id = si2.sale_id
          AND sp2.tenant_id = si2.tenant_id
          AND sp2.company_id = si2.company_id
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR si2.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR si2.company_id = CAST(:company_id AS text))
      AND si2.deleted_at IS NULL
      AND sp2.promotion_id IS NULL
    GROUP BY si2.tenant_id, si2.company_id, si2.product_id, date_trunc('day', si2.created_at)::date
),
base AS (
    SELECT tenant_id,
           company_id,
           product_id,
           avg(daily_units) AS base_units
    FROM daily_non_promo
    GROUP BY tenant_id, company_id, product_id
),
daily_sales AS (
    SELECT si.tenant_id,
           si.company_id,
           si.product_id,
           date_trunc('day', si.created_at)::date AS sale_day,
           COALESCE(pr.promotion_type, 'none') AS promo_type,
           CASE WHEN pr.promotion_type IN ('percentage', 'percentage_off')
                THEN COALESCE(pr.discount_value, 0)
                ELSE 0 END AS discount_pct,
           COALESCE(GREATEST(0, EXTRACT(DAY FROM (pr.ends_at - pr.starts_at))), 0)
               AS promo_duration,
           sum(si.quantity) AS units_sold
    FROM sale_items si
    LEFT JOIN sale_promo spc
           ON spc.sale_id = si.sale_id
          AND spc.tenant_id = si.tenant_id
          AND spc.company_id = si.company_id
    LEFT JOIN promotions pr
           ON pr.id = spc.promotion_id
          AND pr.tenant_id = si.tenant_id
          AND pr.company_id = si.company_id
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR si.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR si.company_id = CAST(:company_id AS text))
      AND si.deleted_at IS NULL
    GROUP BY si.tenant_id,
             si.company_id,
             si.product_id,
             date_trunc('day', si.created_at)::date,
             COALESCE(pr.promotion_type, 'none'),
             CASE WHEN pr.promotion_type IN ('percentage', 'percentage_off')
                  THEN COALESCE(pr.discount_value, 0)
                  ELSE 0 END,
             COALESCE(GREATEST(0, EXTRACT(DAY FROM (pr.ends_at - pr.starts_at))), 0)
)
SELECT p.id::text                                                   AS product_id,
       ds.promo_type                                                AS promo_type,
       cat.id::text                                                 AS category,
       ds.sale_day                                                  AS as_of,
       ds.discount_pct                                              AS discount_pct,
       ds.promo_duration                                            AS promo_duration,
       COALESCE(base.base_units, 0)                                 AS base_units,
       ds.units_sold                                                AS units_sold
FROM daily_sales ds
JOIN products p
  ON p.id = ds.product_id
 AND p.tenant_id = ds.tenant_id
 AND p.company_id = ds.company_id
 AND p.deleted_at IS NULL
JOIN categories cat
  ON cat.id = p.category_id
 AND cat.tenant_id = ds.tenant_id
 AND cat.company_id = ds.company_id
 AND cat.deleted_at IS NULL
LEFT JOIN base
       ON base.product_id = ds.product_id
      AND base.tenant_id = ds.tenant_id
      AND base.company_id = ds.company_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR ds.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR ds.company_id = CAST(:company_id AS text))
"""

SPEC = FeatureSpec(
    id_cols=["product_id"],
    numeric=["discount_pct", "promo_duration", "base_units"],
    categorical=["promo_type", "category"],
    label="units_sold",
    date_col="as_of",
    cardinality={"promo_type": 6, "category": 15},
)


@register
class PromoUplift(TabularSupervisedTask):
    name: ClassVar[str] = "pricing.promo_uplift"
    domain: ClassVar[str] = "pricing"
    title: ClassVar[str] = "Promotion uplift"
    description: ClassVar[str] = "Estimate incremental units driven by a promotion."
    output_target: ClassVar[str] = "erp.ml_predictions"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)
