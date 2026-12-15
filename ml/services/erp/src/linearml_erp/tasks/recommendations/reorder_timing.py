"""recommendations.reorder_timing — days until a customer's next order (regression)."""

from __future__ import annotations

from typing import ClassVar

from linearml_erp.core.features.spec import FeatureSpec
from linearml_erp.core.registry_tasks import register
from linearml_erp.core.schemas import Dataset, TaskConfig
from linearml_erp.core.task_types import TabularSupervisedTask
from linearml_erp.core.tenancy import TenantCtx

# Holdout label: for customers with ≥2 orders, features exclude the last order;
# label = days between second-to-last and last. Schema note: customer_category
# stands in for segment (no c.segment column).
SQL = """
WITH ordered AS (
    SELECT so.customer_id,
           so.order_date::date AS order_date,
           row_number() OVER (PARTITION BY so.customer_id ORDER BY so.order_date, so.id) AS rn_asc,
           count(*) OVER (PARTITION BY so.customer_id) AS n_orders
    FROM sales_orders so
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR so.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR so.company_id = CAST(:company_id AS text))
      AND so.deleted_at IS NULL
      AND COALESCE(so.voided, false) = false
      AND so.order_date IS NOT NULL
),
eligible AS (
    SELECT customer_id,
           max(order_date) FILTER (WHERE rn_asc = n_orders) AS last_order,
           max(order_date) FILTER (WHERE rn_asc = n_orders - 1) AS penultimate_order,
           max(order_date) FILTER (WHERE rn_asc = n_orders - 2) AS antepenultimate_order,
           max(n_orders) AS n_orders
    FROM ordered
    GROUP BY customer_id
    HAVING max(n_orders) >= 2
),
hist AS (
    SELECT o.customer_id,
           o.order_date,
           lag(o.order_date) OVER (
               PARTITION BY o.customer_id ORDER BY o.order_date
           ) AS prev_order_date
    FROM ordered o
    JOIN eligible e ON e.customer_id = o.customer_id
    WHERE o.rn_asc < o.n_orders
),
hist_agg AS (
    SELECT customer_id,
           count(*) AS num_orders,
           avg((order_date - prev_order_date)::double precision)
               FILTER (WHERE prev_order_date IS NOT NULL) AS avg_interval_days
    FROM hist
    GROUP BY customer_id
)
SELECT c.id::text                                              AS customer_id,
       COALESCE(c.customer_category, 'unknown')                AS segment,
       e.penultimate_order                                     AS as_of,
       coalesce(h.avg_interval_days, 30)                       AS avg_interval_days,
       coalesce(h.num_orders, 0)                               AS num_orders,
       coalesce(
           (e.penultimate_order - e.antepenultimate_order)::double precision,
           h.avg_interval_days,
           30
       )                                                       AS last_gap_days,
       (e.last_order - e.penultimate_order)::double precision  AS days_to_next
FROM customers c
JOIN eligible e ON e.customer_id = c.id
JOIN hist_agg h ON h.customer_id = c.id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
"""

SCORING_SQL = """
WITH ordered AS (
    SELECT so.customer_id,
           so.order_date::date AS order_date,
           lag(so.order_date::date) OVER (
               PARTITION BY so.customer_id ORDER BY so.order_date, so.id
           ) AS prev_order_date,
           row_number() OVER (
               PARTITION BY so.customer_id ORDER BY so.order_date DESC, so.id DESC
           ) AS rn_desc
    FROM sales_orders so
    WHERE (CAST(:tenant_id AS uuid) IS NULL OR so.tenant_id = CAST(:tenant_id AS uuid))
      AND (CAST(:company_id AS text) IS NULL OR so.company_id = CAST(:company_id AS text))
      AND so.deleted_at IS NULL
      AND COALESCE(so.voided, false) = false
      AND so.order_date IS NOT NULL
),
hist_agg AS (
    SELECT customer_id,
           count(*) AS num_orders,
           avg((order_date - prev_order_date)::double precision)
               FILTER (WHERE prev_order_date IS NOT NULL) AS avg_interval_days,
           max((order_date - prev_order_date)::double precision)
               FILTER (WHERE rn_desc = 1) AS last_gap_days
    FROM ordered
    GROUP BY customer_id
    HAVING count(*) >= 2
)
SELECT c.id::text                                      AS customer_id,
       COALESCE(c.customer_category, 'unknown')        AS segment,
       now()::date                                     AS as_of,
       coalesce(h.avg_interval_days, 30)               AS avg_interval_days,
       h.num_orders                                    AS num_orders,
       coalesce(h.last_gap_days, h.avg_interval_days, 30) AS last_gap_days
FROM customers c
JOIN hist_agg h ON h.customer_id = c.id
WHERE (CAST(:tenant_id AS uuid) IS NULL OR c.tenant_id = CAST(:tenant_id AS uuid))
  AND (CAST(:company_id AS text) IS NULL OR c.company_id = CAST(:company_id AS text))
  AND c.deleted_at IS NULL
"""

SPEC = FeatureSpec(
    id_cols=["customer_id"],
    numeric=["avg_interval_days", "num_orders", "last_gap_days"],
    categorical=["segment"],
    label="days_to_next",
    date_col="as_of",
    cardinality={"segment": 5},
)
SCORING_SPEC = SPEC.model_copy(update={"label": None})


@register
class ReorderTiming(TabularSupervisedTask):
    name: ClassVar[str] = "recommendations.reorder_timing"
    domain: ClassVar[str] = "recommendations"
    title: ClassVar[str] = "Reorder timing"
    description: ClassVar[str] = "Predict days until a customer's next purchase for timely nudges."
    output_target: ClassVar[str] = "ai_predictions"

    objective: ClassVar[str] = "regression"
    sql: ClassVar[str] = SQL
    spec: ClassVar[FeatureSpec] = SPEC
    scoring_sql: ClassVar[str] = SCORING_SQL
    scoring_spec: ClassVar[FeatureSpec] = SCORING_SPEC
    default_config: ClassVar[TaskConfig] = TaskConfig(epochs=15, batch_size=256)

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
