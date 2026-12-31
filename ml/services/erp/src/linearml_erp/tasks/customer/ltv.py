"""customer.ltv — predicted customer lifetime value (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask
from linearml_erp.core.tenancy import TenantCtx

# Temporal split: cutoff T = now - 90d. Features come strictly from sales with
# event_time < T; label ltv sums completed sales in [T, T + 90d).
# Schema note: customer_category stands in for segment; monetary uses
# total on completed sales; the sale time is sale_date (fallback created_at).
SQL = """
WITH bounds AS (
    SELECT (now() - interval '90 days')::timestamp AS as_of,
           now()::timestamp AS label_end
),
feat_sales AS (
    SELECT s.tenant_id,
           s.company_id,
           s.customer_id,
           COALESCE(s.sale_date, s.created_at) AS event_at,
           s.total,
           s.id
    FROM sales s
    CROSS JOIN bounds b
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) < b.as_of
),
label_sales AS (
    SELECT s.tenant_id,
           s.company_id,
           s.customer_id,
           sum(s.total) AS future_ltv
    FROM sales s
    CROSS JOIN bounds b
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) >= b.as_of
      AND COALESCE(s.sale_date, s.created_at) < b.label_end
    GROUP BY s.tenant_id, s.company_id, s.customer_id
)
SELECT c.id::text                                                     AS customer_id,
       COALESCE(c.customer_category, 'unknown')                       AS segment,
       b.as_of::date                                                  AS as_of,
       COALESCE(b.as_of::date - max(fs.event_at)::date, 999)          AS recency_days,
       count(fs.id)                                                   AS frequency,
       COALESCE(avg(fs.total), 0)                                     AS avg_order_value,
       COALESCE(max(fs.event_at)::date - min(fs.event_at)::date, 0)   AS tenure_days,
       COALESCE(ls.future_ltv, 0)                                     AS ltv
FROM customers c
CROSS JOIN bounds b
LEFT JOIN feat_sales fs
       ON fs.customer_id = c.id
      AND fs.tenant_id = c.tenant_id
      AND fs.company_id = c.company_id
LEFT JOIN label_sales ls
       ON ls.customer_id = c.id
      AND ls.tenant_id = c.tenant_id
      AND ls.company_id = c.company_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
GROUP BY c.id, c.customer_category, b.as_of, ls.future_ltv
"""

SCORING_SQL = """
WITH feat_sales AS (
    SELECT s.tenant_id,
           s.company_id,
           s.customer_id,
           COALESCE(s.sale_date, s.created_at) AS event_at,
           s.total,
           s.id
    FROM sales s
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR s.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR s.company_id = CAST(:company_id AS text))
      AND s.status = 'completed'
      AND COALESCE(s.voided, false) = false
      AND s.deleted_at IS NULL
      AND COALESCE(s.sale_date, s.created_at) < now()
)
SELECT c.id::text                                                     AS customer_id,
       COALESCE(c.customer_category, 'unknown')                       AS segment,
       now()::date                                                    AS as_of,
       COALESCE(now()::date - max(fs.event_at)::date, 999)            AS recency_days,
       count(fs.id)                                                   AS frequency,
       COALESCE(avg(fs.total), 0)                                     AS avg_order_value,
       COALESCE(max(fs.event_at)::date - min(fs.event_at)::date, 0)   AS tenure_days
FROM customers c
LEFT JOIN feat_sales fs
       ON fs.customer_id = c.id
      AND fs.tenant_id = c.tenant_id
      AND fs.company_id = c.company_id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
GROUP BY c.id, c.customer_category
"""

SPEC = FeatureSpec(
    id_cols=["customer_id"],
    numeric=["recency_days", "frequency", "avg_order_value", "tenure_days"],
    categorical=["segment"],
    label="ltv",
    date_col="as_of",
    cardinality={"segment": 5},
)
SCORING_SPEC = SPEC.model_copy(update={"label": None})


@register
class LTV(TabularSupervisedTask):
    name: ClassVar[str] = "customer.ltv"
    domain: ClassVar[str] = "customer"
    title: ClassVar[str] = "Customer lifetime value"
    description: ClassVar[str] = "Predict expected future value of each customer."
    output_target: ClassVar[str] = "customer_segments"
    definition_version: ClassVar[int] = 2

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    scoring_sql: ClassVar[str] = SCORING_SQL
    spec: ClassVar[FeatureSpec] = SPEC
    scoring_spec: ClassVar[FeatureSpec] = SCORING_SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=20, batch_size=256)

    def prepare_scoring_data(self, ctx: TenantCtx) -> Dataset:
        from linearml_erp.core.data_access import load_or_synthesize

        frame = load_or_synthesize(
            sql=self.scoring_sql,
            ctx=ctx,
            spec=self.scoring_spec,
            kind="none",
            n_rows=self.synth_rows,
            seed=self.default_config.seed,
        )
        return Dataset(frame=frame, spec=self.scoring_spec, kind="tabular")
